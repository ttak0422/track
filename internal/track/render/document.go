package render

import (
	"bytes"
	"fmt"
	"html"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// Document is a composed article: an ordered mix of prose and charts rendered into one HTML page. The
// caller resolves each chart's data before rendering, so this layer stays free of file IO.
type Document struct {
	Title  string
	Items  []Item
	Beside bool // pair each prose run with a following chart on wide screens
}

// Item is one block of a Document: Markdown prose, a resolved chart, or a resolved table. Exactly one
// is set.
type Item struct {
	Markdown  string
	proseHTML string // only safe Goldmark output from a full Markdown document
	Chart     *viewspec.Resolved
	Table     *viewspec.ResolvedTable
}

// RenderDocument produces the same page from Markdown notes and JSON articles.
// Prose and tables are readable without scripts. Only charts load ECharts.
func RenderDocument(doc Document) (string, error) {
	var charts []string // chart option JSON, in document order
	md := articleMarkdown()
	tableCount := 0
	hasFilter := false

	var body strings.Builder
	paired := false
	for i, it := range doc.Items {
		if doc.Beside && it.Chart == nil && it.Table == nil && i+1 < len(doc.Items) && doc.Items[i+1].Chart != nil {
			paired = true
			body.WriteString(`<div class="article-pair">` + "\n")
		}
		switch {
		case it.Chart != nil:
			optJSON, err := EChartsOptionJSON(*it.Chart)
			if err != nil {
				return "", err
			}
			if it.Chart.Spec.Figure == nil {
				fmt.Fprintf(&body, `<div class="chart-wrap" id="chart-%d"></div>`+"\n", len(charts))
				writeCalloutIndex(&body, it.Chart.Callouts)
			} else {
				writeFigure(&body, fmt.Sprintf("chart-%d", len(charts)), *it.Chart)
			}
			charts = append(charts, optJSON)
		case it.Table != nil:
			if it.Table.Filter {
				hasFilter = true
			}
			writeTable(&body, tableCount, *it.Table)
			tableCount++
		default:
			prose := it.proseHTML
			if prose == "" {
				var buf bytes.Buffer
				if err := md.Convert([]byte(it.Markdown), &buf); err != nil {
					return "", fmt.Errorf("render prose: %w", err)
				}
				prose = buf.String()
			}
			body.WriteString(`<div class="prose">` + prose + "</div>\n")
		}
		if paired && it.Chart != nil {
			body.WriteString("</div>\n")
			paired = false
		}
	}

	title := doc.Title
	if title == "" {
		title = "track document"
	}
	return renderDocumentPage(html.EscapeString(title), body.String(), charts, hasFilter), nil
}

// writeTable renders a resolved table as server-side HTML: an optional filter box plus a <table> with
// escaped headers and cells. id makes the element unique within the page for filter wiring. Tables
// need no CDN, so they render (and filter) offline.
func writeTable(b *strings.Builder, id int, t viewspec.ResolvedTable) {
	b.WriteString(`<div class="table-wrap">` + "\n")
	if t.Filter {
		fmt.Fprintf(b, `<input class="table-filter" data-table-filter="table-%d" placeholder="Filter…" aria-label="Filter table">`+"\n", id)
	}
	fmt.Fprintf(b, `<table id="table-%d">`+"\n<thead><tr>", id)
	for _, c := range t.Columns {
		b.WriteString("<th>" + html.EscapeString(c) + "</th>")
	}
	b.WriteString("</tr></thead>\n<tbody>\n")
	for _, row := range t.Rows {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>" + html.EscapeString(cell) + "</td>")
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody>\n</table>\n</div>\n")
}

// Chart IDs follow document order across both narrow and wide layouts.
func renderDocumentPage(escapedTitle, body string, charts []string, hasFilter bool) string {
	var scripts []string
	if len(charts) > 0 {
		scripts = append(scripts, echartsCDN)
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n")
	b.WriteString(`<meta charset="utf-8">` + "\n")
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">` + "\n")
	b.WriteString("<title>" + escapedTitle + "</title>\n")
	b.WriteString(figureCSS)
	for _, src := range scripts {
		b.WriteString(`<script src="` + src + `"></script>` + "\n")
	}
	b.WriteString("<style>body{margin:0 auto;max-width:880px;padding:24px;font-family:system-ui,sans-serif;line-height:1.6}" +
		".chart-wrap{position:relative;height:360px;margin:24px 0}.prose{margin:16px 0}" +
		".table-wrap{margin:24px 0;overflow-x:auto}.table-filter{margin-bottom:8px;padding:6px 8px;width:100%;box-sizing:border-box}" +
		"table{border-collapse:collapse;width:100%}th,td{border:1px solid #ddd;padding:6px 10px;text-align:left}thead th{background:#f5f5f5}</style>\n")
	b.WriteString(`<style>
.prose{overflow-wrap:anywhere;max-width:70ch;margin-inline:auto}
.prose img{max-width:100%}
.prose pre,.prose table{display:block;overflow:auto}
.article-pair>*{min-width:0;width:100%}
@media (min-width:56rem){
  body:has(.article-pair){max-width:72rem}
  .article-pair{display:grid;grid-template-columns:minmax(0,2fr) minmax(0,3fr);gap:2rem;align-items:start}
}
</style>`)
	b.WriteString("</head>\n<body>\n<main>\n")
	b.WriteString(body)
	b.WriteString("</main>\n")
	if len(charts) == 0 && !hasFilter {
		b.WriteString("</body>\n</html>\n")
		return b.String()
	}
	b.WriteString("<script>\n")
	if len(charts) > 0 {
		// Scan only the compact option JSON emitted by EChartsOptionJSON.
		// Escaped quotes inside labels cannot match a property name.
		options := strings.Join(charts, ",")
		hasCallouts := strings.Contains(options, `"annotation":`)
		if hasCallouts {
			b.WriteString(pointCalloutScript)
		}
		b.WriteString("const charts = [" + options + "];\n")
		b.WriteString(`const instances = charts.map((o, i) => {` + "\n")
		b.WriteString(`  const c = echarts.init(document.getElementById("chart-" + i));` + "\n")
		b.WriteString("  c.setOption(o);\n")
		if hasCallouts {
			b.WriteString("  trackPointAnnotations(c, o);\n")
		}
		b.WriteString("  return c;\n});\n")
		b.WriteString(`addEventListener("resize", () => instances.forEach(c => c.resize()));` + "\n")
		if len(charts) > 1 && strings.Contains(options, `"crossFilter":`) {
			b.WriteString(articleFilterScript)
		}
	}
	if hasFilter {
		b.WriteString(`document.querySelectorAll(".table-filter").forEach(input => {` + "\n")
		b.WriteString(`  const rows = document.getElementById(input.dataset.tableFilter).tBodies[0].rows;` + "\n")
		b.WriteString(`  input.addEventListener("input", () => {` + "\n")
		b.WriteString(`    const q = input.value.toLowerCase();` + "\n")
		b.WriteString(`    for (const r of rows) r.style.display = r.textContent.toLowerCase().includes(q) ? "" : "none";` + "\n")
		b.WriteString(`  });` + "\n})\n")
	}
	b.WriteString("</script>\n</body>\n</html>\n")
	return b.String()
}
