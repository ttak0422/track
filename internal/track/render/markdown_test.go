package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const articleSpec = `{"version":2,"mark":"bar","title":"Sample","data":{"kind":"metric","records":[{"name":"n","time":"day","value":7}]},"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]}}`

func TestMarkdownSharesTheArticleRenderer(t *testing.T) {
	source := "# Weekly report\n\nSee [counts][ref].\n\n~~~VIEWspec\n" + articleSpec + "\n~~~\n\n**After** the chart.\n\n[ref]: https://example.org/\n"
	doc, err := MarkdownDocument([]byte(strings.ReplaceAll(source, "\n", "\r\n")), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Items) != 3 || doc.Items[1].Chart == nil || doc.Title != "Weekly report" {
		t.Fatalf("wrong article: %+v", doc)
	}
	doc.Beside = true
	page, err := RenderDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, part := range []string{`<title>Weekly report</title>`, `<div class="article-pair">`, `<h1>Weekly report</h1>`, `<a href="https://example.org/">counts</a>`, `id="chart-0"`, `<strong>After</strong>`, `"data":[7]`} {
		index := strings.Index(page, part)
		if index <= last {
			t.Fatalf("missing or misplaced %q: %s", part, page)
		}
		last = index
	}
	if strings.Count(page, echartsCDN) != 1 || strings.Contains(page, "npm/marked") {
		t.Fatal("unexpected script dependencies")
	}
}

func TestMarkdownPreservesExamplesAndRequiresClosedBlocks(t *testing.T) {
	fence := "```viewspec\n" + articleSpec + "\n```"
	for _, src := range []string{
		"````markdown\n" + fence + "\n````\n", "> " + strings.ReplaceAll(fence, "\n", "\n> "),
		"~~~text\n" + fence + "\n~~~", "```viewspec\n" + articleSpec + "\n", "```viewspec\n" + articleSpec,
		"```viewspec", "    " + strings.ReplaceAll(fence, "\n", "\n    "),
	} {
		d, err := MarkdownDocument([]byte(src), "")
		if err != nil {
			t.Fatal(err)
		}
		page, err := RenderDocument(d)
		if err != nil || strings.Contains(page, echartsCDN) || !strings.Contains(page, "<code") {
			t.Errorf("ran or lost literal code %q: %v %s", src, err, page)
		}
	}
	for _, src := range []string{"", "```viewspec\n```", "~~~viewspec\n" + articleSpec + " {}\n~~~", fence + "\n\n~~~viewspec\nbad\n~~~"} {
		if _, err := MarkdownDocument([]byte(src), ""); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

func TestArticleTitleIsPlainText(t *testing.T) {
	d, err := MarkdownDocument([]byte("# **Rain** &amp; [wind](https://example.org/)"), "")
	if err != nil || d.Title != "Rain & wind" {
		t.Fatalf("title %q: %v", d.Title, err)
	}
}

func TestMarkdownFilesRequireExplicitRoot(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"name":"sample","time":"now","value":9}` + "\n")
	for _, path := range []string{filepath.Join(root, "secret.jsonl"), filepath.Join(dir, "inside.jsonl")} {
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "secret.jsonl"), filepath.Join(dir, "shortcut.jsonl")); err != nil {
		t.Skip(err)
	}
	spec := func(file string) []byte {
		j := strings.Replace(articleSpec, `"records":[{"name":"n","time":"day","value":7}]`, `"source":"`+file+`"`, 1)
		return []byte("~~~viewspec\n" + j + "\n~~~")
	}
	if _, err := MarkdownDocument(spec("inside.jsonl"), ""); err == nil || !strings.Contains(err.Error(), "--data-dir") {
		t.Fatalf("implicit external data: %v", err)
	}
	for _, bad := range []string{"../secret.jsonl", filepath.Join(root, "secret.jsonl"), "shortcut.jsonl"} {
		if _, err := MarkdownDocument(spec(bad), dir); err == nil {
			t.Errorf("read outside root: %s", bad)
		}
	}
	doc, err := MarkdownDocument(spec("inside.jsonl"), dir)
	if err != nil || len(doc.Items) != 1 || doc.Items[0].Chart.Series[0].Values[0] != 9 {
		t.Fatalf("confined source: %+v %v", doc, err)
	}
	overlay := strings.Replace(articleSpec, `"mark":"bar",`, `"mark":"bar","overlays":[{"source":"events.jsonl","kind":"event"}],`, 1)
	if _, err := MarkdownDocument([]byte("~~~viewspec\n"+overlay+"\n~~~"), ""); err == nil || !strings.Contains(err.Error(), "overlay source") {
		t.Errorf("silently dropped overlay: %v", err)
	}
}

func TestArticleProseIsReadableWithoutScripts(t *testing.T) {
	source := `# Title

<script>alert("raw")</script>

[unsafe](javascript:alert%281%29)

| Column |
| --- |
| Value |`
	doc, err := MarkdownDocument([]byte(source), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []Document{doc, {Items: []Item{{Markdown: source}}}} {
		result, err := RenderDocument(d)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(result, "<script") || strings.Contains(result, "javascript:") || !strings.Contains(result, "<table>") || !strings.Contains(result, "<h1>Title</h1>") {
			t.Errorf("unsafe or incomplete output: %s", result)
		}
	}
}
