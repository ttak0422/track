package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// A figure can allow readers to inspect a fixed view, or freeze the plot. Its
// source list remains accessible in every mode, including a static export.
func applyInteraction(opt map[string]any, f *viewspec.Figure) {
	if f == nil || (f.Interaction != "inspect" && f.Interaction != "static") {
		return
	}
	if legend, ok := opt["legend"].(map[string]any); ok {
		legend["selectedMode"] = false
	}
	if vm, ok := opt["visualMap"].(map[string]any); ok {
		vm["calculable"] = false
	}
	if f.Interaction == "static" {
		opt["tooltip"] = map[string]any{"show": false}
		opt["animation"] = false
	}
	series, _ := opt["series"].([]any)
	for _, entry := range series {
		s, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if s["type"] == "treemap" {
			s["roam"] = false
		}
		if f.Interaction == "static" {
			s["silent"] = true
		}
	}
}

const figureCSS = `<style>
.track-figure{font:1rem/1.5 system-ui,sans-serif;margin:1.5rem auto;overflow-wrap:anywhere}
.track-figure header strong{font-size:1.25em}
.track-figure header,.track-figure figcaption{display:grid;gap:.25rem}
.track-figure figcaption{font-size:.9em}
.track-figure .chart-wrap{position:relative;margin:1rem 0}
.track-figure .chart-filter{margin-top:.75rem;display:flex;align-items:center;gap:.5rem;flex-wrap:wrap}
.track-figure .chart-filter label{min-width:0}
.track-figure .chart-filter select,.track-figure .chart-filter button{max-width:100%;font:inherit;padding:.15em .4em}
.track-figure[data-interaction="static"] .chart-wrap{pointer-events:none}
</style>
`

func htmlFigureHeight(f *viewspec.Figure) int {
	if f.Height != 0 {
		return f.Height
	}
	return 360
}

// writeFigure is shared by single-chart pages and composed articles. The
// option has already validated the source URLs. All other fields are text.
func writeFigure(b *strings.Builder, id string, res viewspec.Resolved) {
	spec := res.Spec
	f := spec.Figure
	fmt.Fprintf(b, `<figure class="track-figure" data-interaction="%s"`, html.EscapeString(f.Interaction))
	if f.Width > 0 {
		fmt.Fprintf(b, ` style="max-width:%dpx"`, f.Width)
	}
	title := html.EscapeString(spec.Title)
	b.WriteString("><header><strong>" + title + "</strong>")
	line := func(s string) {
		if s != "" {
			b.WriteString("<div>" + html.EscapeString(s) + "</div>")
		}
	}
	line(f.Subtitle)
	line(f.Guide)
	b.WriteString("</header>\n")
	height := htmlFigureHeight(f)
	fmt.Fprintf(b, `<div class="chart-wrap" id="%s" role="img" aria-label="%s" style="height:%dpx"></div>`+"\n",
		id, title, height)
	writeCalloutIndex(b, res.Callouts)
	if f.Caption != "" || f.Author != "" || len(f.Sources) > 0 || f.Hint != "" {
		b.WriteString("<figcaption>")
		line(f.Caption)
		if f.Author != "" {
			line("By " + f.Author)
		}
		for _, source := range f.Sources {
			if source.Href != "" {
				fmt.Fprintf(b, `<div>Source: <a href="%s">%s</a></div>`,
					html.EscapeString(source.Href), html.EscapeString(source.Label))
			} else {
				line("Source: " + source.Label)
			}
		}
		line(f.Hint)
		b.WriteString("</figcaption>")
	}
	b.WriteString("</figure>\n")
}
