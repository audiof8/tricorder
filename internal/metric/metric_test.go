package metric

import (
	"encoding/json"
	"math"
	"testing"
)

func TestValueMarshalJSON(t *testing.T) {
	tests := []struct {
		name string
		val  Value
		want string
	}{
		{name: "integer", val: 1200, want: "1200"},
		{name: "decimal", val: 45.25, want: "45.25"},
		{name: "zero", val: 0, want: "0"},
		{name: "nan", val: NaN(), want: "null"},
		{name: "pos_inf", val: Value(math.Inf(1)), want: "null"},
		{name: "neg_inf", val: Value(math.Inf(-1)), want: "null"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.val)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(b) != tc.want {
				t.Fatalf("got %s, want %s", b, tc.want)
			}
		})
	}
}

func TestMetricPercentMarshalJSON(t *testing.T) {
	zero := Value(0)
	nan := NaN()

	snap := Snapshot{
		Timestamp: 1000,
		Metrics: []Metric{
			{Name: "CPU", Group: "cpu", Value: 45, Unit: UnitCelsius},
			{Name: "Rear Fan", Group: "fans", Value: 0, Unit: UnitRPM, Percent: &zero},
			{Name: "Top Fan", Group: "fans", Value: NaN(), Unit: UnitRPM, Percent: &nan},
		},
	}

	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := `{"timestamp":1000,"metrics":[{"name":"CPU","group":"cpu","value":45,"unit":"C"},{"name":"Rear Fan","group":"fans","value":0,"unit":"RPM","percent":0},{"name":"Top Fan","group":"fans","value":null,"unit":"RPM","percent":null}]}`
	if string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}

func TestHistoryMarshalJSON(t *testing.T) {
	h := History{
		Timestamps: []int64{1000, 1010},
		Metrics: []Series{
			{
				Name:   "CPU",
				Group:  "cpu",
				Unit:   UnitCelsius,
				Values: []Value{45.5, NaN()},
			},
			{
				Name:     "Top Fan",
				Group:    "fans",
				Unit:     UnitRPM,
				Values:   []Value{600, NaN()},
				Percents: []Value{50, NaN()},
			},
		},
	}

	b, err := json.Marshal(h)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := `{"timestamps":[1000,1010],"metrics":[{"name":"CPU","group":"cpu","unit":"C","values":[45.5,null]},{"name":"Top Fan","group":"fans","unit":"RPM","values":[600,null],"percents":[50,null]}]}`
	if string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}
