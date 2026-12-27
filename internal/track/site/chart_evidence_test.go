package site

import (
	"strings"
	"testing"
)

func TestPublishNestedChartEvidence(t *testing.T) {
	body := "```viewspec\n" + `{
		"version":2,"mark":"treemap","data":{"kind":"metric","records":[
			{"name":"A","time":"T","value":5,"sector":"G","cap":10,"ref":"12345"},
			{"name":"B","time":"T","value":6,"sector":"G","cap":5,"ref":"67890"}]},
		"encoding":{"x":{"field":"name","type":"nominal"},"y":[{"field":"sector","type":"nominal"}],
			"size":{"field":"cap"},"color":{"field":"value"},"note":{"field":"ref"}}}` + "\n```"
	published := resolveViewSpecBlocks(body, "", func(ref string) (string, bool) {
		return "publicSlug", ref == "12345"
	})
	if !strings.Contains(published, `"children"`) || strings.Count(published, `"note"`) != 1 ||
		!strings.Contains(published, `"note":"publicSlug"`) ||
		strings.Contains(published, "12345") || strings.Contains(published, "67890") {
		t.Fatalf("unexpected published evidence: %s", published)
	}
}
