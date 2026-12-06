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
		},
	}

	b, err := json.Marshal(h)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := `{"timestamps":[1000,1010],"metrics":[{"name":"CPU","group":"cpu","unit":"C","values":[45.5,null]}]}`
	if string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}
