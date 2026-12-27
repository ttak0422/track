package viewspec

import (
	"math"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/dataset"
)

func TestCalloutFollowsTheResolvedSeries(t *testing.T) {
	s, err := Load(strings.NewReader(`{
		"version":2,"mark":"line","data":{"kind":"metric","source":"d.jsonl"},
		"encoding":{"x":{"field":"time","sort":"ascending"},
			"y":[{"field":"value","title":"Raw"},{"field":"second","title":"Mean","window":2,"axis":"y2"}],
			"href":{"field":"url"}},
		"overlays":[{"x":"A","series":"Mean","label":"moving"},
			{"x":"A","series":"Mean","label":"other","href":"https://example.org/other"},
			{"x":"A","series":"Raw","label":"original"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	r := s.Resolve([]dataset.Record{
		{"time": "B", "value": 1.0, "second": 20.0, "url": "https://example.org/b"},
		{"time": "A", "value": 2.0, "second": 30.0, "url": "https://example.org/a"},
	})
	if err := r.ValidateCallouts(); err != nil {
		t.Fatal(err)
	}
	// A rolling mean must not borrow a single input record's source.
	want := Callout{X: "A", Y: 25, Series: "Mean", SeriesIndex: 1, CategoryIndex: 0, Label: "moving"}
	if len(r.Callouts) != 3 || r.Callouts[0] != want || r.Callouts[1].Href != "https://example.org/other" ||
		r.Callouts[2].Href != "https://example.org/a" || r.Callouts[2].Y != 2 || len(r.Lines) != 0 {
		t.Fatalf("annotations: %+v", r.Callouts)
	}
}

func TestCalloutRejectsMixedShapesAndUnsafeSources(t *testing.T) {
	y := 1.0
	for _, o := range []Overlay{
		{X: "A", Series: "a", Y: &y, Label: "both"},
		{X: "A", Series: " ", Label: "blank"},
		{Y: &y, Series: "a", Label: "no x"},
		{Y: &y, Href: "https://example.org"},
		{X: "A", Series: "a", Label: "no", Href: "javascript:alert(1)"},
		{X: "A", Y: &y, Label: "no", Href: "https://user:pass@example.org"},
		{X: "A", Series: "a", Label: "no", Axis: "y2"},
		{X: "A", Series: "a", Label: "no", Display: "box"},
	} {
		if err := o.validate(0); err == nil {
			t.Errorf("accepted invalid callout: %+v", o)
		}
	}
}

func TestSeriesCalloutRejectsGapsAndAmbiguity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		series []Series
		labels []string
	}{
		{"missing", []Series{{Label: "S", Values: []float64{math.NaN()}}}, []string{"A"}},
		{"filtered out", []Series{{Label: "S", Values: []float64{1}}}, []string{"B"}},
		{"repeated label", []Series{{Label: "S", Values: []float64{1, 2}}}, []string{"A", "A"}},
		{"two series", []Series{{Label: "S", Values: []float64{1}}, {Label: "S", Values: []float64{2}}}, []string{"A"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Resolved{Series: tc.series, Labels: tc.labels}
			r.addCallout(3, Overlay{Series: "S", X: "A", Label: "a"})
			if err := r.ValidateCallouts(); err == nil || !strings.Contains(err.Error(), "overlays[3]") || len(r.Callouts) != 0 {
				t.Fatalf("callouts=%v error=%v", r.Callouts, err)
			}
		})
	}
}

func TestCalloutRequiresACompleteCandle(t *testing.T) {
	r := Resolved{Chart: ChartCandlestick, Labels: []string{"A"}}
	for _, label := range CandleSeries {
		r.Series = append(r.Series, Series{Label: label, Values: []float64{10}})
	}
	r.Series[2].Values[0] = math.NaN()
	r.addCallout(1, Overlay{Series: "close", X: "A", Label: "missing low"})
	if err := r.ValidateCallouts(); err == nil || !strings.Contains(err.Error(), "incomplete candle") {
		t.Fatalf("expected missing candle: %v", err)
	}
}
