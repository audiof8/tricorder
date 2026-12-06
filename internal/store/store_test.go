package store

import (
	"reflect"
	"sync"
	"testing"

	"github.com/audiof8/tricorder/internal/metric"
)

func TestStoreEmpty(t *testing.T) {
	metricsStore := New([]Descriptor{{Name: "CPU", Group: "cpu"}}, 5)

	if _, ok := metricsStore.Latest("", ""); ok {
		t.Fatalf("expected ok=false on empty store")
	}
	if _, ok := metricsStore.History("", "", 0); ok {
		t.Fatalf("expected ok=false on empty store")
	}
}

func TestStoreRingBufferWrapAndFilters(t *testing.T) {
	descriptors := []Descriptor{
		{Name: "CPU", Group: "cpu"},
		{Name: "CPU Fan", Group: "fans"},
	}
	metricsStore := New(descriptors, 3)

	metricsStore.Add(100, []metric.Sample{
		{Value: 40, Unit: metric.UnitCelsius},
		{Value: 1000, Unit: metric.UnitRPM},
	})
	metricsStore.Add(110, []metric.Sample{
		{Value: 42, Unit: metric.UnitCelsius},
		{Value: metric.NaN()},
	})
	metricsStore.Add(120, []metric.Sample{
		{Value: 45, Unit: metric.UnitCelsius},
		{Value: 1200, Unit: metric.UnitRPM},
	})
	metricsStore.Add(130, []metric.Sample{
		{Value: 48, Unit: metric.UnitCelsius},
		{Value: 1300, Unit: metric.UnitRPM},
	})

	snap, ok := metricsStore.Latest("", "")
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if snap.Timestamp != 130 {
		t.Fatalf("got timestamp %d, want 130", snap.Timestamp)
	}
	if len(snap.Metrics) != 2 || snap.Metrics[0].Value != 48 || snap.Metrics[1].Value != 1300 {
		t.Fatalf("unexpected latest metrics: %+v", snap.Metrics)
	}

	hist, ok := metricsStore.History("CPU", "", 0)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !reflect.DeepEqual(hist.Timestamps, []int64{110, 120, 130}) {
		t.Fatalf("got timestamps %v, want [110 120 130]", hist.Timestamps)
	}
	if len(hist.Metrics) != 1 || !reflect.DeepEqual(hist.Metrics[0].Values, []metric.Value{42, 45, 48}) {
		t.Fatalf("unexpected CPU history: %+v", hist.Metrics)
	}

	fanHist, ok := metricsStore.History("", "fans", 120)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !reflect.DeepEqual(fanHist.Timestamps, []int64{120, 130}) {
		t.Fatalf("got timestamps %v, want [120 130]", fanHist.Timestamps)
	}
	if len(fanHist.Metrics) != 1 || fanHist.Metrics[0].Unit != metric.UnitRPM {
		t.Fatalf("unexpected fan history: %+v", fanHist.Metrics)
	}
	if !reflect.DeepEqual(fanHist.Metrics[0].Values, []metric.Value{1200, 1300}) {
		t.Fatalf("got fan values %v, want [1200 1300]", fanHist.Metrics[0].Values)
	}

	// Verify NaN is preserved when querying the second tick before wrap-out.
	allFans, _ := metricsStore.History("", "fans", 0)
	if !allFans.Metrics[0].Values[0].IsNaN() {
		t.Fatalf("expected NaN at index 0, got %v", allFans.Metrics[0].Values[0])
	}
}

func TestStoreConcurrentAccess(t *testing.T) {
	metricsStore := New([]Descriptor{{Name: "CPU", Group: "cpu"}}, 16)

	var wg sync.WaitGroup
	wg.Go(func() {
		for i := int64(1); i <= 200; i++ {
			metricsStore.Add(i*10, []metric.Sample{{Value: metric.Value(i), Unit: metric.UnitCelsius}})
		}
	})
	wg.Go(func() {
		for range 200 {
			_, _ = metricsStore.Latest("", "")
		}
	})
	wg.Go(func() {
		for range 200 {
			_, _ = metricsStore.History("CPU", "", 0)
		}
	})

	wg.Wait()
}
