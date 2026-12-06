package store

import (
	"sync"

	"github.com/audiof8/tricorder/internal/metric"
)

type Descriptor struct {
	Name  string
	Group string
}

type series struct {
	name   string
	group  string
	unit   string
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

func New(descs []Descriptor, capacity int) *Store {
	if capacity < 1 {
		capacity = 1
	}

	s := &Store{
		timestamps: make([]int64, capacity),
		series:     make([]series, len(descs)),
		capacity:   capacity,
	}

	for i, d := range descs {
		s.series[i] = series{
			name:   d.Name,
			group:  d.Group,
			values: make([]metric.Value, capacity),
		}
	}

	return s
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
		sr := &s.series[i]
		if !matches(sr.name, sr.group, name, group) {
			continue
		}
		metrics = append(metrics, metric.Metric{
			Name:  sr.name,
			Group: sr.group,
			Value: sr.values[lastIdx],
			Unit:  sr.unit,
		})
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
		sr := &s.series[i]
		if !matches(sr.name, sr.group, name, group) {
			continue
		}

		vals := make([]metric.Value, n)
		for j := 0; j < n; j++ {
			vals[j] = sr.values[(start+offset+j)%s.capacity]
		}

		result = append(result, metric.Series{
			Name:   sr.name,
			Group:  sr.group,
			Unit:   sr.unit,
			Values: vals,
		})
	}

	return metric.History{
		Timestamps: timestamps,
		Metrics:    result,
	}, true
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
