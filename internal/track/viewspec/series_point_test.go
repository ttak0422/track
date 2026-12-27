package viewspec

import (
	"math"
	"testing"
)

func TestSeriesPointUsesUniqueLabelsAndFiniteValues(t *testing.T) {
	res := Resolved{
		Labels: []string{"C", "A", "B", "C", "D", "E"},
		Series: []Series{
			{Label: "Estimate"},
			{Label: "Observed", Values: []float64{2, 0, math.NaN(), 4, math.Inf(1)}},
			{Label: "Estimate"},
		},
	}
	if si, xi, err := res.SeriesPoint("Observed", "A"); err != nil || si != 1 || xi != 1 {
		t.Fatalf("observed zero: (%d, %d), %v", si, xi, err)
	}
	for _, sel := range [][2]string{
		{"Estimate", "A"}, {"observed", "A"}, {"", "A"},
		{"Observed", "C"}, {"Observed", "B"}, {"Observed", "D"},
		{"Observed", "E"}, {"Observed", "F"},
	} {
		if _, _, err := res.SeriesPoint(sel[0], sel[1]); err == nil {
			t.Errorf("matched %q", sel)
		}
	}
}
