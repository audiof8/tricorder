package procfs

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/audiof8/tricorder/internal/metric"
)

const (
	defaultRoot        = "/proc"
	driverName         = "proc"
	defaultSampleDelay = 100 * time.Millisecond
)

type cpuSample struct {
	idle  uint64
	total uint64
}

type Reader struct {
	root        string
	sampleDelay time.Duration

	mu      sync.Mutex
	prevCPU cpuSample
	hasPrev bool
}

func NewReader(root string) *Reader {
	if root == "" {
		root = defaultRoot
	}
	return &Reader{
		root:        root,
		sampleDelay: defaultSampleDelay,
	}
}

func (r *Reader) Read(ctx context.Context) ([]metric.Raw, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cpuPct, err := r.readCPUUsage(ctx)
	if err != nil {
		return nil, err
	}

	memPct, memUsedGiB, err := r.readMemInfo()
	if err != nil {
		return nil, err
	}

	return []metric.Raw{
		{Driver: driverName, Label: "cpu_usage", Value: cpuPct, Unit: metric.UnitPercent},
		{Driver: driverName, Label: "mem_usage", Value: memPct, Unit: metric.UnitPercent},
		{Driver: driverName, Label: "mem_used", Value: memUsedGiB, Unit: metric.UnitGiB},
	}, nil
}

func (r *Reader) readCPUUsage(ctx context.Context) (float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.hasPrev {
		first, err := r.readCPUSample()
		if err != nil {
			return 0, err
		}

		if r.sampleDelay > 0 {
			timer := time.NewTimer(r.sampleDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return 0, ctx.Err()
			case <-timer.C:
			}
		}

		second, err := r.readCPUSample()
		if err != nil {
			return 0, err
		}

		r.prevCPU = second
		r.hasPrev = true
		return calcCPUUsage(first, second), nil
	}

	cur, err := r.readCPUSample()
	if err != nil {
		return 0, err
	}

	usage := calcCPUUsage(r.prevCPU, cur)
	r.prevCPU = cur
	return usage, nil
}

func (r *Reader) readCPUSample() (cpuSample, error) {
	path := filepath.Join(r.root, "stat")
	f, err := os.Open(path)
	if err != nil {
		return cpuSample{}, fmt.Errorf("open %q: %v", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 5 {
			return cpuSample{}, fmt.Errorf("parse %q: unexpected cpu line %q", path, line)
		}

		// Sum at most the first 8 counters (user..steal); guest/guest_nice are already included in user/nice.
		limit := min(len(fields), 9)
		var total, idle uint64
		for i := 1; i < limit; i++ {
			v, err := strconv.ParseUint(fields[i], 10, 64)
			if err != nil {
				return cpuSample{}, fmt.Errorf("parse %q field %d: %v", path, i, err)
			}
			total += v
			if i == 4 || i == 5 { // idle + iowait
				idle += v
			}
		}

		return cpuSample{idle: idle, total: total}, nil
	}

	if err := scanner.Err(); err != nil {
		return cpuSample{}, fmt.Errorf("scan %q: %v", path, err)
	}
	return cpuSample{}, fmt.Errorf("parse %q: missing aggregate cpu line", path)
}

func calcCPUUsage(prev, cur cpuSample) float64 {
	if cur.total <= prev.total {
		return 0
	}
	dTotal := cur.total - prev.total
	var dIdle uint64
	if cur.idle > prev.idle {
		dIdle = cur.idle - prev.idle
	}
	if dIdle >= dTotal {
		return 0
	}

	pct := float64(dTotal-dIdle) / float64(dTotal) * 100
	return math.Round(pct*10) / 10
}

func (r *Reader) readMemInfo() (usagePct float64, usedGiB float64, err error) {
	path := filepath.Join(r.root, "meminfo")
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, fmt.Errorf("open %q: %v", path, err)
	}
	defer f.Close()

	var memTotal, memAvailable uint64
	var hasTotal, hasAvailable bool

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			v, err := parseMemInfoKiB(line)
			if err != nil {
				return 0, 0, fmt.Errorf("parse %q MemTotal: %v", path, err)
			}
			memTotal = v
			hasTotal = true
		case strings.HasPrefix(line, "MemAvailable:"):
			v, err := parseMemInfoKiB(line)
			if err != nil {
				return 0, 0, fmt.Errorf("parse %q MemAvailable: %v", path, err)
			}
			memAvailable = v
			hasAvailable = true
		}

		if hasTotal && hasAvailable {
			break
		}
	}

	if err := scanner.Err(); err != nil {
		return 0, 0, fmt.Errorf("scan %q: %v", path, err)
	}
	if !hasTotal || !hasAvailable || memTotal == 0 {
		return 0, 0, fmt.Errorf("parse %q: missing MemTotal or MemAvailable", path)
	}

	if memAvailable > memTotal {
		memAvailable = memTotal
	}
	usedKiB := memTotal - memAvailable

	usagePct = math.Round((float64(usedKiB)/float64(memTotal)*100)*10) / 10
	usedGiB = math.Round((float64(usedKiB)/(1024*1024))*100) / 100
	return usagePct, usedGiB, nil
}

func parseMemInfoKiB(line string) (uint64, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0, fmt.Errorf("unexpected format %q", line)
	}
	return strconv.ParseUint(fields[1], 10, 64)
}
