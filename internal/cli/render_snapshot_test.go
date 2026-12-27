package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/article"
	"github.com/ttak0422/track/internal/track/dataset"
)

func TestArticleReusesFirstReadForChartOverlayAndTable(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "article.json")
	path := filepath.Join(dir, "data.jsonl")
	save := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(`{"name":"sample","time":"2026-08-01","value":27,"title":"Old"}`)
	a, err := article.Load(strings.NewReader(`{"version":1,"blocks":[
		{"chart":{"version":2,"mark":"line","data":{"source":"data.jsonl","kind":"metric"},
		"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]},
		"overlays":[{"source":"./data.jsonl","kind":"event","label":"title"}]}},
		{"table":{"data":{"source":"data.jsonl","kind":"metric"},"columns":[{"field":"title"}]}}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	a.Blocks[1].Table.Data.Source = path // absolute and relative spellings share the read
	var files dataset.Snapshot
	if _, err := resolveChart(spec, *a.Blocks[0].Chart, &files); err != nil {
		t.Fatal(err)
	}
	save(`{"name":"sample","time":"2026-08-02","value":39,"title":"New"}`)
	check := func(files *dataset.Snapshot, value float64, title string) {
		t.Helper()
		doc, err := resolveArticle(spec, a, files)
		if err != nil {
			t.Fatal(err)
		}
		chart := doc.Items[0].Chart
		if chart.Series[0].Values[0] != value || chart.Markers[0].Label != title || doc.Items[1].Table.Rows[0][0] != title {
			t.Fatalf("chart, overlay or table changed: %+v %+v", chart, doc.Items[1].Table)
		}
	}
	check(&files, 27, "Old")
	check(new(dataset.Snapshot), 39, "New")
	// Reusing decoded rows does not reuse another consumer's schema validation.
	a.Blocks[1].Table.Data.Kind = dataset.KindPrice
	if _, err := resolveArticle(spec, a, &files); err == nil || !strings.Contains(err.Error(), "blocks[1]: data: record 1") {
		t.Fatalf("missing table validation error: %v", err)
	}
}
