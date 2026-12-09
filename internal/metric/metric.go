package metric

import (
	"math"
	"strconv"
)

const (
	UnitCelsius = "C"
	UnitRPM     = "RPM"
	UnitPercent = "%"
	UnitGiB     = "GiB"
)

// Value marshals NaN and Inf as JSON null to represent missing samples in time-series.
type Value float64

func NaN() Value {
	return Value(math.NaN())
}

func (v Value) IsNaN() bool {
	return math.IsNaN(float64(v))
}

func (v Value) MarshalJSON() ([]byte, error) {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return []byte("null"), nil
	}
	return strconv.AppendFloat(nil, f, 'f', -1, 64), nil
}

type Raw struct {
	Driver string
	Device string
	Label  string
	Value  float64
	Unit   string
}

type Sample struct {
	Value Value
	Unit  string
}

type Metric struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	Value   Value  `json:"value"`
	Unit    string `json:"unit"`
	Percent *Value `json:"percent,omitempty"`
}

type Snapshot struct {
	Timestamp int64    `json:"timestamp"`
	Metrics   []Metric `json:"metrics"`
}

type Series struct {
	Name     string  `json:"name"`
	Group    string  `json:"group"`
	Unit     string  `json:"unit"`
	Values   []Value `json:"values"`
	Percents []Value `json:"percents,omitempty"`
}

type History struct {
	Timestamps []int64  `json:"timestamps"`
	Metrics    []Series `json:"metrics"`
}
