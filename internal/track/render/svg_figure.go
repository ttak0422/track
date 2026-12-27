package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

func (g svgGeom) sized(f *viewspec.Figure) svgGeom {
	if f != nil {
		if f.Width != 0 {
			g.w = float64(f.Width)
		}
		if f.Height != 0 {
			g.h = float64(f.Height)
		}
	}
	return g
}

// Extend the viewBox above and below the plot. Its coordinates stay unchanged
// even when the title or the source labels wrap onto several lines.
func writeSVGFigure(b *strings.Builder, g svgGeom, spec viewspec.Spec) {
	f := spec.Figure
	var header, footer strings.Builder
	write := func(out *strings.Builder, y float64, text string, size int, href string) float64 {
		if href != "" {
			fmt.Fprintf(out, `<a href="%s" fill="#184e87" text-decoration="underline">`, html.EscapeString(href))
		}
		for _, line := range wrapLabel(text, int((g.w-32)/(float64(size)*1.08))) {
			y += float64(size + 6)
			fmt.Fprintf(out, `<text x="16" y="%g" font-size="%d">%s</text>`+"\n", y, size, html.EscapeString(line))
		}
		if href != "" {
			out.WriteString("</a>\n")
		}
		return y
	}
	top := write(&header, 0, spec.Title, 20, "")
	top = write(&header, top, f.Subtitle, 16, "")
	top = write(&header, top, f.Guide, 14, "") + 4
	end := write(&footer, g.h, f.Caption, 14, "")
	if f.Author != "" {
		end = write(&footer, end, "By "+f.Author, 13, "")
	}
	for _, src := range f.Sources {
		end = write(&footer, end, "Source: "+src.Label, 13, src.Href)
	}
	height := top + end + 12
	b.WriteString(svgXMLProlog)
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="%g" height="%g" viewBox="0 -%g %g %g" font-family="sans-serif">`+"\n",
		g.w, height, top, g.w, height)
	fmt.Fprintf(b, "<title>%s</title>\n", html.EscapeString(spec.Title))
	fmt.Fprintf(b, `<rect y="-%g" width="100%%" height="100%%" fill="#ffffff"/>`+"\n", top)
	fmt.Fprintf(b, `<g transform="translate(0,-%g)">%s</g>`+"\n", top, header.String())
	b.WriteString(footer.String())
}
