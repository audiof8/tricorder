package hwmon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/audiof8/tricorder/internal/metric"
)

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeHwmonChip(t *testing.T, root, hwmonName, driver, deviceName string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, hwmonName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	mustWriteFile(t, filepath.Join(dir, "name"), driver+"\n")

	if deviceName != "" {
		target := filepath.Join(root, "devices", deviceName)
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatalf("mkdir device %s: %v", target, err)
		}
		if err := os.Symlink(target, filepath.Join(dir, "device")); err != nil {
			t.Fatalf("symlink device: %v", err)
		}
	}

	for name, content := range files {
		mustWriteFile(t, filepath.Join(dir, name), content)
	}
}

func TestReaderRead(t *testing.T) {
	root := t.TempDir()

	makeHwmonChip(t, root, "hwmon0", "k10temp", "0000:00:18.3", map[string]string{
		"temp1_input": "48250\n",
		"temp1_label": "Tctl\n",
		"in0_input":   "1200\n",
	})

	makeHwmonChip(t, root, "hwmon1", "spd5118", "1-0051", map[string]string{
		"temp1_input": "36500\n",
	})
	makeHwmonChip(t, root, "hwmon2", "spd5118", "1-0053", map[string]string{
		"temp1_input": "37250\n",
	})

	makeHwmonChip(t, root, "hwmon3", "nct6687", "nct6683.2592", map[string]string{
		"fan1_input":  "1150\n",
		"temp1_input": "31000\n",
		"temp1_label": "Thermistor 15\n",
		"temp2_input": "32000\n",
		"temp2_label": "Thermistor 15\n",
		"temp3_input": "bad_value\n",
	})

	r := NewReader(root)
	readings, err := r.Read(context.Background())
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	type key struct {
		driver, device, label string
	}
	got := make(map[key]metric.Raw, len(readings))
	for _, rd := range readings {
		k := key{rd.Driver, rd.Device, rd.Label}
		if _, dup := got[k]; dup {
			t.Fatalf("duplicate reading for %+v", k)
		}
		got[k] = rd
	}

	want := map[key]struct {
		value float64
		unit  string
	}{
		{"k10temp", "0000:00:18.3", "Tctl"}:          {48.25, metric.UnitCelsius},
		{"spd5118", "1-0051", "temp1"}:               {36.5, metric.UnitCelsius},
		{"spd5118", "1-0053", "temp1"}:               {37.25, metric.UnitCelsius},
		{"nct6687", "nct6683.2592", "fan1"}:          {1150, metric.UnitRPM},
		{"nct6687", "nct6683.2592", "Thermistor 15"}: {31, metric.UnitCelsius},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d readings (%+v), want %d", len(got), readings, len(want))
	}

	for k, w := range want {
		rd, ok := got[k]
		if !ok {
			t.Fatalf("missing reading %+v", k)
		}
		if rd.Value != w.value || rd.Unit != w.unit {
			t.Fatalf("%+v: got (%v %s), want (%v %s)", k, rd.Value, rd.Unit, w.value, w.unit)
		}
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
