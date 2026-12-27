package render

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Go through the same strict spec loader and JSON round trip used by embeds.
func evidenceOption(t *testing.T, mark, kind, encoding, records string) map[string]any {
	t.Helper()
	spec := fmt.Sprintf(`{"version":2,"mark":%q,"data":{"kind":%q,"records":[%s]},
		"encoding":{%s,"href":{"field":"url"},"note":{"field":"source"},"detail":[{"field":"reason","title":"Why"}]}}`,
		mark, kind, records, encoding)
	res, err := resolveSpecDir([]byte(spec), "")
	if err != nil {
		t.Fatal(err)
	}
	return echartsOptionForTest(t, res)
}

func evidenceData(opt map[string]any, index int) []any {
	return opt["series"].([]any)[index].(map[string]any)["data"].([]any)
}

func checkEvidence(t *testing.T, value any, ref string, want any) map[string]any {
	t.Helper()
	item := value.(map[string]any)
	if !reflect.DeepEqual(item["value"], want) || item["note"] != ref || item["href"] != "https://example.org/"+ref || item["cursor"] != "pointer" {
		t.Fatalf("expected %s with value %v, got %+v", ref, want, item)
	}
	detail := item["detail"]
	if detail == nil {
		detail = item["_trackDetail"]
	}
	row := detail.([]any)[0].(map[string]any)
	if row["label"] != "Why" || row["value"] != "row "+ref {
		t.Fatalf("wrong detail for %s: %v", ref, row)
	}
	return item
}

const evidenceRecords = `
	{"time":"M","name":"A","value":null,"missing_reason":"gap","source":"99","size":0},
	{"time":"T","name":"B","value":3,"x":2,"group":"G","size":4,"source":"11","url":"https://example.org/11","reason":"row 11"},
	{"time":"W","name":"B","value":5,"x":6,"group":"G","size":8,"source":"22","url":"https://example.org/22","reason":"row 22"}`

func TestChartEvidenceAfterSkippedRowsAndGrouping(t *testing.T) {
	const grid = `"x":{"field":"time","type":"nominal"},"y":[{"field":"name","type":"nominal"}]`
	t.Run("heatmap skips missing values", func(t *testing.T) {
		opt := evidenceOption(t, "rect", "metric", grid+`,"color":{"field":"value"}`, evidenceRecords)
		data := evidenceData(opt, 0)
		if len(data) != 2 {
			t.Fatalf("expected two cells: %v", data)
		}
		checkEvidence(t, data[0], "11", []any{"T", "B", 3.0})
		checkEvidence(t, data[1], "22", []any{"W", "B", 5.0})
	})
	t.Run("timeline includes points without an optional size", func(t *testing.T) {
		opt := evidenceOption(t, "point", "metric", grid+`,"size":{"field":"value"}`, evidenceRecords)
		data := evidenceData(opt, 0)
		if data[0].(map[string]any)["note"] != "99" {
			t.Fatal("the first dot still represents a record")
		}
		checkEvidence(t, data[1], "11", []any{"T", "B", 3.0})
	})
	t.Run("bubble filters inside each color series", func(t *testing.T) {
		const enc = `"x":{"field":"x"},"y":[{"field":"value"}],"size":{"field":"size"},"color":{"field":"group","type":"nominal"}`
		opt := evidenceOption(t, "point", "metric", enc, strings.Replace(evidenceRecords, `"size":0`, `"group":"G","size":0`, 1))
		data := evidenceData(opt, 0)
		if len(data) != 2 {
			t.Fatalf("expected two bubbles: %v", data)
		}
		item := checkEvidence(t, data[0], "11", []any{2.0, 3.0})
		if item["symbolSize"] != 8.0 {
			t.Fatalf("lost bubble size: %v", item)
		}
		checkEvidence(t, data[1], "22", []any{6.0, 5.0})
	})
	t.Run("treemap links only drawable leaves", func(t *testing.T) {
		const enc = `"x":{"field":"time","type":"nominal"},"y":[{"field":"group","type":"nominal"}],"size":{"field":"size"},"color":{"field":"value"}`
		opt := evidenceOption(t, "treemap", "metric", enc, evidenceRecords)
		group := evidenceData(opt, 0)[0].(map[string]any)
		if group["name"] != "G" || group["note"] != nil || group["href"] != nil || group["detail"] != nil {
			t.Fatalf("group inherited a record: %v", group)
		}
		leaves := group["children"].([]any)
		checkEvidence(t, leaves[0], "11", []any{4.0, 3.0})
		checkEvidence(t, leaves[1], "22", []any{8.0, 5.0})
	})
}

func TestGaugeEvidenceFollowsTheDisplayedReading(t *testing.T) {
	const enc = `"y":[{"field":"value"}]`
	opt := evidenceOption(t, "gauge", "metric", enc, evidenceRecords)
	item := checkEvidence(t, evidenceData(opt, 0)[0], "22", 5.0)
	if item["detail"] != nil || opt["tooltip"].(map[string]any)["trigger"] != "item" {
		t.Fatal("gauge evidence must preserve ECharts' detail label and trigger on the pointer")
	}
	empty := evidenceOption(t, "gauge", "metric", enc, evidenceRecords+`,{"time":"F","name":"B","value":null,"missing_reason":"gone","source":"99"}`)
	if got := evidenceData(empty, 0)[0]; !reflect.DeepEqual(got, map[string]any{"value": nil}) {
		t.Fatalf("empty gauge retained evidence: %v", got)
	}
}

func TestCandleEvidenceFollowsSortLimitAndRawVolume(t *testing.T) {
	const enc = `"x":{"field":"time","sort":"descending","limit":2},"y":[{"field":"volume","mark":"bar","axis":"y2"},{"field":"close","window":2}]`
	const records = `
		{"time":"A","entity":"X","open":1,"high":5,"low":1,"close":4,"volume":50,"source":"99"},
		{"time":"C","entity":"X","open":4,"high":6,"low":2,"close":3,"volume":30,"source":"11","url":"https://example.org/11","reason":"row 11"},
		{"time":"B","entity":"X","open":3,"high":7,"low":2,"close":6,"volume":20,"source":"22","url":"https://example.org/22","reason":"row 22"}`
	opt := evidenceOption(t, "candlestick", "price", enc, records)
	ohlc := evidenceData(opt, 0)
	if len(ohlc) != 2 {
		t.Fatalf("limit ignored: %v", ohlc)
	}
	checkEvidence(t, ohlc[0], "11", []any{4.0, 3.0, 2.0, 6.0})
	checkEvidence(t, ohlc[1], "22", []any{3.0, 6.0, 2.0, 7.0})
	volume := checkEvidence(t, evidenceData(opt, 1)[0], "11", 30.0)
	if volume["itemStyle"].(map[string]any)["color"] != candleDown {
		t.Fatalf("lost the falling bar style: %v", volume)
	}
	if got := evidenceData(opt, 2); !reflect.DeepEqual(got, []any{3.5, 4.5}) {
		t.Fatalf("rolling averages should not cite a single record: %v", got)
	}
}

func TestRollingMeanDoesNotBorrowARecord(t *testing.T) {
	const enc = `"x":{"field":"time"},"y":[{"field":"value","window":2},{"field":"value"}]`
	opt := evidenceOption(t, "line", "metric", enc, evidenceRecords)
	if got := evidenceData(opt, 0); !reflect.DeepEqual(got, []any{nil, nil, 4.0}) {
		t.Fatalf("unexpected rolling provenance: %v", got)
	}
	checkEvidence(t, evidenceData(opt, 1)[2], "22", 5.0)
}
