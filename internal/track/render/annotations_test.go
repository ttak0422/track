package render

import (
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/viewspec"
)

func TestPointAnnotationsKeepEveryReadingAndSource(t *testing.T) {
	r := resolvedChart(viewspec.ChartLine, "Actual", []float64{5, 8})
	r.Spec.Title = "Sample"
	r.Spec.Figure = &viewspec.Figure{Interaction: "static"}
	r.Series = append(r.Series, viewspec.Series{Label: "Goal", Values: []float64{4, 8}})
	r.Callouts = []viewspec.Callout{
		{Series: "Actual", X: "b", CategoryIndex: 1, Y: 8, Label: "Reached"},
		{Series: "Goal", SeriesIndex: 1, X: "b", CategoryIndex: 1, Y: 8, Label: "Goal & scope", Href: "https://example.org/a?x=1&y=2"},
		{Series: "Actual", X: "b", CategoryIndex: 1, Y: 8, Label: "Read </script>"},
	}
	series := echartsOptionForTest(t, r)["series"].([]any)
	for i, count := range []int{2, 1} {
		data := series[i].(map[string]any)["markPoint"].(map[string]any)["data"].([]any)
		if len(data) != count {
			t.Fatalf("series %d: %v", i, data)
		}
		first := data[0].(map[string]any)
		if i == 0 && first["label"].(map[string]any)["formatter"] != "Reached +2" {
			t.Fatalf("grouped label: %v", first)
		}
		if i == 1 && first["annotation"].(map[string]any)["series"] != "Goal" {
			t.Fatalf("wrong annotation: %v", first)
		}
	}
	svg, err := (SVG{}).Render(r)
	if err != nil {
		t.Fatal(err)
	}
	page, err := (ECharts{}).Render(r)
	if err != nil {
		t.Fatal(err)
	}
	article, err := RenderDocument(Document{Items: []Item{{Chart: &r}}})
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"SVG": svg, "standalone": page, "article": article} {
		for _, part := range []string{"Reached +2", "Goal · b · 8", "Goal &amp; scope", "Read &lt;/script&gt;", `href="https://example.org/a?x=1&amp;y=2"`} {
			if !strings.Contains(out, part) {
				t.Errorf("%s missing %q", name, part)
			}
		}
		if strings.Contains(out, "Read </script>") {
			t.Errorf("%s emitted an unescaped label", name)
		}
	}
}

func TestCalloutUsesTheSeriesAxisAndActualBarSlot(t *testing.T) {
	r := resolvedChart(viewspec.ChartBar, "a", []float64{5, -8})
	r.Series = append(r.Series, viewspec.Series{Label: "b", Axis: "y2", Values: []float64{500, 800}})
	r.Spec.Encoding.Y = []viewspec.Channel{{Field: "a", Domain: []float64{-10, 10}}, {Field: "b", Axis: "y2"}}
	c := viewspec.Callout{Series: "b", SeriesIndex: 1, X: "b", CategoryIndex: 1, Y: 800, Label: "second"}
	r.Callouts = []viewspec.Callout{c}
	series := echartsOptionForTest(t, r)["series"].([]any)
	if series[0].(map[string]any)["markPoint"] != nil || series[1].(map[string]any)["markPoint"] == nil {
		t.Fatal("annotation attached to the wrong axis")
	}
	if x := svgCalloutX(r, c, 100, 50); x != 70 {
		t.Fatalf("second bar centre = %g", x)
	}
	r.Stacked = true
	r.Series[1].Axis = r.Series[0].Axis
	c.Y = -4
	if level := calloutLevel(r, c); level != -12 {
		t.Fatalf("negative stack = %g", level)
	}
	c.Y = 4
	if level := calloutLevel(r, c); level != 4 {
		t.Fatalf("different signs accumulated: %g", level)
	}
	c.Y, r.Series[1].Values, r.Series[1].Axis = -4, []float64{1, -4}, ""
	r.Callouts = []viewspec.Callout{c}
	if err := validateAxisDomains(r); err == nil || !strings.Contains(err.Error(), "callout -12") {
		t.Fatalf("expected a clipped stack to fail: %v", err)
	}
}

func TestRenderRejectsMissingAnnotationPoints(t *testing.T) {
	spec := []byte(`{"version":2,"mark":"line","data":{"kind":"metric","records":[{"name":"v","time":"a","value":1}]},
		"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]},"overlays":[{"series":"missing","x":"a","label":"wrong"}]}`)
	if _, err := SVGFromSpec(spec); err == nil || !strings.Contains(err.Error(), "unknown series") {
		t.Fatalf("svg: %v", err)
	}
	if _, err := EChartsOptionFromSpecDir(spec, ""); err == nil || !strings.Contains(err.Error(), "unknown series") {
		t.Fatalf("echarts: %v", err)
	}
}
