package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// Add point styling to the already encoded item, retaining all data and
// provenance. Never add a synthetic series or change category positions.
func applyEmphasis(option map[string]any, r viewspec.Resolved) {
	if len(r.Spec.Emphasis) == 0 {
		return
	}
	series := option["series"].([]any)
	for i, s := range r.Series {
		focus := s.Focus
		entry := series[i].(map[string]any)
		if fill, ok := entry["areaStyle"].(map[string]any); ok && !focus.Whole {
			fill["opacity"] = contextFill
		}
		if focus.Whole {
			entry["z"] = 4
			if entry["type"] == "scatter" {
				entry["symbolSize"] = 10
			}
			if entry["type"] == "bar" {
				entry["itemStyle"] = map[string]any{"borderWidth": 2, "borderColor": entry["color"]}
			}
		}
		if len(focus.Points) == 0 {
			continue
		}
		if entry["type"] == "line" {
			// Dense charts normally elide vertices. Always show the selected
			// diamond, including between gaps or at a genuine zero.
			entry["showSymbol"] = true
			entry["showAllSymbol"] = true
			entry["symbolSize"] = 4
		}
		data := entry["data"].([]any)
		for index := range focus.Points {
			item, ok := data[index].(map[string]any)
			if !ok {
				item = map[string]any{"value": data[index]}
				data[index] = item
			}
			style := map[string]any{"opacity": 1}
			if entry["type"] == "bar" {
				style["borderWidth"] = 2
				style["borderColor"] = entry["color"]
				// Show a value when there is no bar to outline or when all
				// bars in the series already have an outline.
				if s.Values[index] == 0 || focus.Whole {
					position := "top"
					if r.Chart == viewspec.ChartHBar {
						position = "right"
					}
					item["label"] = map[string]any{"show": true, "position": position, "formatter": "{c}", "fontWeight": "bold"}
				}
			} else {
				item["symbol"] = "diamond"
				item["symbolSize"] = 16
				style["borderColor"] = "#ffffff"
				style["borderWidth"] = 1.5
			}
			item["itemStyle"] = style
		}
	}
}

// Paint highlighted points last so the marker remains visible at a crossing.
func writeFocusedPoints(b *strings.Builder, g svgGeom, r viewspec.Resolved, centers []float64, lo, hi float64) {
	if len(r.Spec.Emphasis) == 0 {
		return
	}
	for si, s := range r.Series {
		if r.SeriesForm(si) == viewspec.ChartBar || len(s.Focus.Points) == 0 {
			continue
		}
		st := svgSeriesStyle(r, si)
		// Iterate in display order for deterministic SVG.
		for xi, v := range s.Values {
			if !s.Focus.Points[xi] {
				continue
			}
			fmt.Fprintf(b, `<path transform="translate(%s %s)" d="M0 -8 L8 0 L0 8 L-8 0 Z" fill="%s" stroke="#ffffff" stroke-width="1.5"><title>%s</title></path>`+"\n",
				num(centers[xi]), num(yPixel(g, lo, hi, v)), st.color, html.EscapeString(fmt.Sprintf("%s, %s: %g", s.Label, r.Labels[xi], v)))
		}
	}
}

func writeBarRect(b *strings.Builder, st seriesStyle, focus *viewspec.SeriesFocus, index int, x, y, w, h float64) {
	attrs := opacityAttr(st.opacity)
	if focus != nil && (focus.Whole || focus.Points[index]) {
		attrs = fmt.Sprintf(` stroke="%s" stroke-width="2"`, st.color)
		if focus.Points[index] && (w == 0 || h == 0) {
			fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="4" fill="%s"><title>0</title></circle>`+"\n", num(x+w/2), num(y+h/2), st.color)
		}
	}
	fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"%s/>`+"\n", num(x), num(y), num(w), num(h), st.color, attrs)
	if focus != nil && focus.Whole && focus.Points[index] && w > 0 && h > 0 {
		fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="4" fill="#ffffff" stroke="%s" stroke-width="2"/>`+"\n", num(x+w/2), num(y+h/2), st.color)
	}
}

// Keep the area below a muted outline quieter than the primary fill.
const contextFill = 0.12
