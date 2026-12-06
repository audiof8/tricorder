package collector

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/audiof8/tricorder/internal/metric"
)

type Source interface {
	Read(ctx context.Context) ([]metric.Raw, error)
}

type Store interface {
	Add(timestamp int64, samples []metric.Sample)
}

type Rule struct {
	Driver string
	Device string
	Label  string
}

type Collector struct {
	rules    []Rule
	store    Store
	sources  []Source
	interval time.Duration
	logger   *slog.Logger
	now      func() time.Time
}

func New(rules []Rule, store Store, interval time.Duration, logger *slog.Logger, sources ...Source) *Collector {
	if logger == nil {
		logger = slog.Default()
	}
	return &Collector{
		rules:    rules,
		store:    store,
		sources:  sources,
		interval: interval,
		logger:   logger,
		now:      time.Now,
	}
}

func (c *Collector) Run(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	c.Collect(ctx)

	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.Collect(ctx)
		}
	}
}

func (c *Collector) Collect(ctx context.Context) {
	readCtx, cancel := context.WithTimeout(ctx, c.interval)
	defer cancel()

	results := make([][]metric.Raw, len(c.sources))

	var wg sync.WaitGroup
	for i, source := range c.sources {
		wg.Go(func() {
			readings, err := source.Read(readCtx)
			if err != nil {
				if ctx.Err() == nil {
					c.logger.Warn("source read failed", "err", err)
				}
				return
			}
			results[i] = readings
		})
	}
	wg.Wait()

	if ctx.Err() != nil {
		return
	}

	var allReadings []metric.Raw
	for _, readings := range results {
		allReadings = append(allReadings, readings...)
	}

	samples := matchReadings(c.rules, allReadings)
	c.store.Add(c.now().Unix(), samples)
}

func matchReadings(rules []Rule, readings []metric.Raw) []metric.Sample {
	type exactKey struct {
		driver string
		device string
		label  string
	}
	type labelKey struct {
		driver string
		label  string
	}

	byExact := make(map[exactKey]metric.Raw, len(readings))
	byLabel := make(map[labelKey]metric.Raw, len(readings))

	for _, reading := range readings {
		if reading.Device != "" {
			key := exactKey{driver: reading.Driver, device: reading.Device, label: reading.Label}
			if _, exists := byExact[key]; !exists {
				byExact[key] = reading
			}
		}
		key := labelKey{driver: reading.Driver, label: reading.Label}
		if _, exists := byLabel[key]; !exists {
			byLabel[key] = reading
		}
	}

	samples := make([]metric.Sample, len(rules))
	for i, rule := range rules {
		var reading metric.Raw
		var ok bool
		if rule.Device != "" {
			reading, ok = byExact[exactKey{driver: rule.Driver, device: rule.Device, label: rule.Label}]
		} else {
			reading, ok = byLabel[labelKey{driver: rule.Driver, label: rule.Label}]
		}

		if !ok {
			samples[i] = metric.Sample{Value: metric.NaN()}
			continue
		}

		samples[i] = metric.Sample{
			Value: metric.Value(reading.Value),
			Unit:  reading.Unit,
		}
	}

	return samples
}
