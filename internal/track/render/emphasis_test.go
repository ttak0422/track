package render

import (
	"math"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/viewspec"
)

func withTargets(form viewspec.ChartType) viewspec.Resolved {
	res := resolvedChart(form, "Plan", []float64{2, 4})
	res.Series = append(res.Series, viewspec.Series{
		Label: "Observed", Values: []float64{0, 5},
		Extras: []viewspec.PointExtra{{Note: "123", Href: "https://example.org/a"}, {}},
	})
	x := "a"
	res.Spec.Emphasis = []viewspec.EmphasisTarget{{Series: "Plan"}, {Series: "Observed", X: &x}}
	return res
}

func TestEmphasisRetainsEvidenceAndSortedLabels(t *testing.T) {
	spec := `{"version":2,"mark":"line","emphasis":[{"series":"Count","x":"b"}],
	  "data":{"kind":"metric","records":[{"name":"n","time":"b","value":0,"note":"123"},{"name":"n","time":"a","value":3}]},
	  "encoding":{"x":{"field":"time","sort":"ascending"},"y":[{"field":"value","title":"Count"}],"note":{"field":"note"}}}`
	raw, err := EChartsOptionFromSpecDir([]byte(spec), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, `"data":["a","b"]`) || !strings.Contains(raw, `"data":[{"value":3},{`) || !strings.Contains(raw, `"note":"123"`) || !strings.Contains(raw, `"symbol":"diamond"`) {
		t.Fatal(raw)
	}
	limited := strings.Replace(spec, `"sort":"ascending"`, `"sort":"ascending","limit":1`, 1)
	if _, err := EChartsOptionFromSpecDir([]byte(limited), ""); err == nil || !strings.Contains(err.Error(), "unknown category") {
		t.Fatalf("hidden point: %v", err)
	}
}

func TestPointAndSeriesEmphasis(t *testing.T) {
	for _, form := range []viewspec.ChartType{viewspec.ChartLine, viewspec.ChartArea, viewspec.ChartScatter, viewspec.ChartBar, viewspec.ChartHBar} {
		t.Run(string(form), func(t *testing.T) {
			r := withTargets(form)
			option := echartsOptionForTest(t, r)
			series := option["series"].([]any)
			whole := series[0].(map[string]any)
			context := series[1].(map[string]any)
			if context["itemStyle"].(map[string]any)["opacity"] != 0.35 {
				t.Error("context needs lower opacity")
			}
			point := context["data"].([]any)[0].(map[string]any)
			if point["note"] != "123" || point["href"] != "https://example.org/a" || point["value"] != float64(0) || point["itemStyle"].(map[string]any)["opacity"] != float64(1) {
				t.Fatalf("lost an observed zero or its source: %v", point)
			}
			svg, err := (SVG{}).Render(r)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(svg, `opacity="0.35"`) || strings.Contains(svg, `stroke-opacity="0.35"`) {
				t.Error("apply opacity exactly once")
			}
			if form == viewspec.ChartBar || form == viewspec.ChartHBar {
				if point["label"] == nil || !strings.Contains(svg, `<title>0</title>`) {
					t.Fatal("invisible highlighted zero")
				}
			} else {
				if point["symbol"] != "diamond" || !strings.Contains(svg, `<title>Observed, a: 0</title>`) {
					t.Fatalf("missing marker: %v %s", point, svg)
				}
				if form != viewspec.ChartScatter && whole["lineStyle"].(map[string]any)["width"] != float64(4) {
					t.Errorf("no series emphasis: %v", whole)
				}
			}
			if r.Series[0].Focus != nil || r.Series[1].Focus != nil || r.Series[1].Extras[0].Note != "123" {
				t.Fatal("render changed resolved inputs")
			}
		})
	}
}

func TestStackedEmphasisCombinesWholeAndPoint(t *testing.T) {
	for _, chart := range []viewspec.ChartType{viewspec.ChartBar, viewspec.ChartHBar} {
		r := withTargets(chart)
		r.Stacked = true
		x := "b"
		r.Spec.Emphasis = append(r.Spec.Emphasis, viewspec.EmphasisTarget{Series: "Plan", X: &x})
		out, err := (SVG{}).Render(r)
		if err != nil || !strings.Contains(out, `r="4" fill="#ffffff" stroke=`) {
			t.Fatalf("stack: %v %s", err, out)
		}
		first := echartsOptionForTest(t, r)["series"].([]any)[0].(map[string]any)
		if first["stack"] != "total" || first["data"].([]any)[1].(map[string]any)["label"] == nil {
			t.Fatal(first)
		}
	}
}

func TestEmphasisRejectsAmbiguousAndMissingTargets(t *testing.T) {
	for _, edit := range []func(*viewspec.Resolved){
		func(r *viewspec.Resolved) { r.Series[1].Label = "Plan" },
		func(r *viewspec.Resolved) { r.Labels[1] = "a" },
		func(r *viewspec.Resolved) { r.Series[1].Values[0] = math.NaN() },
		func(r *viewspec.Resolved) { r.Spec.Emphasis[0].Series = " " },
		func(r *viewspec.Resolved) { r.Chart = viewspec.ChartGauge },
	} {
		r := withTargets(viewspec.ChartArea)
		edit(&r)
		if _, err := (SVG{}).Render(r); err == nil {
			t.Error("accepted invalid SVG target")
		}
		if _, err := EChartsOptionJSON(r); err == nil {
			t.Error("accepted invalid Web target")
		}
	}
}
