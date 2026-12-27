package render

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/viewspec"
)

func figureResult() viewspec.Resolved {
	r := resolvedChart(viewspec.ChartLine, "Notes", []float64{1, 3})
	r.Spec.Title = "Notes & pages"
	r.Spec.Figure = &viewspec.Figure{Subtitle: "Four weeks", Guide: "Each point is a week", Caption: "<script>unsafe()</script>", Author: "A & B",
		Sources: []viewspec.FigureSource{{Label: "Study", Href: "https://example.org/?a=1&b=2"}, {Label: "Notebook"}},
		Width:   614, Height: 330, Hint: "Hover for details", Interaction: "inspect"}
	return r
}

func TestFigureHTML(t *testing.T) {
	r := figureResult()
	single, err := (ECharts{}).Render(r)
	if err != nil {
		t.Fatal(err)
	}
	page, err := RenderDocument(Document{Items: []Item{{Chart: &r}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{single, page} {
		for _, want := range []string{`class="track-figure"`, `style="max-width:614px"`, `style="height:330px"`, `aria-label="Notes &amp; pages"`,
			"<strong>Notes &amp; pages</strong>", "Four weeks", "Each point is a week", "<figcaption>", "&lt;script&gt;unsafe()", "By A &amp; B",
			`<a href="https://example.org/?a=1&amp;b=2">Study</a>`, "Source: Notebook", "Hover for details"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q", want)
			}
		}
		if strings.Contains(out, "<script>unsafe()") {
			t.Error("rendered markup from metadata")
		}
	}
}

func TestFigureInteraction(t *testing.T) {
	r := figureResult()
	r.Series = append(r.Series, viewspec.Series{Label: "Pages", Values: []float64{3, 5}})
	for _, mode := range []string{"explore", "inspect", "static"} {
		r.Spec.Figure.Interaction = mode
		r.Spec.Figure.Hint = ""
		opt := echartsOptionForTest(t, r)
		if opt["title"] != nil || opt["_trackFigure"].(map[string]any)["title"] != r.Spec.Title {
			t.Fatalf("duplicate or missing figure title")
		}
		if (opt["dataZoom"] != nil) != (mode == "explore") || (opt["legend"].(map[string]any)["selectedMode"] == false) != (mode != "explore") {
			t.Errorf("incorrect navigation in %s", mode)
		}
		if (opt["tooltip"].(map[string]any)["show"] == false) != (mode == "static") || (opt["series"].([]any)[0].(map[string]any)["silent"] == true) != (mode == "static") {
			t.Errorf("incorrect pointer behavior in %s", mode)
		}
	}
	tree := treemapResolved("sequential")
	tree.Spec = r.Spec
	if echartsOptionForTest(t, tree)["series"].([]any)[0].(map[string]any)["roam"] != false {
		t.Fatal("static treemap allows roaming")
	}
}

func TestFigureSVG(t *testing.T) {
	r := figureResult()
	for _, kind := range []viewspec.ChartType{viewspec.ChartLine, viewspec.ChartGauge, viewspec.ChartHeatmap, viewspec.ChartTreemap, viewspec.ChartBubble} {
		r.Chart = kind
		out, err := (SVG{}).Render(r)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			W     int    `xml:"width,attr"`
			H     int    `xml:"height,attr"`
			Title string `xml:"title"`
		}
		if err := xml.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Title != r.Spec.Title || doc.W != 614 || doc.H <= 330 {
			t.Errorf("%s geometry: %+v", kind, doc)
		}
		for _, want := range []string{"Four weeks", "Each point is a week", "Source: Notebook", "By A &amp; B", "&lt;script&gt;unsafe()", `href="https://example.org/?a=1&amp;b=2"`} {
			if !strings.Contains(out, want) {
				t.Errorf("%s missing %q", kind, want)
			}
		}
		if strings.Contains(out, r.Spec.Figure.Hint) {
			t.Error("interactive hint in static output")
		}
	}
}

func TestFigureRenderRejectsUnvalidatedLink(t *testing.T) {
	r := figureResult()
	r.Spec.Figure.Sources[0].Href = "javascript:alert(1)"
	if _, err := EChartsOptionJSON(r); err == nil {
		t.Fatal("unsafe HTML source")
	}
	if _, err := (SVG{}).Render(r); err == nil {
		t.Fatal("unsafe SVG source")
	}
}
