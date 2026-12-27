package render

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// Pin the ECharts version loaded by standalone HTML charts.
const echartsCDN = "https://cdn.jsdelivr.net/npm/echarts@6.1.0"

func init() { Register(ECharts{}) }

// ECharts renders a resolved View Spec as a self-contained HTML page that draws the chart with Apache
// ECharts loaded from a CDN. Unlike the SVG renderer's static output, the page is interactive (hover
// tooltips, legend toggling), and unlike Chart.js — which it replaced — ECharts covers every drawing
// form natively: candlestick, heatmap (visualMap), category-lane scatter (timeline), per-point symbol
// sizes (bubble), and overlay geometry via built-in markLine/markArea.
type ECharts struct{}

// Name identifies this renderer for selection (track render --renderer echarts).
func (ECharts) Name() string { return "echarts" }

// Render builds the ECharts option from the resolved spec and embeds it in a complete HTML document.
func (ECharts) Render(res viewspec.Resolved) (string, error) {
	// The standalone page owns the annotation cards, so reserve their space here. Embedded charts
	// use the same option builder but render their cards in the web reader's rail; putting these
	// margins in the shared option leaves the embedded chart with almost no plot height.
	opt, err := echartsOption(res)
	if err != nil {
		return "", err
	}
	applyBoxMargins(opt, res)
	optJSON, err := json.Marshal(opt)
	if err != nil {
		return "", fmt.Errorf("marshal echarts option: %w", err)
	}
	title := res.Spec.Title
	if title == "" {
		title = "track chart"
	}
	return echartsPage(html.EscapeString(title), string(optJSON), res.Spec), nil
}

// EChartsOptionJSON builds the ECharts option object for a resolved spec, marshaled to JSON. It is
// the shared core behind the single-chart page (Render), embedded charts in a composed document
// (RenderDocument), and the web workspace's fenced-block endpoint (the frontend hands the option to
// its own ECharts instance, so chart semantics stay decided in Go). Everything emitted is pure JSON —
// per-point symbol sizes instead of size callbacks — so the option survives serialization. Go's json
// escapes <, >, & so the result is safe to inline inside a <script>.
func EChartsOptionJSON(res viewspec.Resolved) (string, error) {
	opt, err := echartsOption(res)
	if err != nil {
		return "", err
	}
	// The reader supplies theme-aware presentation defaults. Keep that intent separate from a
	// hand-written ECharts option's explicit palette or hidden markers. Standalone renderers ignore it.
	opt["_trackTheme"] = true
	optJSON, err := json.Marshal(opt)
	if err != nil {
		return "", fmt.Errorf("marshal echarts option: %w", err)
	}
	return string(optJSON), nil
}

// echartsOption maps a resolved drawing form onto the ECharts option shape.
func echartsOption(res viewspec.Resolved) (map[string]any, error) {
	if err := validateAxisDomains(res); err != nil {
		return nil, err
	}
	opt := map[string]any{
		"color":   seriesPalette,
		"tooltip": map[string]any{"trigger": tooltipTrigger(res.Chart)},
	}
	if res.Spec.Figure != nil {
		if err := res.Spec.Figure.Validate(res.Spec.Title); err != nil {
			return nil, err
		}
		// Figure titles are text above the plot, outside the canvas.
		opt["_trackFigure"] = struct {
			Title string `json:"title"`
			*viewspec.Figure
		}{res.Spec.Title, res.Spec.Figure}
	} else if res.Spec.Title != "" {
		opt["title"] = map[string]any{"text": res.Spec.Title, "left": echartsInset}
	}

	switch res.Chart {
	case viewspec.ChartHeatmap:
		buildHeatmap(opt, res)
	case viewspec.ChartTreemap:
		buildTreemap(opt, res)
	case viewspec.ChartTimeline:
		buildTimeline(opt, res)
	case viewspec.ChartBubble:
		buildBubble(opt, res)
	case viewspec.ChartCandlestick:
		buildCandlestick(opt, res)
	case viewspec.ChartHBar:
		buildHBar(opt, res)
	case viewspec.ChartGauge:
		buildGauge(opt, res)
	default: // line, area, bar, scatter — category x, numeric y series
		buildSeriesChart(opt, res)
	}

	applyAxisPointer(opt, res.Chart)
	applyGrid(opt, res.Chart)
	applyDataZoom(opt, res)
	applyOverlays(opt, res)
	applyInteraction(opt, res.Spec.Figure)
	return opt, nil
}

// Keep the axes inside the space below the legend, even in narrow dashboard
// panels. ECharts 6 includes axis names and end ticks in these bounds, while
// the older containLabel layout can draw them over the legend or off canvas.
func applyGrid(opt map[string]any, t viewspec.ChartType) {
	if t == viewspec.ChartTreemap {
		return // not a cartesian form: the treemap series carries its own placement
	}
	g := gridOf(opt)
	g["left"] = echartsInset
	g["outerBoundsMode"] = "same"
	if t == viewspec.ChartHeatmap {
		g["right"] = 90
		return
	}
	g["right"] = echartsInset
}

// tooltipTrigger picks the hover behavior: category charts read best with the whole axis slice
// (every series at the hovered category), point-shaped charts with the single hovered item.
func tooltipTrigger(t viewspec.ChartType) string {
	switch t {
	case viewspec.ChartBubble, viewspec.ChartTimeline, viewspec.ChartHeatmap, viewspec.ChartScatter, viewspec.ChartTreemap:
		return "item"
	}
	return "axis"
}

// applyAxisPointer refines the axis tooltip's hover guide by drawing form: bar-shaped charts
// highlight the hovered category band (shadow), continuous forms get a crosshair with axis value
// readouts. Item-triggered charts keep their plain per-point tooltip.
func applyAxisPointer(opt map[string]any, t viewspec.ChartType) {
	tooltip, ok := opt["tooltip"].(map[string]any)
	if !ok || tooltip["trigger"] != "axis" {
		return
	}
	switch t {
	case viewspec.ChartBar, viewspec.ChartHBar, viewspec.ChartCandlestick:
		tooltip["axisPointer"] = map[string]any{"type": "shadow"}
	default: // line, area
		tooltip["axisPointer"] = map[string]any{"type": "cross"}
	}
}

// echartsInset is the shared horizontal margin between the container edge and every chart
// element (title, legend, plot, zoom slider), so they align while keeping breathing room.
const echartsInset = 16

// dataZoomSliderThreshold is the category count past which a chart gets a visible range slider on
// top of the inside (Shift+wheel/pinch/drag) zoom: short series don't need one, dense time series
// (the shape that needs one) do.
// ponytail: fixed count cutoff; derive from label pixel density if charts get configurable widths
const dataZoomSliderThreshold = 30

// applyDataZoom derives zooming mechanically from the drawing form: every category-x chart gets an
// inside (Shift+wheel/pinch/drag) zoom on its x axis, and a dense one also gets the slider, so
// changing the visible range needs no spec vocabulary. Value-axis and grid forms (bubble, heatmap)
// stay unzoomed — range selection there reads as noise, not navigation.
func applyDataZoom(opt map[string]any, res viewspec.Resolved) {
	switch res.Chart {
	case viewspec.ChartLine, viewspec.ChartArea, viewspec.ChartBar, viewspec.ChartScatter, viewspec.ChartCandlestick:
	default:
		return
	}
	zooms := []any{map[string]any{
		"type": "inside", "xAxisIndex": 0,
		// A plain wheel keeps scrolling the page — an ECharts inside-zoom otherwise eats every wheel
		// event over the plot, trapping the reader's scroll mid-note. Zooming asks for Shift+wheel
		// (pinch and the slider still work unmodified).
		"zoomOnMouseWheel": "shift",
	}}
	// ECharts' default leaves a disproportionately deep empty band under short category charts.
	// Dense charts overwrite this below when the visible slider needs its own strip.
	gridOf(opt)["bottom"] = 24
	if f := res.Spec.Figure; f != nil && (f.Interaction == "inspect" || f.Interaction == "static") {
		return
	}
	if len(res.Labels) > dataZoomSliderThreshold {
		// The slider owns the bottom edge (the legend sits up top); the grid shrinks so the x labels
		// keep their room.
		zooms = append(zooms, map[string]any{
			"type": "slider", "xAxisIndex": 0, "bottom": 10, "height": 16,
			"left": echartsInset, "right": echartsInset,
		})
		gridOf(opt)["bottom"] = 64
	}
	opt["dataZoom"] = zooms
}

// applyLegend places the legend between the title and the plot, left-aligned under the title so
// the color→series key reads before the chart; without a title it sits flush with the top edge.
// The plot is pushed down to clear both rows.
func applyLegend(opt map[string]any, labels []string) {
	if len(labels) == 0 {
		return
	}
	top, gridTop := 4, 30
	if _, ok := opt["title"]; ok {
		top, gridTop = 34, 62
	}
	opt["legend"] = map[string]any{
		"data": labels, "type": "scroll", "top": top, "left": echartsInset, "right": echartsInset,
	}
	gridOf(opt)["top"] = gridTop
}

// gridOf returns the option's grid map, creating it if needed, so placement tweaks from different
// helpers merge instead of clobbering each other.
func gridOf(opt map[string]any) map[string]any {
	g, ok := opt["grid"].(map[string]any)
	if !ok {
		g = map[string]any{}
		opt["grid"] = g
	}
	return g
}

// buildSeriesChart handles the shared category-x forms: line, area, bar, and scatter.
func buildSeriesChart(opt map[string]any, res viewspec.Resolved) {
	axisHasBaselineForm := [3]bool{}
	axisHasSeries := [3]bool{}
	for i, s := range res.Series {
		axis := axisIndex(s.Axis)
		axisHasSeries[axis] = true
		form := res.SeriesForm(i)
		if form != viewspec.ChartLine && form != viewspec.ChartScatter {
			axisHasBaselineForm[axis] = true
		}
	}
	// Line/scatter-only category plots meet the edge of the category range. Bars and areas need the
	// half-category padding so their first and last marks are not clipped.
	boundaryGap := axisHasBaselineForm[0] || axisHasBaselineForm[1] || axisHasBaselineForm[2]
	x := map[string]any{"type": "category", "data": res.Labels, "boundaryGap": boundaryGap}
	if !boundaryGap && len(res.Labels) > 1 {
		// Keep the first and last labels inside the plot when ECharts changes
		// its tick interval in response to the available width.
		x["axisLabel"] = map[string]any{
			"alignMinLabel": "left", "alignMaxLabel": "right",
			"showMinLabel": true, "showMaxLabel": true,
		}
	}
	opt["xAxis"] = x

	nAxes := 1
	for _, s := range res.Series {
		if a := axisIndex(s.Axis); a+1 > nAxes {
			nAxes = a + 1
		}
	}
	valueAxis := func(axis int) map[string]any {
		out := map[string]any{"type": "value"}
		axisName := []string{"y", "y2", "y3"}[axis]
		if name := res.AxisName(axisName); name != "" {
			out["name"] = name
		}
		if lo, hi, ok := res.AxisDomain(axisName); ok {
			out["min"], out["max"] = lo, hi
			out["scale"] = true
			out["boundaryGap"] = []any{0, 0}
			return out
		}
		if axisHasSeries[axis] && !axisHasBaselineForm[axis] {
			// Comparisons between nearby values need their data range, rather than an unrelated zero
			// baseline. Symmetric lower breathing room also keeps the first point off the plot edge.
			out["scale"] = true
			out["boundaryGap"] = []any{"6%", "12%"}
		} else {
			// Bar and area encode magnitude from their baseline, so zero remains visually meaningful.
			out["boundaryGap"] = []any{0, "12%"}
		}
		return out
	}
	yAxes := []any{valueAxis(0)}
	for axis := 1; axis < nAxes; axis++ {
		// Keep the secondary/tertiary axes' gridlines off the chart area so the scales don't
		// collide. y3 sits on the right, offset beyond y2, so both price overlays stay readable.
		extra := valueAxis(axis)
		extra["splitLine"] = map[string]any{"show": false}
		if axis >= 2 {
			extra["position"] = "right"
			extra["offset"] = 60
		}
		yAxes = append(yAxes, extra)
	}
	opt["yAxis"] = yAxes

	var series []any
	var legend []string
	for i, s := range res.Series {
		form := res.SeriesForm(i) // per-series mark overrides compose bars and lines in one chart
		es := map[string]any{
			"name": s.Label,
			"type": echartsSeriesType(form),
			"data": seriesData(s),
		}
		if seriesHasHref(s) {
			es["cursor"] = "pointer"
		}
		applySeriesStyle(es, res, i, form, i)
		if form == viewspec.ChartLine || form == viewspec.ChartArea {
			es["connectNulls"] = false // explicit missing observations must never be interpolated
			// No vertex dots, matching the SVG renderer's plain polyline; the axis tooltip still
			// highlights the hovered point.
			es["showSymbol"] = false
		}
		if res.Stacked && form == viewspec.ChartBar {
			es["stack"] = "total"
		}
		if a := axisIndex(s.Axis); a > 0 {
			es["yAxisIndex"] = a
		}
		series = append(series, es)
		legend = append(legend, s.Label)
	}
	opt["series"] = series
	if len(legend) == 1 {
		axis := axisIndex(res.Series[0].Axis)
		// An explicit axisName wins; otherwise the single series names its own axis.
		ax := yAxes[axis].(map[string]any)
		if _, has := ax["name"]; !has {
			ax["name"] = legend[0]
		}
	} else {
		applyLegend(opt, legend)
	}
}

// axisIndex maps a y-series axis assignment onto the position in the yAxis array (y→0, y2→1, y3→2).
func axisIndex(axis string) int {
	switch axis {
	case "y2":
		return 1
	case "y3":
		return 2
	}
	return 0
}

// applySeriesStyle applies the resolved channel style to an ECharts series. seriesIndex addresses the
// resolved series (so candlestick extras find their y channel), while paletteIndex preserves the
// renderer's visual slot when synthetic series such as OHLC occupy the first position.
func applySeriesStyle(es map[string]any, res viewspec.Resolved, seriesIndex int, form viewspec.ChartType, paletteIndex int) {
	if seriesIndex >= 0 && seriesIndex < len(res.Series) {
		if color, ok := res.SeriesColor(res.Series[seriesIndex].Label); ok {
			es["color"] = color
		}
	}
	op := res.SeriesOpacity(seriesIndex)
	if op != nil {
		es["itemStyle"] = map[string]any{"opacity": *op}
	}
	if form == viewspec.ChartLine || form == viewspec.ChartArea {
		var lineStyle map[string]any
		if w, ok := res.SeriesWidth(seriesIndex); ok {
			lineStyle = map[string]any{"width": w}
		}
		if dash := res.SeriesDash(seriesIndex); dash != "" {
			if lineStyle == nil {
				lineStyle = map[string]any{}
			}
			lineStyle["type"] = dash
		}
		if op != nil {
			if lineStyle == nil {
				lineStyle = map[string]any{}
			}
			lineStyle["opacity"] = *op
		}
		if lineStyle != nil {
			es["lineStyle"] = lineStyle
		}
	}
	if form == viewspec.ChartArea {
		areaStyle := map[string]any{"origin": "start"}
		if op != nil {
			areaStyle["color"] = seriesBaseColor(res, seriesIndex, paletteIndex)
			areaStyle["opacity"] = *op
		} else {
			areaStyle["color"] = seriesFillColor(res, seriesIndex, paletteIndex)
		}
		es["areaStyle"] = areaStyle
	}
}

func seriesBaseColor(res viewspec.Resolved, seriesIndex, paletteIndex int) string {
	if seriesIndex >= 0 && seriesIndex < len(res.Series) {
		if color, ok := res.SeriesColor(res.Series[seriesIndex].Label); ok {
			return color
		}
	}
	return seriesColor(paletteIndex)
}

// seriesData emits a series' data items: bare numbers normally, {value, ...} objects when the spec's
// provenance channels put extras on the data. ECharts hands an item's fields to event/tooltip params
// untouched, so the frontend reads href/detail from params.data — the option stays pure JSON.
func seriesData(s viewspec.Series) []any {
	vals := floatsToJSON(s.Values)
	if len(s.Extras) == 0 {
		return vals
	}
	out := make([]any, len(vals))
	for i, v := range vals {
		item := map[string]any{"value": v}
		if i < len(s.Extras) {
			addPointExtra(item, &s.Extras[i])
		}
		out[i] = item
	}
	return out
}

// seriesHasHref reports whether any datum carries a click target (a source link or a note
// reference), which turns the hover cursor into a pointer so the affordance is visible.
func seriesHasHref(s viewspec.Series) bool {
	for _, ex := range s.Extras {
		if ex.Href != "" || ex.Note != "" {
			return true
		}
	}
	return false
}

// echartsSeriesType maps the category-x drawing forms to ECharts series types; an area is a line with
// an areaStyle (set by the caller).
func echartsSeriesType(t viewspec.ChartType) string {
	switch t {
	case viewspec.ChartArea:
		return "line"
	case viewspec.ChartScatter:
		return "scatter"
	case viewspec.ChartBar:
		return "bar"
	}
	return "line"
}

// buildHBar draws a ranking: categories run down the y-axis (inverse keeps the first — often the
// top-sorted — label at the top, matching the SVG renderer) and the measure runs along x.
func buildHBar(opt map[string]any, res viewspec.Resolved) {
	xAxis := map[string]any{"type": "value"}
	if name := res.AxisName("y"); name != "" {
		xAxis["name"] = name
	}
	opt["xAxis"] = xAxis
	opt["yAxis"] = map[string]any{"type": "category", "data": res.Labels, "inverse": true}
	var series []any
	var legend []string
	for i, s := range res.Series {
		es := map[string]any{"name": s.Label, "type": "bar", "data": seriesData(s)}
		if seriesHasHref(s) {
			es["cursor"] = "pointer"
		}
		applySeriesStyle(es, res, i, viewspec.ChartBar, i)
		if res.Stacked {
			es["stack"] = "total"
		}
		series = append(series, es)
		legend = append(legend, s.Label)
	}
	opt["series"] = series
	applyLegend(opt, legend)
}

// buildBubble plots {x, y, r} points over linear axes, sizing each point individually (per-item
// symbolSize keeps the option pure JSON). A point missing a coordinate is skipped; a missing or
// non-positive radius falls back to a small visible default, like the other renderers.
func buildBubble(opt map[string]any, res viewspec.Resolved) {
	opt["xAxis"] = map[string]any{"type": "value"}
	yAxis := map[string]any{"type": "value"}
	if name := res.AxisName("y"); name != "" {
		yAxis["name"] = name
	}
	opt["yAxis"] = yAxis
	var series []any
	var legend []string
	for i, s := range res.Series {
		var data []any
		for _, p := range s.Points {
			if math.IsNaN(p.X) || math.IsNaN(p.Y) {
				continue
			}
			r := p.R
			if math.IsNaN(r) || r <= 0 {
				r = 4
			}
			// symbolSize is a diameter; the resolved radius matches the SVG renderer's pixels.
			item := map[string]any{"value": []any{p.X, p.Y}, "symbolSize": 2 * r}
			addPointExtra(item, p.Extra)
			data = append(data, item)
		}
		es := map[string]any{"name": s.Label, "type": "scatter", "data": data}
		applySeriesStyle(es, res, i, viewspec.ChartScatter, i)
		series = append(series, es)
		legend = append(legend, s.Label)
	}
	opt["series"] = series
	applyLegend(opt, legend)
}

// buildCandlestick draws OHLC candles over the category x-axis. ECharts item order is
// [open, close, lowest, highest]; the resolved series come in CandleSeries (open/high/low/close)
// order. A candle missing any component is a null item (a gap), and the up/down colors match the SVG
// renderer's (green rising, red falling). Resolved series past the four components are the spec's
// explicit y channels — moving-average lines, volume bars — drawn as ordinary series over the candles
// (the candle series holds palette slot 0, so extra j naturally picks palette color j+1, matching the
// SVG renderer's assignment).
func buildCandlestick(opt map[string]any, res viewspec.Resolved) {
	opt["xAxis"] = map[string]any{"type": "category", "data": res.Labels}

	extras := res.Series[min(len(res.Series), len(viewspec.CandleSeries)):]
	primaryAxis := map[string]any{"type": "value", "scale": true}
	if name := res.AxisName("y"); name != "" {
		primaryAxis["name"] = name
	}
	yAxes := []any{primaryAxis}
	usesY2, y2max := candleY2(extras)
	nAxes := 1
	for _, s := range extras {
		if axis := axisIndex(s.Axis); axis+1 > nAxes {
			nAxes = axis + 1
		}
	}
	for axisIndexValue := 1; axisIndexValue < nAxes; axisIndexValue++ {
		// y2 hosts volume-style bars under the candles: gridlines and labels stay off, and when
		// every y2 series is a bar its max is inflated 4x so the bars hug the bottom band. y3 is a
		// regular right-hand scale, offset beyond y2 like the category-x renderer.
		axis := map[string]any{"type": "value", "splitLine": map[string]any{"show": false}}
		if axisIndexValue == 1 {
			axis["axisLabel"] = map[string]any{"show": false}
			if usesY2 && y2max > 0 {
				axis["max"] = y2max
			}
		}
		if axisIndexValue >= 2 {
			axis["position"] = "right"
			axis["offset"] = 60
		}
		if name := res.AxisName([]string{"y", "y2", "y3"}[axisIndexValue]); name != "" {
			axis["name"] = name
		}
		yAxes = append(yAxes, axis)
	}
	opt["yAxis"] = yAxes

	var data []any
	if len(res.Series) >= len(viewspec.CandleSeries) {
		open, high, low, close := res.Series[0].Values, res.Series[1].Values, res.Series[2].Values, res.Series[3].Values
		for i := range res.Labels {
			if i >= len(open) || i >= len(high) || i >= len(low) || i >= len(close) ||
				math.IsNaN(open[i]) || math.IsNaN(high[i]) || math.IsNaN(low[i]) || math.IsNaN(close[i]) {
				data = append(data, nil)
				continue
			}
			var extra *viewspec.PointExtra
			if i < len(res.Series[0].Extras) {
				extra = &res.Series[0].Extras[i]
			}
			data = append(data, evidenceValue([]any{open[i], close[i], low[i], high[i]}, extra))
		}
	}
	series := []any{map[string]any{
		"type": "candlestick",
		"data": data,
		"itemStyle": map[string]any{
			"color": candleUp, "borderColor": candleUp,
			"color0": candleDown, "borderColor0": candleDown,
		},
	}}
	var legend []string
	for i, s := range extras {
		es := map[string]any{
			"name": s.Label,
			"type": echartsSeriesType(s.Mark),
			"data": candleExtraData(s),
		}
		seriesIndex := i + len(viewspec.CandleSeries)
		form := s.Mark
		if form == "" {
			form = viewspec.ChartLine
		}
		applySeriesStyle(es, res, seriesIndex, form, i+1)
		if s.Mark == viewspec.ChartLine || s.Mark == viewspec.ChartArea {
			es["showSymbol"] = false
		}
		if axis := axisIndex(s.Axis); axis > 0 {
			es["yAxisIndex"] = axis
		}
		series = append(series, es)
		legend = append(legend, s.Label)
	}
	opt["series"] = series
	applyLegend(opt, legend)
}

// candleY2 reports whether any extra series rides the secondary axis, and the axis max to pin when
// the y2 band is volume-shaped (every y2 series a bar): 4x the largest finite value, so the bars
// occupy the bottom quarter under the candles. 0 means leave the max to ECharts.
func candleY2(extras []viewspec.Series) (usesY2 bool, y2max float64) {
	allBars := true
	for _, s := range extras {
		if s.Axis != "y2" {
			continue
		}
		usesY2 = true
		if s.Mark != viewspec.ChartBar {
			allBars = false
		}
		for _, v := range s.Values {
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				y2max = math.Max(y2max, v)
			}
		}
	}
	if !usesY2 || !allBars {
		return usesY2, 0
	}
	return true, 4 * y2max
}

// candleExtraData emits an extra series' data, coloring each bar datum by its rise hint (green
// rising, red falling — the same colors as the candles) and leaving unknown datums to the series
// color. Preserve the same record's evidence when adding the color.
func candleExtraData(s viewspec.Series) []any {
	vals := seriesData(s)
	if len(s.Rise) == 0 {
		return vals
	}
	for i, v := range vals {
		if i >= len(s.Rise) || s.Rise[i] == 0 {
			continue
		}
		c := candleUp
		if s.Rise[i] < 0 {
			c = candleDown
		}
		item, ok := v.(map[string]any)
		if !ok {
			item = map[string]any{"value": v}
		}
		item["itemStyle"] = map[string]any{"color": c}
		vals[i] = item
	}
	return vals
}

// buildTimeline plots one dot per grid cell over a category x (time) and category y (lane) axis, the
// swimlane view. Dot sizes scale with the cell value across the same 3–10px radius ramp as the SVG
// renderer; a cell without a value gets the fixed default.
func buildTimeline(opt map[string]any, res viewspec.Resolved) {
	grid := res.Grid
	if grid == nil {
		grid = &viewspec.Grid{}
	}
	opt["xAxis"] = map[string]any{"type": "category", "data": grid.Cols}
	opt["yAxis"] = map[string]any{"type": "category", "data": grid.Rows, "inverse": true}
	lo, hi := gridValueRange(grid.Cells)
	palette := gridColorPalette(res)
	var data []any
	for _, c := range grid.Cells {
		if c.Col >= len(grid.Cols) || c.Row >= len(grid.Rows) {
			continue
		}
		r := 4.0
		item := map[string]any{"value": []any{grid.Cols[c.Col], grid.Rows[c.Row]}}
		addPointExtra(item, c.Extra)
		if !math.IsNaN(c.Value) {
			r = 3 + 7*(c.Value-lo)/(hi-lo)
			item["value"] = []any{grid.Cols[c.Col], grid.Rows[c.Row], c.Value}
		}
		item["symbolSize"] = 2 * r
		if color, ok := palette[c.Color]; ok {
			// Per-point category color: the spec's explicit map or the shared palette in first-seen
			// order, so buy/sell-style categories stay distinguishable without lane splitting.
			style := map[string]any{"color": color}
			if op := res.Spec.Encoding.Color.Opacity; op != nil {
				style["opacity"] = *op
			}
			item["itemStyle"] = style
		}
		data = append(data, item)
	}
	opt["series"] = []any{map[string]any{"type": "scatter", "data": data}}
}

// buildHeatmap fills the grid cells colored by value through a visualMap using the same light→dark
// blue ramp as the SVG renderer. A cell without a value is simply absent (the background shows).
func buildHeatmap(opt map[string]any, res viewspec.Resolved) {
	grid := res.Grid
	if grid == nil {
		grid = &viewspec.Grid{}
	}
	opt["xAxis"] = map[string]any{"type": "category", "data": grid.Cols}
	opt["yAxis"] = map[string]any{"type": "category", "data": grid.Rows, "inverse": true}
	lo, hi := gridValueRange(grid.Cells)
	var data []any
	for _, c := range grid.Cells {
		if c.Col >= len(grid.Cols) || c.Row >= len(grid.Rows) || math.IsNaN(c.Value) {
			continue
		}
		data = append(data, evidenceValue([]any{grid.Cols[c.Col], grid.Rows[c.Row], c.Value}, c.Extra))
	}
	opt["visualMap"] = valueVisualMap(res, 0, lo, hi)
	opt["series"] = []any{map[string]any{
		"type":  "heatmap",
		"data":  data,
		"label": map[string]any{"show": false},
	}}
}

// valueVisualMap builds the continuous color legend for a quantitative cell value (heatmap and
// treemap): the sequential light→dark ramp by default, or — with the color channel's scale
// "diverging" — a domain symmetric around zero running the shared market red→neutral→green
// (negative→positive), so treemaps and candlesticks agree on what red and green mean. dimension > 0
// points the map at that index of an array-valued datum (the treemap's [size, value] items).
func valueVisualMap(res viewspec.Resolved, dimension int, lo, hi float64) map[string]any {
	vm := map[string]any{
		"type": "continuous",
		"min":  lo, "max": hi,
		"calculable": true,
		"orient":     "vertical",
		"right":      0,
		"top":        "center",
		"inRange":    map[string]any{"color": []string{heatColor(0), heatColor(1)}},
	}
	if dimension > 0 {
		vm["dimension"] = dimension
	}
	if res.DivergingColor() {
		m := math.Max(math.Abs(lo), math.Abs(hi))
		if m == 0 { // all-zero values: keep a non-degenerate domain
			m = 1
		}
		vm["min"], vm["max"] = -m, m
		vm["inRange"] = map[string]any{"color": []string{candleDown, divergeNeutral, candleUp}}
	}
	return vm
}

// buildTreemap draws area-proportional rectangles (the finviz-style industry map): leaves sized by
// the size channel and colored by the color channel through a dimension-1 visualMap over the items'
// [size, value] pairs. A node with a group (the optional nominal y[0]) nests under a group item —
// groups accumulate in first-seen order, like the grid forms — and grouped maps label the group band
// via upperLabel. A node without a positive size or a finite value is skipped (no area cannot be
// drawn; no value has no color). Breadcrumb and click-zoom are off: the map is a static overview,
// not a drill-down.
func buildTreemap(opt map[string]any, res viewspec.Resolved) {
	tree := res.Tree
	if tree == nil {
		tree = &viewspec.Tree{}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	var data []any
	groupIdx := map[string]int{}
	grouped := false
	for _, n := range tree.Nodes {
		if math.IsNaN(n.Size) || n.Size <= 0 || math.IsNaN(n.Value) {
			continue
		}
		lo, hi = math.Min(lo, n.Value), math.Max(hi, n.Value)
		item := map[string]any{"name": n.Label, "value": []any{n.Size, n.Value}}
		addPointExtra(item, n.Extra)
		if n.Group == "" {
			data = append(data, item)
			continue
		}
		grouped = true
		gi, ok := groupIdx[n.Group]
		if !ok {
			gi = len(data)
			groupIdx[n.Group] = gi
			data = append(data, map[string]any{"name": n.Group, "children": []any{}})
		}
		g := data[gi].(map[string]any)
		g["children"] = append(g["children"].([]any), item)
	}
	if math.IsInf(lo, 1) { // no drawable node at all
		lo, hi = 0, 1
	}
	if lo == hi {
		lo, hi = lo-1, hi+1
	}
	opt["visualMap"] = valueVisualMap(res, 1, lo, hi)
	top := 10
	if res.Spec.Title != "" && res.Spec.Figure == nil {
		top = 44 // clear the title row, like the cartesian forms' grid top
	}
	series := map[string]any{
		"type": "treemap",
		"data": data,
		// The series places itself (no cartesian grid); the right inset leaves room for the visualMap.
		"left": echartsInset, "right": 90, "top": top, "bottom": 16,
		"breadcrumb": map[string]any{"show": false},
		"nodeClick":  false,
		// Drag-pan / wheel-zoom stays on: a dense map needs zooming to read the small tiles. ECharts
		// never clips a roamed treemap, so panned tiles slide into the title/visualMap area; the web
		// theme layer backs both with an opaque chip (they already draw above the series) so they
		// stay legible.
		"roam":  true,
		"label": map[string]any{"show": true},
		// {c} prints the [size, value] pair, so the tooltip reads "label: size,value".
		"tooltip": map[string]any{"formatter": "{b}: {c}"},
		"levels": []any{
			map[string]any{"itemStyle": map[string]any{"gapWidth": 2, "borderWidth": 2, "borderColor": "#ffffff"}},
			map[string]any{"itemStyle": map[string]any{"gapWidth": 1}},
		},
	}
	if grouped {
		series["upperLabel"] = map[string]any{"show": true, "height": 20}
	}
	opt["series"] = []any{series}
}

// boxDate resolves an annotation box's date line from the marker's x value: an RFC3339 timestamp is
// trimmed to its day, anything else is shown as written. The engine decides the text once so every
// surface renders the same content (no per-consumer date heuristics).
func boxDate(at string) string {
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		return t.Format("2006-01-02")
	}
	return at
}

// boxSource scrubs an annotation box's source link: only http(s) URLs survive, and the display host
// (without a www. prefix) is extracted here so no renderer ever parses a URL — closing the scheme
// hole (javascript: etc.) before any surface sees the link.
func boxSource(href string) (link, host string) {
	if href == "" {
		return "", ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if strings.TrimSpace(u.Host) == "" {
			return "", ""
		}
		return href, strings.TrimPrefix(u.Host, "www.")
	}
	return "", ""
}

// applyOverlays attaches the resolved overlay geometry to ECharts series: vertical marker lines and
// horizontal reference lines as markLine data, bands as markArea ranges, callouts as markPoint
// bubbles. ECharts scopes mark geometry to a series, so axis-bound geometry rides a series on the
// matching axis (any one works; the geometry itself is chart-global). Colors match the other
// renderers' overlay red and band gray.
func applyOverlays(opt map[string]any, res viewspec.Resolved) {
	if len(res.Markers)+len(res.Lines)+len(res.Bands)+len(res.VBands)+len(res.Callouts) == 0 {
		return
	}
	series, ok := opt["series"].([]any)
	if !ok || len(series) == 0 {
		return
	}

	// A label along a marker line crosses the series, so it gets a translucent box to stay legible
	// over the data (plain ECharts label options; no free-form drawing needed).
	boxedLabel := func(text string) map[string]any {
		return map[string]any{
			"formatter":       text,
			"position":        "insideEndTop",
			"backgroundColor": "rgba(255,255,255,0.8)",
			"padding":         []any{2, 4},
			"borderRadius":    2,
		}
	}
	var primary []any // markLine items for markers on the primary axis
	linked := false   // any marker carrying provenance makes its markLine clickable
	markerItem := func(m viewspec.Marker) map[string]any {
		item := map[string]any{"xAxis": m.At}
		if m.Label != "" {
			item["label"] = boxedLabel(m.Label)
		}
		if href, _ := boxSource(m.Href); href != "" {
			item["href"] = href
			linked = true
		}
		if m.Note != "" {
			item["note"] = m.Note
			linked = true
		}
		return item
	}
	var boxed []viewspec.Marker
	for _, m := range res.Markers {
		if m.Box {
			boxed = append(boxed, m)
			continue
		}
		primary = append(primary, markerItem(m))
	}
	// Box-mode markers (display: "box", ADR 0028): the item additionally carries an engine-resolved
	// "box" payload — the date line and the source host — and non-http(s) hrefs are scrubbed so no
	// consumer ever parses a URL. Items are emitted sorted by category index (record order breaks
	// ties) so same-day stacks lane deterministically on every surface; a marker whose At matches no
	// label gets no payload (the line is equally unplaceable — skip, never fail). The classic label
	// stays on the item: a bare setOption consumer keeps today's marker look, and the rail-drawing
	// frontend suppresses it on its own clone.
	if len(boxed) > 0 {
		index := make(map[string]int, len(res.Labels))
		for i, l := range res.Labels {
			if _, ok := index[l]; !ok {
				index[l] = i
			}
		}
		at := func(m viewspec.Marker) int {
			if i, ok := index[m.At]; ok {
				return i
			}
			return len(res.Labels) // unmatched markers sort after every placeable one
		}
		sort.SliceStable(boxed, func(a, b int) bool { return at(boxed[a]) < at(boxed[b]) })
		for _, m := range boxed {
			var host string
			m.Href, host = boxSource(m.Href)
			item := markerItem(m)
			if _, ok := index[m.At]; ok {
				box := map[string]any{"date": boxDate(m.At)}
				if host != "" {
					box["host"] = host
				}
				item["box"] = box
			}
			primary = append(primary, item)
		}
	}
	lineItems := [3][]any{} // markLine items grouped by target axis (y, y2, y3)
	lineItems[0] = primary  // markers always anchor on the primary axis
	for _, l := range res.Lines {
		item := map[string]any{
			"yAxis":     l.Y,
			"lineStyle": map[string]any{"type": "dashed"},
		}
		if l.Label != "" {
			item["label"] = boxedLabel(l.Label)
		}
		lineItems[axisIndex(l.Axis)] = append(lineItems[axisIndex(l.Axis)], item)
	}

	markLine := func(items []any) map[string]any {
		return map[string]any{
			"symbol": "none",
			// Silent lines ignore the mouse; provenance-linked markers must stay clickable, so the
			// group wakes up as soon as one marker carries a link.
			"silent":    !linked,
			"data":      items,
			"lineStyle": map[string]any{"color": "rgba(220,53,69,0.7)"},
			"label":     map[string]any{"color": "rgba(220,53,69,0.9)"},
		}
	}
	first, _ := series[0].(map[string]any)
	for axis := 0; axis < len(lineItems); axis++ {
		items := lineItems[axis]
		if len(items) == 0 {
			continue
		}
		target := seriesOnAxis(series, axis)
		if target == nil && axis == 0 {
			// An x marker is independent of the value scale. If a valid chart has only y2/y3
			// series, let the first series carry it instead of dropping the marker entirely.
			target = first
		}
		if target != nil {
			target["markLine"] = markLine(items)
		}
	}

	if len(res.Bands) > 0 && first != nil {
		var ranges []any
		for _, bd := range res.Bands {
			from := map[string]any{"xAxis": bd.From}
			if bd.Label != "" {
				from["name"] = bd.Label
			}
			ranges = append(ranges, []any{from, map[string]any{"xAxis": bd.To}})
		}
		setMarkArea(first, ranges)
	}

	// Y-range bands (vband) shade a value span on a value axis — e.g. target ranges — as a second
	// markArea. Attach each range to a series using its axis so ECharts interprets yAxis values against
	// the intended scale. The x bands above and these can coexist on one series.
	if len(res.VBands) > 0 && res.Chart != viewspec.ChartGauge {
		byAxis := [3][]any{}
		for _, vb := range res.VBands {
			from := map[string]any{"yAxis": vb.From}
			if vb.Label != "" {
				from["name"] = vb.Label
			}
			axis := axisIndex(vb.Axis)
			byAxis[axis] = append(byAxis[axis], []any{from, map[string]any{"yAxis": vb.To}})
		}
		for axis, ranges := range byAxis {
			if target := seriesOnAxis(series, axis); target != nil {
				setMarkArea(target, ranges)
			}
		}
	}

	// Callouts: a small dot on the point plus its text in a bordered bubble above — markPoint with a
	// boxed label reads as a speech bubble without needing free-form drawing primitives.
	if len(res.Callouts) > 0 && first != nil {
		var points []any
		for _, c := range res.Callouts {
			points = append(points, map[string]any{
				"coord": []any{c.X, c.Y},
				"label": map[string]any{"formatter": c.Label},
			})
		}
		first["markPoint"] = map[string]any{
			"silent":     true,
			"symbol":     "circle",
			"symbolSize": 7,
			"itemStyle":  map[string]any{"color": "rgba(220,53,69,0.9)"},
			"data":       points,
			"label": map[string]any{
				"position":        "top",
				"distance":        10,
				"color":           "#333333",
				"backgroundColor": "#ffffff",
				"borderColor":     "rgba(220,53,69,0.9)",
				"borderWidth":     1,
				"borderRadius":    3,
				"padding":         []int{4, 6},
			},
		}
	}
}

// seriesOnAxis finds a series bound to the given axis (0 = y, 1 = y2, 2 = y3) to carry that axis'
// mark geometry; an axis-bound reference line without any series on it has no scale to sit on and is
// dropped, like the SVG renderer.
func seriesOnAxis(series []any, axis int) map[string]any {
	for _, s := range series {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		index := 0
		if value, ok := m["yAxisIndex"].(int); ok {
			index = value
		}
		if index == axis {
			return m
		}
	}
	return nil
}

func setMarkArea(series map[string]any, ranges []any) {
	if series == nil || len(ranges) == 0 {
		return
	}
	area := map[string]any{
		"silent":    true,
		"data":      ranges,
		"itemStyle": map[string]any{"color": "rgba(108,117,125,0.15)"},
		"label":     map[string]any{"color": "#6c757d"},
	}
	if existing, ok := series["markArea"].(map[string]any); ok {
		if data, ok := existing["data"].([]any); ok {
			area["data"] = append(data, ranges...)
		}
	}
	series["markArea"] = area
}

// applyBoxMargins reserves enough room for standalone annotation cards above and below the plot.
// The web reader has its own rail layout, but the same option can be consumed by the standalone
// page, where cards otherwise overlap the title/x labels or extend outside the chart element.
func applyBoxMargins(opt map[string]any, res viewspec.Resolved) {
	for _, marker := range res.Markers {
		if !marker.Box {
			continue
		}
		grid := gridOf(opt)
		if top, ok := grid["top"].(int); !ok || top < 140 {
			grid["top"] = 140
		}
		if bottom, ok := grid["bottom"].(int); !ok || bottom < 160 {
			grid["bottom"] = 160
		}
		return
	}
}

// seriesFillColor is the series color at the same 30% opacity the SVG renderer fills areas with, so
// an area chart reads identically in HTML and SVG output, including explicit category colors.
func seriesFillColor(res viewspec.Resolved, seriesIndex, paletteIndex int) string {
	hex := seriesBaseColor(res, seriesIndex, paletteIndex)
	value := strings.TrimPrefix(hex, "#")
	if len(value) == 3 {
		value = string([]byte{value[0], value[0], value[1], value[1], value[2], value[2]})
	} else if len(value) != 6 {
		return hex
	}
	v, err := strconv.ParseUint(value, 16, 32)
	if err != nil {
		return hex
	}
	return fmt.Sprintf("rgba(%d,%d,%d,0.3)", (v>>16)&0xff, (v>>8)&0xff, v&0xff)
}

// floatsToJSON converts series values to a JSON-marshalable slice, mapping NaN (a missing value) to
// null so ECharts renders a gap instead of a false zero. JSON has no NaN, so this also avoids a
// marshal error.
func floatsToJSON(vs []float64) []any {
	out := make([]any, len(vs))
	for i, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			out[i] = nil
			continue
		}
		out[i] = v
	}
	return out
}

// echartsPage wraps a marshaled ECharts option in a minimal, self-contained HTML document.
// escapedTitle must already be HTML-escaped; optionJSON must be valid JSON safe to inline in a
// <script>. The chart fills the viewport and follows window resizes.
func echartsPage(escapedTitle, optionJSON string, spec viewspec.Spec) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n")
	b.WriteString(`<html lang="en">` + "\n")
	b.WriteString("<head>\n")
	b.WriteString(`<meta charset="utf-8">` + "\n")
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">` + "\n")
	b.WriteString("<title>" + escapedTitle + "</title>\n")
	if spec.Figure != nil {
		b.WriteString(figureCSS)
	}
	b.WriteString(`<script src="` + echartsCDN + `"></script>` + "\n")
	// The chart fills the page; the padding lives on body so convertToPixel coordinates (relative
	// to the chart element) match the absolutely positioned annotation cards below.
	b.WriteString("<style>html,body{margin:0;height:100%}body{box-sizing:border-box;padding:16px}#chart{width:100%;height:100%}</style>\n")
	b.WriteString("</head>\n")
	b.WriteString("<body>\n")
	if spec.Figure == nil {
		b.WriteString(`<div id="chart"></div>` + "\n")
	} else {
		writeFigure(&b, "chart", spec)
	}
	b.WriteString("<script>\n")
	b.WriteString("const option = " + optionJSON + ";\n")
	b.WriteString(`const chart = echarts.init(document.getElementById("chart"));` + "\n")
	b.WriteString("chart.setOption(option);\n")
	b.WriteString("</script>\n")
	b.WriteString(`<script>
// Box-mode markers (markLine items carrying a "box" payload, ADR 0028) draw as always-visible
// annotation cards hugging the plot: date line, wrapped label, and source host, alternating above
// and below the plot with a leader to the marker. The full rail (lane packing, collision
// resolution) lives in the web reader; this standalone page keeps the simple alternating layout.
function boxedAnnotations(chart, option) {
  const items = [];
  for (const s of option.series || []) {
    for (const it of (s.markLine && s.markLine.data) || []) {
      if (it.box) items.push(it);
    }
  }
  if (!items.length) return;
  let host = document.getElementById("annotation-host");
  if (!host) {
    host = document.createElement("div");
    host.id = "annotation-host";
    host.style.position = "absolute";
    host.style.left = "0";
    host.style.top = "0";
    host.style.pointerEvents = "none";
    document.getElementById("chart").appendChild(host);
  }
  host.innerHTML = "";
  const grid = chart.getModel().getComponent("grid");
  if (!grid || !grid[0]) return;
  const rect = grid[0].getRect();
  const W = 180, gap = 8, lineH = 15;
  let i = 0;
  for (const it of items) {
    const px = chart.convertToPixel({ xAxisIndex: 0 }, it.xAxis);
    if (px == null || isNaN(px.x)) continue;
    const above = i++ % 2 === 0;
    const x = Math.max(rect.x + 4, Math.min(px.x - W / 2, rect.x + rect.width - W - 4));
    const box = document.createElement("div");
    box.style.position = "absolute";
    box.style.width = W + "px";
    box.style.left = x + "px";
    box.style.border = "1px solid #b9893a";
    box.style.background = "#fdfcfb";
    box.style.font = "11px/1.35 sans-serif";
    box.style.color = "#1a1612";
    box.style.padding = "6px 8px";
    box.style.pointerEvents = "auto";
    const date = document.createElement("div");
    date.textContent = it.box.date || "";
    date.style.fontWeight = "600";
    date.style.color = "#a32820";
    const label = document.createElement("div");
    label.textContent = (it.label && it.label.formatter) || "";
    const src = document.createElement("div");
    src.textContent = it.box.host || "";
    src.style.color = "#948872";
    src.style.fontSize = "9px";
    box.append(date, label, src);
    if (it.href) {
      box.style.cursor = "pointer";
      box.addEventListener("click", () => window.open(it.href, "_blank"));
    }
    host.appendChild(box);
    const boxH = box.offsetHeight;
    const yEdge = above ? rect.y : rect.y + rect.height;
    const boxY = above ? rect.y - gap - boxH : rect.y + rect.height + gap;
    box.style.top = boxY + "px";
    const lead = document.createElement("div");
    lead.style.position = "absolute";
    lead.style.width = "1px";
    lead.style.background = "#b9893a";
    lead.style.left = px.x + "px";
    lead.style.top = (above ? boxY + boxH : yEdge) + "px";
    lead.style.height = Math.max((above ? yEdge - gap - boxY - boxH : boxY - yEdge - gap), 2) + "px";
    host.appendChild(lead);
    const dot = document.createElement("div");
    dot.style.position = "absolute";
    dot.style.width = dot.style.height = "6px";
    dot.style.borderRadius = "50%";
    dot.style.background = "#b9893a";
    dot.style.left = (px.x - 3) + "px";
    dot.style.top = (yEdge - 3) + "px";
    host.appendChild(dot);
  }
}
</script>` + "\n")
	b.WriteString(`<script>
boxedAnnotations(chart, option);
addEventListener("resize", () => { chart.resize(); boxedAnnotations(chart, option); });
</script>` + "\n")
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// gridColorPalette maps a grid's color categories to colors: explicit encoding.color.colors entries
// win, everything else takes the shared palette in first-seen cell order (an explicit entry never
// shifts the other categories' palette slots, matching the series split). It returns nil when the
// spec carries no color channel.
func gridColorPalette(res viewspec.Resolved) map[string]string {
	c := res.Spec.Encoding.Color
	if c == nil || res.Grid == nil {
		return nil
	}
	out := map[string]string{}
	slot := 0
	for _, cell := range res.Grid.Cells {
		if cell.Color == "" {
			continue
		}
		if _, ok := out[cell.Color]; ok {
			continue
		}
		if v, ok := c.Colors[cell.Color]; ok {
			out[cell.Color] = v
			continue
		}
		out[cell.Color] = seriesColor(slot)
		slot++
	}
	return out
}

// gaugeZoneColors paint a gauge's dial zones bottom-up (green → yellow → orange → red, the market
// convention for "comfortable → pressured"). They cycle when a spec declares more than four zones;
// the spans between declared zones stay neutral.
var gaugeZoneColors = []string{"#3fae7a", "#e3b53a", "#df8a3a", "#cf4436"}

// buildGauge draws the gauge form: an ECharts gauge series whose axis line is segmented by the
// spec's vband overlays (each zone's value span mapped onto the dial range), with a pointer and the
// value shown under the dial. Everything stays pure JSON — the detail formatter is the string
// template "{value}", never a function.
func buildGauge(opt map[string]any, res viewspec.Resolved) {
	g := res.Gauge
	if g == nil {
		g = &viewspec.Gauge{Value: math.NaN(), Min: 0, Max: 100}
	}
	var value any = g.Value
	if math.IsNaN(g.Value) || math.IsInf(g.Value, 0) {
		value = nil
	}
	span := g.Max - g.Min
	frac := func(v float64) float64 {
		if span == 0 {
			return 0
		}
		return (v - g.Min) / span
	}
	// Dial zones: vbands clamped to the range and sorted by their lower bound; the gaps between
	// them (and outside them) draw neutral so the colored segments always tile 0..1.
	zones := append([]viewspec.VBand(nil), res.VBands...)
	slices.SortFunc(zones, func(a, b viewspec.VBand) int {
		switch {
		case a.From < b.From:
			return -1
		case a.From > b.From:
			return 1
		}
		return 0
	})
	var segments []any
	cursor := 0.0
	for i, z := range zones {
		from, to := math.Max(z.From, g.Min), math.Min(z.To, g.Max)
		if to <= from {
			continue
		}
		start, end := frac(from), frac(to)
		if start > cursor {
			segments = append(segments, []any{cursor, "#e0e0e0"})
		}
		segments = append(segments, []any{end, gaugeZoneColors[i%len(gaugeZoneColors)]})
		cursor = end
	}
	if cursor < 1 {
		segments = append(segments, []any{1, "#e0e0e0"})
	}
	if len(segments) == 0 {
		segments = append(segments, []any{1, "#e0e0e0"})
	}
	reading := map[string]any{"value": value}
	if value != nil && g.Extra != nil {
		addPointExtra(reading, g.Extra)
		// ECharts reserves gauge item.detail for the dial's numeric label.
		if rows, ok := reading["detail"]; ok {
			reading["_trackDetail"] = rows
			delete(reading, "detail")
		}
		opt["tooltip"] = map[string]any{"trigger": "item"}
	}
	series := map[string]any{
		"type": "gauge",
		"min":  g.Min,
		"max":  g.Max,
		"axisLine": map[string]any{
			"lineStyle": map[string]any{"width": 15, "color": segments},
		},
		"axisTick":  map[string]any{"show": false},
		"splitLine": map[string]any{"show": false},
		"axisLabel": map[string]any{"show": false},
		// ECharts puts a null datum's pointer at the minimum and prints NaN by default. Hide
		// both explicitly for a missing reading, and restore them when a finite value returns.
		"pointer": map[string]any{"show": value != nil, "width": 4, "length": "46%"},
		"anchor":  map[string]any{"show": true, "size": 8},
		"detail": map[string]any{
			"show":         value != nil,
			"formatter":    "{value}",
			"fontSize":     36,
			"offsetCenter": []any{0, "38%"},
		},
		"title": map[string]any{"show": false},
		"data":  []any{reading},
	}
	opt["series"] = []any{series}
}

// boxHost extracts a marker URL's display host ("" for empty or non-http(s) URLs), shared by the
// ECharts box payload and the SVG box cards.
func boxHost(href string) string {
	_, host := boxSource(href)
	return host
}
