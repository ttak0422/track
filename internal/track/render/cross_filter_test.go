package render

import (
	"reflect"
	"strings"
	"testing"
)

func TestArticleCrossFilterControls(t *testing.T) {
	const src = `{
		"version":2,"title":"Totals","mark":"bar",
		"figure":{"crossFilter":{"group":"<week>","role":"source"}},
		"data":{"kind":"metric","records":[{"name":"All","time":"A","value":0}]},
		"encoding":{"x":{"field":"time","type":"nominal"},"y":[{"field":"value"}]}
	}`
	source, err := resolveSpecDir([]byte(src), "")
	if err != nil {
		t.Fatal(err)
	}
	target, err := resolveSpecDir([]byte(strings.Replace(src, `"source"`, `"target"`, 1)), "")
	if err != nil {
		t.Fatal(err)
	}
	html, err := RenderDocument(Document{Items: []Item{{Chart: &source}, {Chart: &target}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(html, articleFilterScript) != 1 || strings.Contains(html, "<week>") ||
		strings.Count(html, `"group":"\u003cweek\u003e"`) != 2 {
		t.Fatal("expected one filter controller and two escaped group names")
	}
	source.Spec.Figure.CrossFilter = nil
	target.Spec.Figure.CrossFilter = nil
	html, err = RenderDocument(Document{Items: []Item{{Chart: &source}, {Chart: &target}}})
	if err != nil || strings.Contains(html, articleFilterScript) {
		t.Fatalf("ordinary articles must not load filter controls: %v", err)
	}
}

func TestCrossFilterOptionsCarryFullIndependentAxes(t *testing.T) {
	for _, tc := range []struct {
		role, axis, spec string
		labels, values   []any
	}{
		{"source", "xAxis", `{
			"version":2, "title":"Totals", "mark":"bar",
			"figure":{"crossFilter":{"group":"week","role":"source"}},
			"data":{"kind":"metric","records":[{"name":"Total","time":"A","value":4},{"name":"Total","time":"B","value":9}]},
			"encoding":{"x":{"field":"time","type":"nominal"},"y":[{"field":"value"}]}
		}`, []any{"A", "B"}, []any{4.0, 9.0}},
		{"target", "yAxis", `{
			"version":2, "title":"Open requests", "mark":"bar",
			"figure":{"crossFilter":{"group":"week","role":"target"}},
			"data":{"kind":"metric","records":[{"name":"Open","time":"B","value":3},{"name":"Open","time":"A","value":0}]},
			"encoding":{"x":{"field":"value"},"y":[{"field":"time","type":"nominal"}]}
		}`, []any{"B", "A"}, []any{3.0, 0.0}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			res, err := resolveSpecDir([]byte(tc.spec), "")
			if err != nil {
				t.Fatal(err)
			}
			opt := echartsOptionForTest(t, res)
			figure := opt["_trackFigure"].(map[string]any)
			if !reflect.DeepEqual(figure["crossFilter"], map[string]any{"group": "week", "role": tc.role}) {
				t.Fatalf("missing cross-filter metadata in %v", figure)
			}
			axis := opt[tc.axis].(map[string]any)
			series := opt["series"].([]any)[0].(map[string]any)
			if !reflect.DeepEqual(axis["data"], tc.labels) || !reflect.DeepEqual(series["data"], tc.values) {
				t.Fatalf("unexpected labels %v or values %v", axis["data"], series["data"])
			}
		})
	}
}
