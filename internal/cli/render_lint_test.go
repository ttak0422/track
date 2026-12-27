package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderLintResolvesRelativeDataWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	spec := `{"version":2,"title":"By team","figure":{"width":480,"height":320},"mark":"bar",
		"data":{"source":"issues.jsonl","kind":"metric"},
		"encoding":{"x":{"field":"time"},"y":[{"field":"value"}],
		"color":{"field":"entity","type":"nominal","colors":{"a":"#eee","b":"#EEEEEE","other":"red"}}},
		"filter":{"field":"name","equals":"kept"}}`
	data := `{"version":1,"name":"ignored","entity":"other","time":"d1","value":1}
{"version":1,"name":"kept","entity":"a","time":"d1","value":1}
{"version":1,"name":"kept","entity":"b","time":"d1","value":2}
`
	inputs := map[string]string{"issues.jsonl": data, "spec.json": spec}
	for name, content := range inputs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	specPath := filepath.Join(dir, "spec.json")
	report, code := runIn(t, dir, "render", "--spec", specPath, "--lint", "--renderer", "svg")
	if code != 0 || report["renderer"] != "svg" || report["chart"] != "bar" || report["path"] != nil ||
		report["width"] != float64(480) || report["height"] != float64(320) || report["background"] != "#ffffff" {
		t.Fatalf("unexpected report: %v", report)
	}
	warnings, ok := report["warnings"].([]any)
	if !ok || len(warnings) != 3 {
		t.Fatalf("expected only warnings for the two visible series: %v", report)
	}
	for i, want := range []string{"low-contrast", "low-contrast", "duplicate-color"} {
		w := warnings[i].(map[string]any)
		if w["code"] != want || w["location"] != fmt.Sprintf("series[%d]", min(i, 1)) {
			t.Errorf("unexpected warning %v", w)
		}
		for _, key := range []string{"evidence", "suggestion"} {
			if message, ok := w[key].(string); !ok || message == "" {
				t.Errorf("missing %s in %v", key, w)
			}
		}
	}
	for _, extra := range [][]string{{"--out", specPath}, {"--out="}, {"--renderer", "unknown"}} {
		if result, code := runIn(t, dir, append([]string{"render", "--spec", specPath, "--lint"}, extra...)...); code != 1 || result["error"] == nil {
			t.Errorf("expected error for %v, got %v", extra, result)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != len(inputs) {
		t.Fatalf("lint created unexpected files: %v (%v)", entries, err)
	}
	for name, content := range inputs {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != content {
			t.Fatalf("lint changed %s: %v", name, err)
		}
	}
}

func TestRenderLintReportsErrorsAndEmptyWarnings(t *testing.T) {
	dir := t.TempDir()
	chart := `{"version":2,"mark":"line","data":{"kind":"metric","records":[
		{"name":"test","time":"a","value":1},{"name":"test","time":"b","value":2}]},
		"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]}}`
	for _, tc := range []struct{ name, input, problem string }{
		{"clean.json", chart, ""},
		{"article.json", `{"version":1,"blocks":[{"markdown":"hello"}]}`, "single chart"},
		{"article.MD", "# Example", "single chart"},
		{"bad.json", `{`, "decode view spec"},
		{"domain.json", strings.Replace(chart, `"field":"value"`, `"field":"value","domain":[0,1]`, 1), "outside explicit domain"},
		{"overlay.json", chart[:len(chart)-1] + `,"overlays":[{"source":"missing.jsonl","kind":"event","at":"time","label":"title"}]}`, "overlay[0]"},
	} {
		path := filepath.Join(dir, tc.name)
		if err := os.WriteFile(path, []byte(tc.input), 0o600); err != nil {
			t.Fatal(err)
		}
		report, code := runIn(t, dir, "render", "--spec", path, "--lint")
		if tc.problem != "" {
			if code != 1 || !strings.Contains(fmt.Sprint(report["error"]), tc.problem) {
				t.Errorf("%s expected %q, got %v", tc.name, tc.problem, report)
			}
		} else if warnings, ok := report["warnings"].([]any); code != 0 || report["renderer"] != "echarts" || !ok || len(warnings) != 0 {
			t.Errorf("expected a clean report, got %v", report)
		}
	}
	help, code := capture(t, func() int { return Run([]string{"render", "--help"}) })
	if code != 0 || !strings.Contains(help, "--lint") || !strings.Contains(help, "Omit --out") {
		t.Fatalf("missing lint usage in render help")
	}
}
