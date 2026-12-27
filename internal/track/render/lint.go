package render

import (
	"fmt"
	"math"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// ReadabilityReport describes the target used for a static check. The HTML
// renderer is responsive, so its dimensions are a reference size only.
type ReadabilityReport struct {
	Renderer   string               `json:"renderer"`
	Chart      viewspec.ChartType   `json:"chart"`
	Width      int                  `json:"width"`
	Height     int                  `json:"height"`
	Background string               `json:"background"`
	Warnings   []ReadabilityWarning `json:"warnings"`
}

// ReadabilityWarning locates an issue on the resolved chart, after filtering,
// splitting and sorting.
type ReadabilityWarning struct {
	Code       string `json:"code"`
	Location   string `json:"location"`
	Evidence   string `json:"evidence"`
	Suggestion string `json:"suggestion"`
}

func (r *ReadabilityReport) warn(code, location, evidence, suggestion string) {
	r.Warnings = append(r.Warnings, ReadabilityWarning{code, location, evidence, suggestion})
}

// Lint checks a single chart without rendering a document or changing the spec.
// Invalid domains are errors just as they are for a normal render.
func Lint(res viewspec.Resolved, renderer Renderer) (ReadabilityReport, error) {
	if err := validateAxisDomains(res); err != nil {
		return ReadabilityReport{}, err
	}
	g := chartGeometry(res)
	if f := res.Spec.Figure; f != nil && renderer.Name() == (ECharts{}).Name() {
		g.h = float64(htmlFigureHeight(f))
	}
	r := ReadabilityReport{
		Renderer: renderer.Name(), Chart: res.Chart, Width: int(g.w), Height: int(g.h),
		Background: "#ffffff", Warnings: []ReadabilityWarning{},
	}
	switch res.Chart {
	case viewspec.ChartGauge, viewspec.ChartTreemap:
		r.warn("unchecked-chart", "mark", fmt.Sprintf("The %s layout has no automatic checks.", res.Chart),
			"Inspect labels and color differences in the rendered chart.")
	case viewspec.ChartTimeline, viewspec.ChartHeatmap:
		if res.Grid != nil {
			r.columns(g, res.Grid.Cols, true)
			r.rows(g, res.Grid.Rows)
		}
	default:
		if res.Chart != viewspec.ChartCandlestick {
			r.seriesColors(res)
		}
		r.legend(g, res)
		switch res.Chart {
		case viewspec.ChartHBar:
			r.rows(g, res.Labels)
		case viewspec.ChartBubble:
			// Both axes use numeric ticks.
		default:
			gap := res.Chart == viewspec.ChartCandlestick
			for i := range res.Series {
				form := res.SeriesForm(i)
				gap = gap || form == viewspec.ChartBar || form == viewspec.ChartArea
			}
			r.columns(g, res.Labels, gap)
			r.domain(res)
		}
	}
	return r, nil
}

// Report the first collision on each axis. SVG draws every step-th label.
// HTML can skip intermediate ticks, so check demand before automatic thinning.
func (r *ReadabilityReport) columns(g svgGeom, labels []string, gap bool) {
	step := 1
	svg := r.Renderer == (SVG{}).Name()
	if svg {
		step = xLabelStep(len(labels), g.plotW())
	}
	previousRight := math.Inf(-1)
	overflow := false
	for i := 0; i < len(labels); i += step {
		w := calloutTextWidth(labels[i])
		x := g.left + (float64(i)+0.5)*g.plotW()/float64(len(labels))
		left := x - w/2
		if !svg && !gap && len(labels) > 1 {
			// ECharts aligns the end labels to the plot edges on line/scatter axes.
			left = g.left + float64(i)*g.plotW()/float64(len(labels)-1) - w/2
			if i == 0 {
				left = g.left
			} else if i == len(labels)-1 {
				left = g.left + g.plotW() - w
			}
		}
		if left < previousRight {
			extra := ""
			if !svg {
				extra = " ECharts may hide intermediate ticks."
			}
			r.warn("label-overlap", fmt.Sprintf("x.labels[%d]", i),
				fmt.Sprintf("Labels %d and %d overlap by an estimated %.1f px.%s", i-step, i, previousRight-left, extra),
				"Use a shorter category field or show fewer categories.")
			return
		}
		if !overflow && (left < 0 || left+w > g.w) {
			r.warn("label-overflow", fmt.Sprintf("x.labels[%d]", i),
				fmt.Sprintf("The estimated %.1f px label extends beyond the canvas.", w),
				"Shorten the category label or give the chart more room.")
			overflow = true
		}
		previousRight = left + w
	}
}

func (r *ReadabilityReport) rows(g svgGeom, labels []string) {
	if len(labels) > 1 && g.plotH()/float64(len(labels)) < 12 {
		r.warn("label-overlap", "y.labels",
			fmt.Sprintf("%d rows have an estimated %.1f px each for 12 px labels.", len(labels), g.plotH()/float64(len(labels))),
			"Split the rows across charts or filter to fewer categories.")
	}
	if r.Renderer == (SVG{}).Name() {
		for i, label := range labels {
			if width := calloutTextWidth(label); width > g.left-6 {
				r.warn("label-overflow", fmt.Sprintf("y.labels[%d]", i),
					fmt.Sprintf("Estimated label width %.1f px exceeds the %.0f px left margin.", width, g.left-6),
					"Choose shorter row labels for the SVG.")
				return
			}
		}
	}
}

func (r *ReadabilityReport) legend(g svgGeom, res viewspec.Resolved) {
	svg := r.Renderer == (SVG{}).Name()
	if !svg && len(res.Series) == 1 && res.Chart != viewspec.ChartBubble && res.Chart != viewspec.ChartHBar {
		return // HTML uses the single series name as an axis title.
	}
	rows, total := 0, 0.0
	for i, series := range res.Series {
		if res.Chart == viewspec.ChartCandlestick && (i < len(viewspec.CandleSeries) || (svg && candleSkipsSeries(res, i))) {
			continue
		}
		width := calloutTextWidth(series.Label)
		rows++
		if svg {
			// writeLegend places text 22 px from the plot's right edge.
			if width+22 > g.plotW() || float64(rows)*16 > g.plotH() {
				r.warn("legend-overflow", fmt.Sprintf("series[%d]", i),
					fmt.Sprintf("Legend row %d reaches an estimated %.0f px across and %d px down in a %.0f × %.0f px plot.", rows, width+22, rows*16, g.plotW(), g.plotH()),
					"Shorten series names or split the series across charts.")
				return
			}
		} else {
			total += width + 40 // icon and spacing in the horizontal scroll legend
		}
	}
	if !svg && total > g.w-2*echartsInset {
		r.warn("legend-scroll", "legend",
			fmt.Sprintf("The estimated %.0f px legend may require scrolling in %.0f px.", total, g.w-2*echartsInset),
			"Shorten series names or show fewer series together.")
	}
}

// Only warn about an explicit primary scale when there is no stack, second
// scale or reference geometry that might need the extra range.
func (r *ReadabilityReport) domain(res viewspec.Resolved) {
	lo, hi, ok := res.AxisDomain("y")
	if !ok || res.Stacked || res.Chart == viewspec.ChartCandlestick ||
		len(res.Lines)+len(res.VBands)+len(res.Callouts) != 0 {
		return
	}
	minY, maxY := math.Inf(1), math.Inf(-1)
	for i, s := range res.Series {
		if axisIndex(s.Axis) != 0 {
			return
		}
		if form := res.SeriesForm(i); form == viewspec.ChartBar || form == viewspec.ChartArea {
			minY, maxY = min(minY, 0), max(maxY, 0)
		}
		for _, v := range s.Values {
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				minY, maxY = min(minY, v), max(maxY, v)
			}
		}
	}
	if used := (maxY - minY) / (hi - lo); used > 0 && used < 0.1 {
		r.warn("narrow-data-range", "y.domain",
			fmt.Sprintf("The plotted range [%g, %g] uses %.1f%% of the explicit domain [%g, %g].", minY, maxY, used*100, lo, hi),
			"Use automatic scaling unless the shared range is needed for comparison.")
	}
}
