package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ttak0422/track/internal/track/dataset"
)

func TestChartAndMetricsFencesShareDataAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.jsonl")
	save := func(data string, stamp time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	chart := "```viewspec\n" + `{"version":2,"mark":"line","data":{"source":"./data.jsonl","kind":"metric"},
		"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]},
		"overlays":[{"source":"data.jsonl","kind":"event","label":"title"}]}` + "\n```"
	dashboard := "```metrics-dashboard\n" + `{"title":"Levels","panels":[
		{"type":"timeseries","datasource":{"type":"track","uid":"data.jsonl"},"targets":[{"expr":"level"}]},
		{"type":"stat","datasource":{"type":"track","uid":"data.jsonl"},"targets":[{"expr":"level"}]}
	]}` + "\n```"
	slug := func(string) (string, bool) { return "", false }
	first := time.Date(2026, 1, 3, 12, 30, 0, 0, time.UTC)
	// Reverse the time order to catch in-place sorting of a chart's input.
	save(`{"time":"2026-01-02","name":"level","value":4,"title":"Before"}
{"time":"2026-01-01","name":"level","value":3,"title":"Earlier"}`, first)
	var files dataset.Snapshot
	before := resolveViewSpecBlocks(chart, dir, slug, &files)
	if !strings.Contains(before, `"formatter":"Before"`) {
		t.Fatal(before)
	}
	// A cached chart path is still subject to the dashboard's bare filename rule.
	badUID := strings.ReplaceAll(dashboard, "data.jsonl", "./data.jsonl")
	if got := resolveMetricsDashboardBlocks(badUID, dir, slug, &files); !strings.Contains(got, "datasource must be") {
		t.Fatal(got)
	}
	save(`{"time":"2026-01-03","name":"level","value":7,"title":"After"}`, first.Add(time.Hour))
	panels := resolveMetricsDashboardBlocks(dashboard, dir, slug, &files)
	if strings.Count(panels, `"latest_observation":"2026-01-02"`) != 2 || strings.Count(panels, `"data_updated_at":"2026-01-03T12:30:00Z"`) != 2 {
		t.Fatalf("dashboard mixed observations or timestamps: %s", panels)
	}
	if again := resolveViewSpecBlocks(chart, dir, slug, &files); again != before {
		t.Fatalf("dashboard changed the chart: %s", again)
	}

	var next dataset.Snapshot
	fresh := resolveMetricsDashboardBlocks(dashboard, dir, slug, &next)
	if strings.Count(fresh, `"latest_observation":"2026-01-03"`) != 2 {
		t.Fatal(fresh)
	}
	save("malformed\n", first)
	if got := resolveViewSpecBlocks(chart, dir, slug, &next); !strings.Contains(got, `"formatter":"After"`) {
		t.Fatal(got)
	}
	var broken dataset.Snapshot
	if got := resolveMetricsDashboardBlocks(dashboard, dir, slug, &broken); !strings.Contains(got, "line 1") {
		t.Fatal(got)
	}
	save(`{"time":"2026-01-03","name":"level","value":7,"title":"Fixed"}`, first)
	if got := resolveViewSpecBlocks(chart, dir, slug, &broken); !strings.Contains(got, "line 1") {
		t.Fatal(got)
	}
	if got := resolveViewSpecBlocks(chart, dir, slug, new(dataset.Snapshot)); !strings.Contains(got, `"formatter":"Fixed"`) {
		t.Fatal(got)
	}
}
