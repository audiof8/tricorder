package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/audiof8/tricorder/internal/metric"
)

type stubSource struct {
	readings []metric.Raw
	err      error
}

func (s stubSource) Read(_ context.Context) ([]metric.Raw, error) {
	return s.readings, s.err
}

type recordStore struct {
	timestamps []int64
	samples    [][]metric.Sample
}

func (r *recordStore) Add(ts int64, samples []metric.Sample) {
	r.timestamps = append(r.timestamps, ts)
	cp := make([]metric.Sample, len(samples))
	copy(cp, samples)
	r.samples = append(r.samples, cp)
}

func TestCollectorCollectAndMatch(t *testing.T) {
	rules := []Rule{
		{Driver: "k10temp", Label: "Tctl"},
		{Driver: "spd5118", Device: "1-0050", Label: "temp1"},
		{Driver: "spd5118", Device: "1-0051", Label: "temp1"},
		{Driver: "spd5118", Device: "1-0053", Label: "temp1"},
		{Driver: "nvidia", Label: "temp"},
	}

	hwSource := stubSource{
		readings: []metric.Raw{
			{Driver: "k10temp", Device: "0000:00:18.3", Label: "Tctl", Value: 51.5, Unit: metric.UnitCelsius},
			{Driver: "spd5118", Device: "1-0050", Label: "temp1", Value: 35.0, Unit: metric.UnitCelsius},
			{Driver: "spd5118", Device: "1-0051", Label: "temp1", Value: 36.0, Unit: metric.UnitCelsius},
			{Driver: "spd5118", Device: "1-0053", Label: "temp1", Value: 37.0, Unit: metric.UnitCelsius},
		},
	}
	gpuSource := stubSource{err: errors.New("nvml unavailable")}

	metricsStore := &recordStore{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	metricsCollector := New(rules, metricsStore, time.Second, logger, hwSource, gpuSource)
	metricsCollector.now = func() time.Time { return time.Unix(1700000000, 0) }

	metricsCollector.Collect(context.Background())

	if len(metricsStore.timestamps) != 1 || metricsStore.timestamps[0] != 1700000000 {
		t.Fatalf("unexpected timestamps: %v", metricsStore.timestamps)
	}

	got := metricsStore.samples[0]
	if got[0].Value != 51.5 || got[0].Unit != metric.UnitCelsius {
		t.Fatalf("unexpected CPU sample: %+v", got[0])
	}
	if got[1].Value != 35.0 || got[2].Value != 36.0 || got[3].Value != 37.0 {
		t.Fatalf("unexpected RAM samples: %+v", got[1:4])
	}
	if !got[4].Value.IsNaN() {
		t.Fatalf("expected NaN for failed GPU source, got %+v", got[4])
	}
}

func TestCollectorRunCollectsImmediatelyAndStopsOnCancel(t *testing.T) {
	metricsStore := &recordStore{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	metricsCollector := New([]Rule{{Driver: "k10temp", Label: "Tctl"}}, metricsStore, time.Hour, logger, stubSource{})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	metricsCollector.Run(ctx)

	if len(metricsStore.timestamps) != 1 {
		t.Fatalf("got %d collected samples, want 1 immediate startup sample", len(metricsStore.timestamps))
	}
}
