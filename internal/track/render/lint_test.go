package render

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/viewspec"
)

func lintForTest(t *testing.T, res viewspec.Resolved, renderer Renderer) ReadabilityReport {
	t.Helper()
	report, err := Lint(res, renderer)
	if err != nil {
		t.Fatal(err)
	}
	if report.Warnings == nil {
		t.Fatal("expected a JSON array even for a clean chart")
	}
	return report
}

func warningAt(report ReadabilityReport, code, location string) bool {
	for _, w := range report.Warnings {
		if w.Code == code && w.Location == location {
			return true
		}
	}
	return false
}

func TestLintChecksResolvedPaletteAndOverrides(t *testing.T) {
	res := resolvedChart(viewspec.ChartBar, "first", []float64{1, 2})
	for i := 1; i <= len(seriesPalette); i++ {
		res.Series = append(res.Series, viewspec.Series{Label: fmt.Sprint(i), Values: []float64{3, 4}})
	}
	last := fmt.Sprintf("series[%d]", len(seriesPalette))
	for _, renderer := range []Renderer{SVG{}, ECharts{}} {
		r := lintForTest(t, res, renderer)
		if !warningAt(r, "duplicate-color", last) {
			t.Fatalf("missed palette wrap: %+v", r)
		}
	}
	res.ColorSeries = len(res.Series)
	res.Spec.Encoding.Color = &viewspec.Channel{Field: "team", Colors: map[string]string{
		"first": strings.ToUpper(seriesColor(1)), "2": "var(--ink)", "unused": "#fff",
	}}
	r := lintForTest(t, res, SVG{})
	if !warningAt(r, "duplicate-color", "series[1]") || !warningAt(r, "unchecked-color", "series[2]") ||
		warningAt(r, "duplicate-color", last) {
		t.Fatalf("expected only visible overrides to change the palette: %+v", r)
	}
}

func TestLintCompositesHexAndRendererOpacity(t *testing.T) {
	for input, want := range map[string][3]byte{
		"#000": {}, "#FfF": {255, 255, 255}, "#1234": {192, 196, 201},
		"#00000080": {127, 127, 127}, "#Ff00FF00": {255, 255, 255},
	} {
		if got, ok := compositeOnWhite(input, 1); !ok || got != want {
			t.Errorf("%q produced %v, want %v", input, got, want)
		}
	}
	for _, input := range []string{"#ggg", "white", "fff", "#12345", "rgb(1,2,3)"} {
		if _, ok := compositeOnWhite(input, 1); ok {
			t.Errorf("guessed unsupported color %q", input)
		}
	}
	if whiteContrast([3]byte{}) != 21 || whiteContrast([3]byte{255, 255, 255}) != 1 {
		t.Fatal("unexpected black/white contrast")
	}
	opacity := 0.6
	res := resolvedChart(viewspec.ChartLine, "A", []float64{1, 2})
	res.ColorSeries = 1
	res.Spec.Encoding.Color = &viewspec.Channel{Field: "team", Opacity: &opacity, Colors: map[string]string{"A": "#000"}}
	// A series with 60% opacity must not fade twice in SVG. Both
	// renderers should flag the same line when it drops below 3:1.
	doc, err := (SVG{}).Render(res)
	if err != nil || !strings.Contains(doc, `opacity="0.6"`) || strings.Contains(doc, `stroke-opacity=`) {
		t.Fatalf("unexpected line style: %v %s", err, doc)
	}
	for _, renderer := range []Renderer{SVG{}, ECharts{}} {
		opacity = 0.6
		if warningAt(lintForTest(t, res, renderer), "low-contrast", "series[0]") {
			t.Errorf("%s: a 60%% black line should pass", renderer.Name())
		}
		opacity = 0.36
		if !warningAt(lintForTest(t, res, renderer), "low-contrast", "series[0]") {
			t.Errorf("%s: a 36%% black line should be flagged", renderer.Name())
		}
	}
}

func TestLintFitsTheFigureAndSkipsThinnedTicks(t *testing.T) {
	res := resolvedChart(viewspec.ChartBar, "team", []float64{1, 2})
	res.Spec.Figure = &viewspec.Figure{Width: 320}
	res.Labels = []string{strings.Repeat("週", 11), strings.Repeat("月", 11)}
	svg := lintForTest(t, res, SVG{})
	html := lintForTest(t, res, ECharts{})
	if svg.Width != 320 || svg.Height != 480 || html.Height != 360 || !warningAt(svg, "label-overlap", "x.labels[1]") {
		t.Fatalf("expected overlapping wide labels at this size: %+v, %+v", svg, html)
	}
	res.Spec.Figure.Width = 800
	if r := lintForTest(t, res, SVG{}); len(r.Warnings) != 0 {
		t.Fatalf("expected room for both labels: %+v", r)
	}
	res.Labels = make([]string, 20) // SVG draws only every other label here.
	for i := range res.Labels {
		res.Labels[i] = "short"
	}
	res.Labels[1] = strings.Repeat("x", 60)
	if r := lintForTest(t, res, SVG{}); len(r.Warnings) != 0 {
		t.Fatalf("flagged a hidden SVG label: %+v", r)
	}
	if r := lintForTest(t, res, ECharts{}); !warningAt(r, "label-overlap", "x.labels[1]") {
		t.Fatalf("missed crowding before automatic HTML tick selection: %+v", r)
	}
}

func TestLintLegendAndGridCoverage(t *testing.T) {
	res := resolvedChart(viewspec.ChartLine, strings.Repeat("x", 120), []float64{1, 2})
	if !warningAt(lintForTest(t, res, SVG{}), "legend-overflow", "series[0]") ||
		warningAt(lintForTest(t, res, ECharts{}), "legend-scroll", "legend") {
		t.Fatal("only SVG draws a single line's legend")
	}
	res.Series = append(res.Series, viewspec.Series{Label: "comparison"})
	if !warningAt(lintForTest(t, res, ECharts{}), "legend-scroll", "legend") {
		t.Fatal("expected a scrolling HTML legend")
	}
	res = viewspec.Resolved{Chart: viewspec.ChartTimeline, Grid: &viewspec.Grid{Rows: make([]string, 40)}}
	res.Grid.Rows[0] = strings.Repeat("語", 10)
	r := lintForTest(t, res, SVG{})
	if !warningAt(r, "label-overlap", "y.labels") || !warningAt(r, "label-overflow", "y.labels[0]") {
		t.Fatalf("missed crowded or clipped row labels: %+v", r)
	}
	for _, chart := range []viewspec.ChartType{viewspec.ChartGauge, viewspec.ChartTreemap} {
		if !warningAt(lintForTest(t, viewspec.Resolved{Chart: chart}, SVG{}), "unchecked-chart", "mark") {
			t.Errorf("should explain missing checks for %s", chart)
		}
	}
}

func TestLintUsesFiniteValuesAndRespectsTheBaseline(t *testing.T) {
	res := resolvedChart(viewspec.ChartLine, "value", []float64{91, math.NaN(), 93})
	res.Spec.Encoding.Y = []viewspec.Channel{{Field: "value", Domain: []float64{0, 100}}}
	if !warningAt(lintForTest(t, res, SVG{}), "narrow-data-range", "y.domain") {
		t.Fatal("missed 2% of explicit domain")
	}
	res.Chart = viewspec.ChartBar
	if warningAt(lintForTest(t, res, SVG{}), "narrow-data-range", "y.domain") {
		t.Fatal("the bar extends from zero to 93")
	}
	res.Chart = viewspec.ChartLine
	res.Lines = []viewspec.RefLine{{Y: 10}}
	if warningAt(lintForTest(t, res, ECharts{}), "narrow-data-range", "y.domain") {
		t.Fatal("a reference line needs the extra range")
	}
	res.Lines[0].Y = 120
	if _, err := Lint(res, ECharts{}); err == nil || !strings.Contains(err.Error(), "outside explicit domain") {
		t.Fatalf("lint should preserve render errors: %v", err)
	}
}
