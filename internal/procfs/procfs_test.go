package procfs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/audiof8/tricorder/internal/metric"
)

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestReaderRead(t *testing.T) {
	root := t.TempDir()

	// Total (fields 1..8) = 1000, idle+iowait = 800; guest (50) must not be added again.
	mustWrite(t, filepath.Join(root, "stat"), "cpu  100 10 80 750 50 5 5 0 50 0\ncpu0 50 5 40 375 25 2 3 0 25 0\n")
	// MemTotal = 32 GiB, MemAvailable = 20 GiB -> used = 12 GiB (37.5%).
	mustWrite(t, filepath.Join(root, "meminfo"), "MemTotal:       33554432 kB\nMemFree:        10485760 kB\nMemAvailable:   20971520 kB\n")

	r := NewReader(root)
	r.sampleDelay = 0

	// First read initializes prevCPU (zero delta against same fixture).
	first, err := r.Read(context.Background())
	if err != nil {
		t.Fatalf("first Read failed: %v", err)
	}
	if len(first) != 3 {
		t.Fatalf("got %d readings, want 3", len(first))
	}

	// Next tick: dTotal = 200 (1200 - 1000), dIdle = 150 (950 - 800) -> 25.0% CPU usage.
	mustWrite(t, filepath.Join(root, "stat"), "cpu  135 10 95 890 60 5 5 0 60 0\n")

	second, err := r.Read(context.Background())
	if err != nil {
		t.Fatalf("second Read failed: %v", err)
	}

	got := make(map[string]metric.Raw, len(second))
	for _, rd := range second {
		if rd.Driver != "proc" {
			t.Fatalf("got driver %q, want proc", rd.Driver)
		}
		got[rd.Label] = rd
	}

	if rd := got["cpu_usage"]; rd.Value != 25 || rd.Unit != metric.UnitPercent {
		t.Fatalf("cpu_usage: got %+v, want 25 %%", rd)
	}
	if rd := got["mem_usage"]; rd.Value != 37.5 || rd.Unit != metric.UnitPercent {
		t.Fatalf("mem_usage: got %+v, want 37.5 %%", rd)
	}
	if rd := got["mem_used"]; rd.Value != 12 || rd.Unit != metric.UnitGiB {
		t.Fatalf("mem_used: got %+v, want 12 GiB", rd)
	}
}

func TestReaderCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	r := NewReader(t.TempDir())
	if _, err := r.Read(ctx); err == nil {
		t.Fatalf("expected error on canceled context")
	}
}

func TestReaderInvalidFiles(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "stat"), "intr 12345\n")
	mustWrite(t, filepath.Join(root, "meminfo"), "MemTotal: 100 kB\n")

	r := NewReader(root)
	r.sampleDelay = 0
	if _, err := r.Read(context.Background()); err == nil {
		t.Fatalf("expected error on missing cpu line")
	}

	mustWrite(t, filepath.Join(root, "stat"), "cpu  10 0 10 80 0 0 0 0\n")
	if _, err := r.Read(context.Background()); err == nil {
		t.Fatalf("expected error on missing MemAvailable")
	}
}
