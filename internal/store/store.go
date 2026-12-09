package store

import (
	"math"
	"sync"

	"github.com/audiof8/tricorder/internal/metric"
)

type Descriptor struct {
	Name  string
	Group string
	Max   float64
}

type series struct {
	name   string
	group  string
	unit   string
	max    float64
	values []metric.Value
}

// Store keeps a fixed-size ring buffer of time-aligned samples for configured metrics.
type Store struct {
	mu         sync.RWMutex
	timestamps []int64
	series     []series
	capacity   int
	head       int
	count      int
}

func New(descriptors []Descriptor, capacity int) *Store {
	if capacity < 1 {
		capacity = 1
	}

	metricsStore := &Store{
		timestamps: make([]int64, capacity),
		series:     make([]series, len(descriptors)),
		capacity:   capacity,
	}

	for i, descriptor := range descriptors {
		metricsStore.series[i] = series{
			name:   descriptor.Name,
			group:  descriptor.Group,
			max:    descriptor.Max,
			values: make([]metric.Value, capacity),
		}
	}

	return metricsStore
}

func (s *Store) Add(timestamp int64, samples []metric.Sample) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.timestamps[s.head] = timestamp
	for i := range s.series {
		if i < len(samples) {
			s.series[i].values[s.head] = samples[i].Value
			if samples[i].Unit != "" {
				s.series[i].unit = samples[i].Unit
			}
		} else {
			s.series[i].values[s.head] = metric.NaN()
		}
	}

	s.head = (s.head + 1) % s.capacity
	if s.count < s.capacity {
		s.count++
	}
}

func (s *Store) Latest(name, group string) (metric.Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.count == 0 {
		return metric.Snapshot{}, false
	}

	lastIdx := (s.head - 1 + s.capacity) % s.capacity
	metrics := make([]metric.Metric, 0, len(s.series))

	for i := range s.series {
		seriesItem := &s.series[i]
		if !matches(seriesItem.name, seriesItem.group, name, group) {
			continue
		}

		item := metric.Metric{
			Name:  seriesItem.name,
			Group: seriesItem.group,
			Value: seriesItem.values[lastIdx],
			Unit:  seriesItem.unit,
		}
		if seriesItem.max > 0 {
			pct := calcPercent(seriesItem.values[lastIdx], seriesItem.max)
			item.Percent = &pct
		}
		metrics = append(metrics, item)
	}

	return metric.Snapshot{
		Timestamp: s.timestamps[lastIdx],
		Metrics:   metrics,
	}, true
}

func (s *Store) History(name, group string, since int64) (metric.History, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.count == 0 {
		return metric.History{}, false
	}

	start := (s.head - s.count + s.capacity) % s.capacity
	offset := 0
	if since > 0 {
		for offset < s.count && s.timestamps[(start+offset)%s.capacity] < since {
			offset++
		}
	}

	n := s.count - offset
	timestamps := make([]int64, n)
	for j := 0; j < n; j++ {
		timestamps[j] = s.timestamps[(start+offset+j)%s.capacity]
	}

	result := make([]metric.Series, 0, len(s.series))
	for i := range s.series {
		seriesItem := &s.series[i]
		if !matches(seriesItem.name, seriesItem.group, name, group) {
			continue
		}

		values := make([]metric.Value, n)
		var percents []metric.Value
		if seriesItem.max > 0 {
			percents = make([]metric.Value, n)
		}

		for j := 0; j < n; j++ {
			val := seriesItem.values[(start+offset+j)%s.capacity]
			values[j] = val
			if percents != nil {
				percents[j] = calcPercent(val, seriesItem.max)
			}
		}

		result = append(result, metric.Series{
			Name:     seriesItem.name,
			Group:    seriesItem.group,
			Unit:     seriesItem.unit,
			Values:   values,
			Percents: percents,
		})
	}

	return metric.History{
		Timestamps: timestamps,
		Metrics:    result,
	}, true
}

func calcPercent(value metric.Value, max float64) metric.Value {
	f := float64(value)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return metric.NaN()
	}

	pct := math.Round(f / max * 100)
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return metric.Value(pct)
}

func matches(seriesName, seriesGroup, filterName, filterGroup string) bool {
	if filterName != "" && seriesName != filterName {
		return false
	}
	if filterGroup != "" && seriesGroup != filterGroup {
		return false
	}
	return true
}
