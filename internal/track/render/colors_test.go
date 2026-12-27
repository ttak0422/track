package render

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/viewspec"
)

func TestRendererMatchesWebTokens(t *testing.T) {
	css, err := os.ReadFile("../../../web/src/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{"chart-ramp-lo": heatColor(0), "chart-ramp-hi": heatColor(1), "panel-soft": divergeColor(0.5)}
	for i, color := range seriesPalette {
		tokens[fmt.Sprintf("chart-%d", i+1)] = color
	}
	for name, want := range tokens {
		re := regexp.MustCompile(`--` + name + `:\s*light-dark\(\s*(#[0-9a-fA-F]+),`)
		m := re.FindSubmatch(css)
		if len(m) != 2 || !strings.EqualFold(string(m[1]), want) {
			t.Errorf("expected --%s to use %s in the light reader", name, want)
		}
	}
}

func TestSeriesShareResolvedSlotsAcrossRenderers(t *testing.T) {
	r := resolvedChart(viewspec.ChartArea, "Zulu", []float64{1, 2})
	r.Series = append(r.Series, viewspec.Series{Label: "Alpha", Values: []float64{2, 3}})
	r.ColorSeries = 2
	r.Spec.Encoding.Color = &viewspec.Channel{Field: "name", Type: viewspec.Nominal, Colors: map[string]string{"Zulu": "#ffaabb"}}
	for _, option := range []map[string]any{echartsOptionForTest(t, r), standaloneEChartsOptionForTest(t, r)} {
		lines := option["series"].([]any)
		first, second := lines[0].(map[string]any), lines[1].(map[string]any)
		if first["color"] != "#ffaabb" || first["_trackPaletteSlot"] != nil || second["color"] != seriesColor(1) || second["_trackPaletteSlot"] != float64(1) {
			t.Errorf("wrong colors %+v", lines)
		}
	}
	out, err := (SVG{}).Render(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, color := range []string{"#ffaabb", seriesColor(1)} {
		if !strings.Contains(out, `stroke="`+color+`"`) || !strings.Contains(out, `fill="`+color+`"`) {
			t.Errorf("missing %s in %s", color, out)
		}
	}
}

func TestTimelineLaneColorsAndOverrides(t *testing.T) {
	r := viewspec.Resolved{Chart: viewspec.ChartTimeline, Grid: &viewspec.Grid{Cols: []string{"day"}, Rows: []string{"a", "b"},
		Cells: []viewspec.Cell{{Col: 0, Row: 1}, {Col: 0, Row: 0}}}}
	series := echartsOptionForTest(t, r)["series"].([]any)[0].(map[string]any)
	for i, v := range series["data"].([]any) {
		item := v.(map[string]any)
		if item["_trackPaletteSlot"] != float64(1-i) || item["itemStyle"].(map[string]any)["color"] != seriesColor(1-i) {
			t.Errorf("lane %d: %v", i, item)
		}
	}
	r.Spec.Encoding.Color = &viewspec.Channel{Field: "side", Type: viewspec.Nominal, Colors: map[string]string{"A": seriesColor(0)}}
	r.Grid.Cells[0].Color = "A"
	r.Grid.Cells[1].Color = "B"
	items := echartsOptionForTest(t, r)["series"].([]any)[0].(map[string]any)["data"].([]any)
	if items[0].(map[string]any)["_trackPaletteSlot"] != nil || items[1].(map[string]any)["_trackPaletteSlot"] != float64(1) {
		t.Fatalf("explicit light palette color must remain literal: %v", items)
	}
}

func TestTreemapSingleValueColor(t *testing.T) {
	for _, scale := range []string{"", viewspec.ScaleDiverging} {
		r := treemapResolved(scale)
		r.Tree.Nodes = []viewspec.TreeNode{{Label: "same", Value: 3, Size: 1}}
		vm := echartsOptionForTest(t, r)["visualMap"].(map[string]any)
		lo, hi := vm["min"].(float64), vm["max"].(float64)
		want := rampFor(r)((3 - lo) / (hi - lo))
		out, err := (SVG{}).Render(r)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, `fill="`+want+`"`) {
			t.Fatalf("scale %s expected %s, got %s", scale, want, out)
		}
	}
}
