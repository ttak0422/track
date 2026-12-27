package render

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// updateGolden rewrites the testdata/*.svg golden files instead of comparing against them: run
// `go test ./internal/track/render -run SVGGolden -update` after an intentional rendering change.
var updateGolden = flag.Bool("update", false, "update SVG golden files")

func goldenCases() map[string]viewspec.Resolved {
	xy := []string{"a", "b", "c"}
	return map[string]viewspec.Resolved{
		"line": {
			Spec: viewspec.Spec{Title: "Line"}, Chart: viewspec.ChartLine,
			Labels: xy,
			Series: []viewspec.Series{{Label: "S1", Values: []float64{1, math.NaN(), 3}}},
		},
		"bar": {
			Spec: viewspec.Spec{Title: "Bar"}, Chart: viewspec.ChartBar,
			Labels: xy,
			Series: []viewspec.Series{
				{Label: "S1", Values: []float64{1, 2, 3}},
				{Label: "S2", Values: []float64{3, 2, 1}},
			},
		},
		"scatter": {
			Spec: viewspec.Spec{Title: "Scatter"}, Chart: viewspec.ChartScatter,
			Labels: xy,
			Series: []viewspec.Series{{Label: "S1", Values: []float64{1, 2, 3}}},
		},
		// Area: the line plus a translucent fill down to the zero baseline, broken at NaN gaps.
		"area": {
			Spec: viewspec.Spec{Title: "Area"}, Chart: viewspec.ChartArea,
			Labels: []string{"a", "b", "c", "d"},
			Series: []viewspec.Series{{Label: "S1", Values: []float64{1, 2, math.NaN(), 3}}},
		},
		// Candlestick: series come in the fixed open/high/low/close order; the second candle falls
		// (close < open) so it draws red, and the incomplete third candle is skipped.
		"candlestick": {
			Spec: viewspec.Spec{Title: "OHLC"}, Chart: viewspec.ChartCandlestick,
			Labels: xy,
			Series: []viewspec.Series{
				{Label: "open", Values: []float64{10, 13, 11}},
				{Label: "high", Values: []float64{14, 13, 12}},
				{Label: "low", Values: []float64{9, 8, math.NaN()}},
				{Label: "close", Values: []float64{13, 9, 11}},
			},
		},
		// Candlestick extras: an MA line rides the price scale; the y2 volume bars are skipped (this
		// renderer has a single value scale) and the legend lists only the drawn extra.
		"candlestick-extras": {
			Spec: viewspec.Spec{Title: "OHLC+MA"}, Chart: viewspec.ChartCandlestick,
			Labels: xy,
			Series: []viewspec.Series{
				{Label: "open", Values: []float64{10, 13, 11}},
				{Label: "high", Values: []float64{14, 13, 12}},
				{Label: "low", Values: []float64{9, 8, 10}},
				{Label: "close", Values: []float64{13, 9, 11}},
				{Label: "MA2", Values: []float64{math.NaN(), 11, 10}, Axis: "y", Mark: viewspec.ChartLine},
				{Label: "Vol", Values: []float64{100, 200, 150}, Axis: "y2", Mark: viewspec.ChartBar, Rise: []int8{1, -1, 1}},
			},
		},
		"bubble": {
			Spec: viewspec.Spec{Title: "Bubble"}, Chart: viewspec.ChartBubble,
			Series: []viewspec.Series{{Label: "S1", Points: []viewspec.Point{
				{X: 1, Y: 2, R: 5},
				{X: 3, Y: 4, R: 12},
				{X: 2, Y: math.NaN(), R: 4}, // missing y is skipped, not plotted at the origin
			}}},
		},
		"hbar": {
			Spec: viewspec.Spec{Title: "Ranking"}, Chart: viewspec.ChartHBar,
			Labels: xy,
			Series: []viewspec.Series{{Label: "S1", Values: []float64{3, 2, 1}}},
		},
		// Stacked bars: segments pile up per category (negatives grow down) and the value axis spans
		// the stack totals, not the individual values.
		"bar-stack": {
			Spec: viewspec.Spec{Title: "Stacked"}, Chart: viewspec.ChartBar, Stacked: true,
			Labels: xy,
			Series: []viewspec.Series{
				{Label: "S1", Values: []float64{1, 2, 3}},
				{Label: "S2", Values: []float64{3, math.NaN(), -1}},
			},
		},
		// The resolved shape of a color-channel split: one series per category, labeled with the
		// category value, aligned to the shared x axis with NaN gaps.
		"line-color": {
			Spec: viewspec.Spec{Title: "By entity"}, Chart: viewspec.ChartLine,
			Labels: xy,
			Series: []viewspec.Series{
				{Label: "A", Values: []float64{1, 2, math.NaN()}},
				{Label: "B", Values: []float64{10, math.NaN(), 30}},
			},
		},
		"line-overlay": {
			// Pin the series color to check that overlays leave the custom
			// line and its legend swatch in sync across palette changes.
			Spec: viewspec.Spec{Title: "Overlaid", Encoding: viewspec.Encoding{
				Color: &viewspec.Channel{Field: "name", Colors: map[string]string{"Index": "#4e79a7"}},
			}}, Chart: viewspec.ChartLine, ColorSeries: 1,
			Labels:  xy,
			Series:  []viewspec.Series{{Label: "Index", Values: []float64{1, 2, 3}}},
			Markers: []viewspec.Marker{{At: "b", Label: "event"}},
			Lines: []viewspec.RefLine{
				{Y: 2.5, Axis: "y", Label: "limit"},
				{Y: 9, Axis: "y", Label: "off-scale"}, // outside the value range → skipped
			},
			Bands: []viewspec.Band{
				{From: "b", To: "c", Label: "period"},
				{From: "x", To: "c"}, // unknown category → skipped
			},
			Callouts: []viewspec.Callout{
				{X: "c", Y: 3, Label: "peak"},
				{X: "zz", Y: 3, Label: "gone"}, // unknown category → skipped
			},
		},
		"heatmap": {
			Spec: viewspec.Spec{Title: "Heat"}, Chart: viewspec.ChartHeatmap,
			Grid: &viewspec.Grid{
				Cols:  []string{"Q1", "Q2"},
				Rows:  []string{"Tech", "Energy"},
				Cells: []viewspec.Cell{{Col: 0, Row: 0, Value: 1}, {Col: 1, Row: 0, Value: 9}, {Col: 0, Row: 1, Value: math.NaN()}},
			},
		},
		"timeline": {
			Spec: viewspec.Spec{Title: "Events"}, Chart: viewspec.ChartTimeline,
			Grid: &viewspec.Grid{
				Cols:  []string{"d1", "d2", "d3"},
				Rows:  []string{"AAPL", "MSFT"},
				Cells: []viewspec.Cell{{Col: 0, Row: 0, Value: 1}, {Col: 2, Row: 0, Value: 5}, {Col: 1, Row: 1, Value: math.NaN()}},
			},
		},
		// Treemap: grouped, diverging-colored leaves; the sizeless and valueless nodes are skipped.
		"treemap": {
			Spec: viewspec.Spec{
				Title:    "Industry map",
				Encoding: viewspec.Encoding{Color: &viewspec.Channel{Field: "change", Scale: viewspec.ScaleDiverging}},
			},
			Chart: viewspec.ChartTreemap,
			Tree: &viewspec.Tree{Nodes: []viewspec.TreeNode{
				{Label: "AAA", Group: "Tech", Size: 300, Value: 2},
				{Label: "BBB", Group: "Energy", Size: 120, Value: -4},
				{Label: "CCC", Group: "Tech", Size: 80, Value: 1},
				{Label: "DDD", Group: "Tech", Size: math.NaN(), Value: 1},
				{Label: "EEE", Group: "Energy", Size: 50, Value: math.NaN()},
			}},
		},
	}
}

func TestSVGGolden(t *testing.T) {
	for name, res := range goldenCases() {
		t.Run(name, func(t *testing.T) {
			got, err := SVG{}.Render(res)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", name+".svg")
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden (run with -update to create): %v", err)
			}
			if got != string(want) {
				t.Errorf("SVG output for %s differs from golden; run with -update if intended", name)
			}
		})
	}
}

func TestSVGUsesExplicitDomain(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Encoding: viewspec.Encoding{
			Y: []viewspec.Channel{{Field: "value", Domain: []float64{80, 120}}},
		}},
		Chart:  viewspec.ChartLine,
		Labels: []string{"a", "b"},
		Series: []viewspec.Series{{Label: "index", Values: []float64{87, 101}}},
	}
	out, err := (SVG{}).Render(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{">80.00<", ">100.00<", ">120.00<"} {
		if !strings.Contains(out, label) {
			t.Fatalf("explicit domain axis missing %s: %s", label, out)
		}
	}
}

func TestRenderRejectsDataOutsideExplicitDomain(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Encoding: viewspec.Encoding{
			Y: []viewspec.Channel{{Field: "value", Domain: []float64{80, 120}}},
		}},
		Chart:  viewspec.ChartLine,
		Labels: []string{"a"},
		Series: []viewspec.Series{{Label: "index", Values: []float64{121}}},
	}
	if _, err := (SVG{}).Render(res); err == nil || !strings.Contains(err.Error(), "outside explicit domain") {
		t.Fatalf("SVG error = %v, want outside-domain error", err)
	}
	if _, err := EChartsOptionJSON(res); err == nil || !strings.Contains(err.Error(), "outside explicit domain") {
		t.Fatalf("ECharts error = %v, want outside-domain error", err)
	}
}

func TestRenderRejectsOverlaysAndGaugeOutsideExplicitDomain(t *testing.T) {
	vband := viewspec.Resolved{
		Spec:  viewspec.Spec{Encoding: viewspec.Encoding{Y: []viewspec.Channel{{Field: "value", Domain: []float64{0, 10}}}}},
		Chart: viewspec.ChartLine, Labels: []string{"a"},
		Series: []viewspec.Series{{Label: "value", Values: []float64{5}}},
		VBands: []viewspec.VBand{{From: -1, To: 4}},
	}
	for name, render := range map[string]func(viewspec.Resolved) (string, error){
		"svg":     func(r viewspec.Resolved) (string, error) { return SVG{}.Render(r) },
		"echarts": func(r viewspec.Resolved) (string, error) { return EChartsOptionJSON(r) },
	} {
		if _, err := render(vband); err == nil || !strings.Contains(err.Error(), "vband") {
			t.Errorf("%s should reject an out-of-domain vband: %v", name, err)
		}
	}
	gauge := vband
	gauge.Chart = viewspec.ChartGauge
	gauge.Series = nil
	gauge.VBands = nil
	gauge.Gauge = &viewspec.Gauge{Value: 11, Min: 0, Max: 10}
	for name, render := range map[string]func(viewspec.Resolved) (string, error){
		"svg":     func(r viewspec.Resolved) (string, error) { return SVG{}.Render(r) },
		"echarts": func(r viewspec.Resolved) (string, error) { return EChartsOptionJSON(r) },
	} {
		if _, err := render(gauge); err == nil || !strings.Contains(err.Error(), "gauge value") {
			t.Errorf("%s should reject an out-of-domain gauge value: %v", name, err)
		}
	}
}

func TestSVGBubbleRenders(t *testing.T) {
	out, err := SVG{}.Render(goldenCases()["bubble"])
	if err != nil {
		t.Fatalf("bubble should render: %v", err)
	}
	// The two finite points draw circles; the NaN-y point is skipped.
	if n := strings.Count(out, "<circle"); n != 2 {
		t.Fatalf("expected 2 bubble circles, got %d", n)
	}
}

func TestSVGBubbleAppliesSeriesStyleAndAxisName(t *testing.T) {
	op := 0.42
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Encoding: viewspec.Encoding{
			Y: []viewspec.Channel{{Field: "value", AxisName: "score"}},
			Color: &viewspec.Channel{Field: "entity", Type: viewspec.Nominal, Opacity: &op,
				Colors: map[string]string{"buy": "#2d6a4f"}},
		}}, Chart: viewspec.ChartBubble, ColorSeries: 1,
		Series: []viewspec.Series{{Label: "buy", Points: []viewspec.Point{{X: 1, Y: 2, R: 4}}}},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `fill="#2d6a4f"`) || !strings.Contains(out, `fill-opacity="0.42"`) || !strings.Contains(out, "score") {
		t.Fatalf("bubble style or axis name missing: %s", out)
	}
}

func TestSVGThinsDenseCategoryLabels(t *testing.T) {
	// A daily series has far more categories than fit as axis labels; only every step-th is drawn.
	labels := make([]string, 90)
	values := make([]float64, 90)
	for i := range labels {
		labels[i] = fmt.Sprintf("2026-01-%02d", i)
		values[i] = float64(i)
	}
	res := viewspec.Resolved{
		Spec: viewspec.Spec{}, Chart: viewspec.ChartLine,
		Labels: labels,
		Series: []viewspec.Series{{Label: "S", Values: values}},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	drawn := strings.Count(out, "2026-01-")
	if drawn >= 90 || drawn < 5 {
		t.Fatalf("dense labels should thin to a readable count, drew %d", drawn)
	}
	// The first category is always labeled.
	if !strings.Contains(out, ">2026-01-00<") {
		t.Fatalf("first label missing: %s", out)
	}
}

func TestSVGComboDrawsBarsAndLine(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{}, Chart: viewspec.ChartBar,
		Labels: []string{"a", "b", "c"},
		Series: []viewspec.Series{
			{Label: "vol", Values: []float64{1, 2, 3}, Mark: viewspec.ChartBar},
			{Label: "idx", Values: []float64{3, 4, 5}, Mark: viewspec.ChartLine},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	// Bars only for the bar series, plus a polyline for the line series.
	if n := strings.Count(out, "<rect"); n != 1+1+3+2 { // background + border + 3 bars + 2 legend swatches
		t.Fatalf("want 3 bar rects (plus background/border/legend), got %d rects: %s", n, out)
	}
	if !strings.Contains(out, "<polyline") {
		t.Fatalf("line series missing: %s", out)
	}
}

// The value axis follows the mark, not the data: line and scatter compare nearby values and need the
// data's own range, while bar and area encode magnitude from zero and must keep it on the axis. The
// golden cases all sit next to zero, where the two rules agree; an index hovering around 100 is where
// they part, and where dropping the distinction turns a 12% fall into a flat line.
func TestValueRangeFollowsTheMark(t *testing.T) {
	series := []viewspec.Series{{Label: "index", Values: []float64{97, 102, 88}}}
	for _, tc := range []struct {
		name     string
		chart    viewspec.ChartType
		wantZero bool
	}{
		{"line", viewspec.ChartLine, false},
		{"scatter", viewspec.ChartScatter, false},
		{"bar", viewspec.ChartBar, true},
		{"hbar", viewspec.ChartHBar, true},
		{"area", viewspec.ChartArea, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lo, hi := valueRange(viewspec.Resolved{Chart: tc.chart, Labels: []string{"a", "b", "c"}, Series: series})
			wantLo := 88.0
			if tc.wantZero {
				wantLo = 0
			}
			if lo != wantLo || hi != 102 {
				t.Fatalf("%s axis = [%g,%g], want [%g,102]", tc.name, lo, hi, wantLo)
			}
		})
	}
}

// One bar series is enough to pin zero: a combo chart's bars are measured from a baseline even when
// the chart as a whole is a line.
func TestValueRangeComboWithABarKeepsZero(t *testing.T) {
	res := viewspec.Resolved{
		Chart: viewspec.ChartLine, Labels: []string{"a", "b"},
		Series: []viewspec.Series{
			{Label: "index", Values: []float64{98, 102}, Mark: viewspec.ChartLine},
			{Label: "volume", Values: []float64{40, 60}, Mark: viewspec.ChartBar},
		},
	}
	if lo, hi := valueRange(res); lo != 0 || hi != 102 {
		t.Fatalf("combo axis = [%g,%g], want [0,102]", lo, hi)
	}
}

// A candlestick's numbers are prices, so its axis is the price range — zero is not a baseline there.
func TestValueRangeCandlestickSpansPrices(t *testing.T) {
	res := viewspec.Resolved{
		Chart: viewspec.ChartCandlestick, Labels: []string{"a", "b"},
		Series: []viewspec.Series{
			{Label: "open", Values: []float64{97, 101}},
			{Label: "high", Values: []float64{103, 104}},
			{Label: "low", Values: []float64{95, 99}},
			{Label: "close", Values: []float64{101, 100}},
		},
	}
	if lo, hi := valueRange(res); lo != 95 || hi != 104 {
		t.Fatalf("candlestick axis = [%g,%g], want the price range [95,104]", lo, hi)
	}
}

func TestSVGCalloutDrawsBubble(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{}, Chart: viewspec.ChartLine,
		Labels:   []string{"a", "b", "c"},
		Series:   []viewspec.Series{{Label: "S", Values: []float64{1, 5, 3}}},
		Callouts: []viewspec.Callout{{X: "b", Y: 5, Label: "peak"}, {X: "zz", Y: 5, Label: "unknown x"}},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	// The known point draws a dot, a leader, and the bubble box with its text.
	for _, want := range []string{"<circle", `rx="3"`, ">peak<"} {
		if !strings.Contains(out, want) {
			t.Errorf("callout output missing %q: %s", want, out)
		}
	}
	// The callout whose x matches no category is skipped.
	if strings.Contains(out, "unknown x") {
		t.Fatalf("unknown-category callout should be skipped: %s", out)
	}
}

func TestSVGMarkerLinksSource(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{}, Chart: viewspec.ChartLine,
		Labels: []string{"a", "b"},
		Series: []viewspec.Series{{Label: "S", Values: []float64{1, 2}}},
		Markers: []viewspec.Marker{
			{At: "a", Label: "linked", Href: "https://example.com/x?a=1&b=2"},
			{At: "b", Label: "plain"},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	// The linked marker wraps in an escaped anchor; the plain one stays a bare line.
	if !strings.Contains(out, `<a href="https://example.com/x?a=1&amp;b=2" target="_blank" rel="noopener">`) {
		t.Fatalf("linked marker should wrap in an anchor: %s", out)
	}
	if n := strings.Count(out, "<a "); n != 1 {
		t.Fatalf("only the linked marker gets an anchor, got %d: %s", n, out)
	}
}

func TestSVGStackedHBarPilesSegments(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{}, Chart: viewspec.ChartHBar, Stacked: true,
		Labels: []string{"a"},
		Series: []viewspec.Series{
			{Label: "S1", Values: []float64{2}},
			{Label: "S2", Values: []float64{3}},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	// Both segments draw, in their series colors.
	for si := range res.Series {
		if !strings.Contains(out, `fill="`+seriesColor(si)+`"`) {
			t.Errorf("stacked hbar missing segment for series %d", si)
		}
	}
}

func TestSVGCandlestickColorsAndSkips(t *testing.T) {
	out, err := SVG{}.Render(goldenCases()["candlestick"])
	if err != nil {
		t.Fatal(err)
	}
	// Two complete candles: one up (green), one down (red); the NaN-low candle is skipped and the
	// OHLC component series never show up as a legend.
	if n := strings.Count(out, `<rect x="`); n != 3 { // plot border + 2 bodies
		t.Fatalf("expected 2 candle bodies, got %d rects", n-1)
	}
	if !strings.Contains(out, candleUp) || !strings.Contains(out, candleDown) {
		t.Fatalf("candles should color up/down: %s", out)
	}
	if strings.Contains(out, ">open<") || strings.Contains(out, ">close<") {
		t.Fatalf("OHLC components should not be legend entries: %s", out)
	}
}

func TestSVGTreemapGroupsColorsAndSkips(t *testing.T) {
	out, err := SVG{}.Render(goldenCases()["treemap"])
	if err != nil {
		t.Fatal(err)
	}
	// Group heading bands and their labels; leaf labels of the drawable nodes.
	for _, want := range []string{">Tech<", ">Energy<", ">AAA<", ">BBB<", ">CCC<"} {
		if !strings.Contains(out, want) {
			t.Errorf("treemap missing %q: %s", want, out)
		}
	}
	// Diverging endpoints: the most negative node (BBB, -4) hits candleDown; +2 sits halfway to
	// candleUp on the zero-symmetric [-4, 4] domain, and no leaf reaches full green.
	if !strings.Contains(out, `fill="`+candleDown+`"`) {
		t.Errorf("most negative leaf should be the full market red: %s", out)
	}
	if !strings.Contains(out, `fill="`+divergeColor(0.75)+`"`) {
		t.Errorf("+2 on [-4,4] should sit halfway into the green ramp: %s", out)
	}
	// Undrawable nodes are skipped.
	for _, gone := range []string{">DDD<", ">EEE<"} {
		if strings.Contains(out, gone) {
			t.Errorf("undrawable node %s should be skipped: %s", gone, out)
		}
	}
}

func TestSVGTreemapFlatSequential(t *testing.T) {
	res := viewspec.Resolved{
		Spec:  viewspec.Spec{},
		Chart: viewspec.ChartTreemap,
		Tree: &viewspec.Tree{Nodes: []viewspec.TreeNode{
			{Label: "A", Size: 3, Value: 1},
			{Label: "B", Size: 1, Value: 9},
		}},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	// No groups: no heading band gray, and the sequential ramp colors the extremes.
	if strings.Contains(out, `fill="#e6e6e6"`) {
		t.Fatalf("flat treemap should not draw heading bands: %s", out)
	}
	for _, want := range []string{`fill="` + heatColor(0) + `"`, `fill="` + heatColor(1) + `"`} {
		if !strings.Contains(out, want) {
			t.Errorf("sequential treemap missing %q: %s", want, out)
		}
	}
}

// TestSquarifyPartitionsExactly pins the layout invariants: every rectangle stays inside the frame
// and the areas match the weights' share of it (the treemap's one load-bearing proportionality).
func TestSquarifyPartitionsExactly(t *testing.T) {
	weights := []float64{6, 6, 4, 3, 2, 2, 1}
	frame := rectF{10, 20, 400, 300}
	rects := squarify(weights, frame)
	total := 0.0
	for _, w := range weights {
		total += w
	}
	areaSum := 0.0
	for i, r := range rects {
		if r.x < frame.x-0.01 || r.y < frame.y-0.01 ||
			r.x+r.w > frame.x+frame.w+0.01 || r.y+r.h > frame.y+frame.h+0.01 {
			t.Errorf("rect %d escapes the frame: %+v", i, r)
		}
		want := weights[i] / total * frame.w * frame.h
		if math.Abs(r.w*r.h-want) > 0.01 {
			t.Errorf("rect %d area = %v, want %v", i, r.w*r.h, want)
		}
		areaSum += r.w * r.h
	}
	if math.Abs(areaSum-frame.w*frame.h) > 0.01 {
		t.Errorf("areas should tile the frame: %v vs %v", areaSum, frame.w*frame.h)
	}
}

func TestSVGHeatmapDivergingRamp(t *testing.T) {
	res := goldenCases()["heatmap"]
	res.Spec.Encoding = viewspec.Encoding{Color: &viewspec.Channel{Field: "v", Scale: viewspec.ScaleDiverging}}
	res.Grid.Cells = []viewspec.Cell{{Col: 0, Row: 0, Value: -9}, {Col: 1, Row: 0, Value: 9}}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	// The extremes hit the market endpoints, and the legend spans the zero-symmetric domain.
	for _, want := range []string{`fill="` + candleDown + `"`, `fill="` + candleUp + `"`, ">-9.00<", ">9.00<"} {
		if !strings.Contains(out, want) {
			t.Errorf("diverging heatmap missing %q: %s", want, out)
		}
	}
}

func TestSVGSelfContainedNoCDN(t *testing.T) {
	out, err := SVG{}.Render(goldenCases()["line"])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "cdn") || strings.Contains(out, "<script") {
		t.Fatalf("svg output must be static (no script/CDN): %s", out)
	}
	if !strings.HasPrefix(out, "<?xml") {
		t.Fatalf("svg output should start with xml decl: %.40s", out)
	}
}

func TestSVGRegistered(t *testing.T) {
	if _, err := Get("svg"); err != nil {
		t.Fatalf("svg should be registered: %v", err)
	}
}

func TestSVGSeriesStyleAndVBand(t *testing.T) {
	op := 0.42
	w := 2.4
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Encoding: viewspec.Encoding{
			Color: &viewspec.Channel{Field: "entity", Type: viewspec.Nominal, Opacity: &op,
				Colors: map[string]string{"buy": "#2d6a4f"}},
			Y: []viewspec.Channel{{Field: "v"}, {Field: "idx", Mark: viewspec.MarkLine, Width: &w, Dash: "dashed"}},
		}}, Chart: viewspec.ChartBar,
		Labels:      []string{"a", "b"},
		ColorSeries: 1,
		Series: []viewspec.Series{
			{Label: "buy", Values: []float64{1, 2}},
			{Label: "idx", Values: []float64{3, 4}, Mark: viewspec.ChartLine},
		},
		VBands: []viewspec.VBand{{From: 1, To: 3, Label: "high"}},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`fill="#2d6a4f"`, `opacity="0.42"`, `stroke-width="2.40"`, `stroke-dasharray="6 4"`} {
		if !strings.Contains(out, want) {
			t.Errorf("styled series missing %q: %s", want, out)
		}
	}
	// A vband shades a full-width rect inside the plot area; the label rides at its top edge.
	if !strings.Contains(out, `fill-opacity="0.15"`) || !strings.Contains(out, "high") {
		t.Fatalf("vband rect or label missing: %s", out)
	}
}

func TestSVGCandlestickExtraAppliesSeriesStyleAndAxisName(t *testing.T) {
	op := 0.42
	w := 2.4
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Encoding: viewspec.Encoding{Y: []viewspec.Channel{{
			Field: "ma", Mark: viewspec.MarkLine, Opacity: &op, Width: &w, Dash: "dashed", AxisName: "price",
		}}}}, Chart: viewspec.ChartCandlestick,
		Labels: []string{"a", "b"},
		Series: []viewspec.Series{
			{Label: "open", Values: []float64{10, 11}}, {Label: "high", Values: []float64{12, 13}},
			{Label: "low", Values: []float64{8, 9}}, {Label: "close", Values: []float64{11, 12}},
			{Label: "ma", Values: []float64{10, 11}, Mark: viewspec.ChartLine},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`stroke-width="2.40"`, `stroke-dasharray="6 4"`, `opacity="0.42"`, "price"} {
		if !strings.Contains(out, want) {
			t.Errorf("candlestick extra missing %q: %s", want, out)
		}
	}
}

func TestSVGTimelinePointColors(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Encoding: viewspec.Encoding{
			Color: &viewspec.Channel{Field: "side", Type: viewspec.Nominal,
				Colors: map[string]string{"buy": "#2d6a4f"}},
		}}, Chart: viewspec.ChartTimeline,
		Grid: &viewspec.Grid{
			Cols: []string{"d1", "d2"}, Rows: []string{"L1", "L2"},
			Cells: []viewspec.Cell{
				{Col: 0, Row: 0, Value: 1, Color: "buy"},
				{Col: 1, Row: 0, Value: 2, Color: "sell"},
			},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `fill="#2d6a4f"`) || !strings.Contains(out, `fill="#b23a22"`) {
		t.Fatalf("timeline dots should carry per-point colors: %s", out)
	}
	unsafe := res
	unsafe.Spec.Encoding.Color = &viewspec.Channel{Field: "side", Type: viewspec.Nominal,
		Colors: map[string]string{"buy": `red" onload="alert(1)`}}
	unsafeOut, _ := SVG{}.Render(unsafe)
	if strings.Contains(unsafeOut, `onload="`) {
		t.Fatalf("timeline colors must stay inside the SVG attribute: %s", unsafeOut)
	}
}

func TestSVGGaugeDrawsDial(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Title: "G"}, Chart: viewspec.ChartGauge,
		Gauge: &viewspec.Gauge{Value: 7, Min: -9, Max: 18},
		VBands: []viewspec.VBand{
			{From: 0, To: 5, Label: "low"},
			{From: 5, To: 10, Label: "medium"},
			{From: -9, To: 0, Label: "comfort"},
			{From: 10, To: 18, Label: "high"},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<path", `stroke="#3fae7a"`, `stroke="#cf4436"`, "7", "medium"} {
		if !strings.Contains(out, want) {
			t.Errorf("gauge output missing %q: %s", want, out)
		}
	}
}

func TestSVGBoxMarkersDrawCards(t *testing.T) {
	res := viewspec.Resolved{
		Spec: viewspec.Spec{Title: "T"}, Chart: viewspec.ChartLine,
		Labels: []string{"a", "b", "c"},
		Series: []viewspec.Series{{Label: "S1", Values: []float64{1, 2, 3}}},
		Markers: []viewspec.Marker{
			{At: "a", Label: "An event that happened early on", Href: "https://example.com/news", Box: true},
			{At: "b", Label: "plain marker", Box: false},
			{At: "c", Label: "Another event", Box: true},
		},
	}
	out, err := SVG{}.Render(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`stroke="#b9893a"`, "example.com", "An event that happened", `href="https://example.com/news"`} {
		if !strings.Contains(out, want) {
			t.Errorf("box card missing %q: %s", want, out)
		}
	}
	// Both cards drawn, alternating sides; classic markers keep vertical lines.
	if n := strings.Count(out, `stroke-width="0.8"`); n != 2 {
		t.Fatalf("want 2 box cards, got %d", n)
	}
	if !strings.Contains(out, `stroke="rgba(220,53,69,0.7)"`) {
		t.Fatalf("classic marker lines should still draw: %s", out)
	}
	if strings.Contains(out, `<rect x="`) && strings.Contains(out, ` y="-`) {
		t.Fatalf("box cards should stay inside the SVG viewport: %s", out)
	}
	unsafe := res
	unsafe.Markers = []viewspec.Marker{{At: "a", Label: "unsafe", Href: "javascript:alert(1)", Box: true}}
	unsafeOut, _ := SVG{}.Render(unsafe)
	if strings.Contains(unsafeOut, "javascript:") {
		t.Fatalf("SVG marker URLs must be scrubbed too: %s", unsafeOut)
	}
}
