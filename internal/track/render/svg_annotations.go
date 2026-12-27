package render

import (
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// Match the bar slots used by writeBars. Other marks and stacks sit at
// the category centre. A literal coordinate isn't tied to a particular bar.
func svgCalloutX(res viewspec.Resolved, c viewspec.Callout, band, center float64) float64 {
	if c.Series == "" || res.Stacked || res.SeriesForm(c.SeriesIndex) != viewspec.ChartBar {
		return center
	}
	count, slot := 0, 0
	for i := range res.Series {
		if res.SeriesForm(i) == viewspec.ChartBar {
			if i == c.SeriesIndex {
				slot = count
			}
			count++
		}
	}
	return center - band*0.4 + band*0.8*(float64(slot)+0.5)/float64(count)
}

// Keep every dot. Colliding labels share one bubble and a count. The complete
// text and source links follow the plot, outside the original plot geometry.
func writeCallouts(b *strings.Builder, g svgGeom, res viewspec.Resolved, lo, hi float64) float64 {
	if len(res.Callouts) == 0 || len(res.Labels) == 0 || res.Chart == viewspec.ChartHBar {
		return 0
	}
	type bubble struct {
		x, y, center, top float64
		label             string
		extra             int
	}
	var boxes []bubble
	var calls []viewspec.Callout
	idx := make(map[string]int, len(res.Labels))
	for i, l := range res.Labels {
		idx[l] = i
	}
	centers := bandCenters(g, len(res.Labels))
	for _, c := range res.Callouts {
		i, ok := idx[c.X]
		level := calloutLevel(res, c)
		if !ok || level < lo || level > hi || (c.Series != "" && candleSkipsSeries(res, c.SeriesIndex)) {
			if c.Series != "" {
				// SVG omits secondary candle axes. Keep their evidence without
				// drawing a spurious mark on the price scale.
				calls = append(calls, c)
			}
			continue
		}
		calls = append(calls, c)
		x := svgCalloutX(res, c, g.plotW()/float64(len(centers)), centers[i])
		y := yPixel(g, lo, hi, level)
		fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="3.5" fill="rgba(220,53,69,0.9)"/>`+"\n", num(x), num(y))
		center := min(max(x, g.left+72), g.left+g.plotW()-72)
		top := y - 32
		if top < g.top {
			top = y + 10
		}
		overlap := false
		for j := range boxes {
			if math.Abs(boxes[j].center-center) < 148 && math.Abs(boxes[j].top-top) < 24 {
				boxes[j].extra++
				overlap = true
				break
			}
		}
		if !overlap {
			boxes = append(boxes, bubble{x: x, y: y, center: center, top: top, label: c.Label})
		}
	}
	for _, box := range boxes {
		text, suffix := box.label, ""
		if box.extra > 0 {
			suffix = fmt.Sprintf(" +%d", box.extra)
		}
		if calloutTextWidth(text+suffix) > 132 {
			for i := range text {
				if calloutTextWidth(text[:i]+"…"+suffix) > 124 {
					text = text[:i] + "…"
					break
				}
			}
		}
		text += suffix
		width := calloutTextWidth(text) + 12
		end := box.top
		if end < box.y {
			end += 18
		}
		fmt.Fprintf(b, `<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="rgba(220,53,69,0.9)"/>`+"\n",
			num(box.x), num(box.y), num(box.center), num(end))
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="18" rx="3" fill="#ffffff" stroke="rgba(220,53,69,0.9)"/>`+"\n",
			num(box.center-width/2), num(box.top), num(width))
		fmt.Fprintf(b, `<text x="%s" y="%s" font-size="11" text-anchor="middle" fill="#333333">%s</text>`+"\n",
			num(box.center), num(box.top+13), html.EscapeString(text))
	}
	y := g.h
	for _, c := range calls {
		if c.Href != "" {
			fmt.Fprintf(b, `<a href="%s" fill="#184e87" text-decoration="underline">`, html.EscapeString(c.Href))
		}
		text := annotationText(c)
		if c.Href != "" {
			text += " (" + boxHost(c.Href) + ")"
		}
		lines := []string{text}
		if calloutTextWidth(text)*13/11 > g.w-32 {
			lines = wrapLabel(text, int((g.w-32)/14))
		}
		for _, line := range lines {
			y += 19
			fmt.Fprintf(b, `<text x="16" y="%g" font-size="13">%s</text>`+"\n", y, html.EscapeString(line))
		}
		if c.Href != "" {
			b.WriteString("</a>\n")
		}
		y += 6
	}
	return y - g.h
}
