package render

import (
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// A stacked segment's reading is its own value. Its endpoint also includes
// the preceding segments of the same sign on this axis.
func calloutLevel(res viewspec.Resolved, c viewspec.Callout) float64 {
	if c.Series == "" || !res.Stacked || res.SeriesForm(c.SeriesIndex) != viewspec.ChartBar {
		return c.Y
	}
	level := c.Y
	for i, s := range res.Series[:c.SeriesIndex] {
		if res.SeriesForm(i) != viewspec.ChartBar || s.Axis != res.Series[c.SeriesIndex].Axis ||
			c.CategoryIndex >= len(s.Values) {
			continue
		}
		v := s.Values[c.CategoryIndex]
		if !math.IsNaN(v) && !math.IsInf(v, 0) && (v < 0) == (c.Y < 0) {
			level += v
		}
	}
	return level
}

// ECharts combines the four OHLC channels into one candle series.
func calloutSeries(res viewspec.Resolved, c viewspec.Callout) int {
	if c.Series == "" {
		for i, s := range res.Series {
			if axisIndex(s.Axis) == 0 {
				return i
			}
		}
		return 0
	}
	if res.Chart == viewspec.ChartCandlestick {
		return max(0, c.SeriesIndex-len(viewspec.CandleSeries)+1)
	}
	return c.SeriesIndex
}

func applyCallouts(series []any, res viewspec.Resolved) {
	if len(res.Callouts) == 0 {
		return
	}
	// Keep a native markPoint for bare option consumers. Group exact overlaps
	// here. Readers that know the plot dimensions can also group nearby labels.
	type location struct {
		x          string
		y          float64
		axis, slot int
	}
	type group struct {
		text  string
		label map[string]any
		extra int
	}
	groups := make(map[location]*group)
	for i, c := range res.Callouts {
		si := calloutSeries(res, c)
		if si >= len(series) {
			continue
		}
		target := series[si].(map[string]any)
		mark, _ := target["markPoint"].(map[string]any)
		if mark == nil {
			mark = map[string]any{
				"silent": true, "symbol": "circle", "symbolSize": 7,
				"itemStyle": map[string]any{"color": "rgba(220,53,69,0.9)"},
				"label": map[string]any{
					"position": "top", "distance": 10, "color": "#333333",
					"backgroundColor": "#ffffff", "borderColor": "rgba(220,53,69,0.9)",
					"borderWidth": 1, "borderRadius": 3, "padding": []int{4, 6},
				},
			}
			target["markPoint"] = mark
		}
		level := calloutLevel(res, c)
		axis, _ := target["yAxisIndex"].(int)
		key := location{x: c.X, y: level, axis: axis}
		if target["type"] == "bar" && !res.Stacked {
			key.slot = si + 1
		}
		label := map[string]any{"formatter": c.Label}
		if first := groups[key]; first != nil {
			label["show"] = false
			first.extra++
			first.label["formatter"] = fmt.Sprintf("%s +%d", first.text, first.extra)
		} else {
			groups[key] = &group{text: c.Label, label: label}
		}
		points, _ := mark["data"].([]any)
		mark["data"] = append(points, map[string]any{
			"coord": []any{c.X, level},
			"label": label,
			"annotation": map[string]any{
				"order": i, "index": c.CategoryIndex, "series": c.Series, "value": c.Y, "label": c.Label, "href": c.Href,
			},
		})
	}
}

// Standalone charts keep native markPoint labels. Re-evaluate collisions in
// rendered pixels so resizing or hiding a series cannot bury another label.
const pointCalloutScript = `
function trackPointAnnotations(chart, option) {
  const points = [];
  for (const [i, s] of (option.series || []).entries()) {
    for (const p of s.markPoint?.data || []) if (p.annotation) points.push({i, p});
  }
  if (!points.length) return;
  points.sort((a, b) => a.p.annotation.order - b.p.annotation.order);
  function place() {
    const model = chart.getModel();
    const groups = [];
    for (const {i, p} of points) {
      const series = model.getSeriesByIndex(i);
      p.label.show = false;
      if (model.isSeriesFiltered(series)) continue;
      let xy = chart.convertToPixel({seriesIndex: i}, p.coord);
      if (series.subType === "bar" && p.annotation.series) {
        const data = series.getData();
        const index = data.indexOfRawIndex(p.annotation.index);
        if (index < 0) continue;
        const rect = data.getItemLayout(index);
        if (rect) {
          xy = [rect.x + rect.width / 2, rect.y + rect.height];
          // Hiding a preceding bar changes a stack's visible endpoint.
          if (option.series[i].stack) p.coord[1] = chart.convertFromPixel({seriesIndex: i}, xy)[1];
        }
      }
      if (!xy || !chart.containPixel({gridIndex: 0}, xy)) continue;
      const [x, y] = xy;
      const first = groups.find(g => Math.abs(g.x-x) < 150 && Math.abs(g.y-y) < 32);
      if (first) first.extra++;
      else groups.push({x, y, p, extra: 0});
    }
    for (const {p, x, y, extra} of groups) {
      const text = Array.from(p.annotation.label);
      p.label.show = true;
      p.label.position = y < 90 ? "bottom" : "top";
      p.label.offset = [Math.max(0, 76-x) - Math.max(0, x+76-chart.getWidth()), 0];
      p.label.formatter = (text.length > 16 ? text.slice(0, 15).join("") + "…" : text.join("")) + (extra ? " +" + extra : "");
    }
    chart.setOption({series: option.series.map(s => s.markPoint ? {markPoint: s.markPoint} : {})}, {silent: true});
  }
  place();
  chart.on("datazoom", place);
  chart.on("legendselectchanged", place);
  addEventListener("resize", () => requestAnimationFrame(place));
}
`

func annotationText(c viewspec.Callout) string {
	where := c.X
	if c.Series != "" {
		where = c.Series + " · " + where
	}
	return fmt.Sprintf("%s · %g — %s", where, c.Y, c.Label)
}

// A readable, keyboard-accessible fallback also works before the CDN loads.
func writeCalloutIndex(b *strings.Builder, calls []viewspec.Callout) {
	if len(calls) == 0 {
		return
	}
	fmt.Fprintf(b, `<details class="point-annotations" open style="font:14px/1.6 system-ui,sans-serif;overflow-wrap:anywhere"><summary>Point annotations (%d)</summary><ol>`, len(calls))
	for _, c := range calls {
		b.WriteString("<li>" + html.EscapeString(annotationText(c)))
		if c.Href != "" {
			fmt.Fprintf(b, ` <a href="%s">%s</a>`, html.EscapeString(c.Href), html.EscapeString(boxHost(c.Href)))
		}
		b.WriteString("</li>\n")
	}
	b.WriteString("</ol></details>\n")
}
