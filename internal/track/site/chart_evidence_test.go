package site

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/index"
)

func TestPublishNestedChartEvidence(t *testing.T) {
	body := "```viewspec\n" + `{
		"version":2,"mark":"treemap","data":{"kind":"metric","records":[
			{"name":"A","time":"T","value":5,"sector":"G","cap":10,"ref":"12345"},
			{"name":"B","time":"T","value":6,"sector":"G","cap":5,"ref":"67890"}]},
		"encoding":{"x":{"field":"name","type":"nominal"},"y":[{"field":"sector","type":"nominal"}],
			"size":{"field":"cap"},"color":{"field":"value"},"note":{"field":"ref"}}}` + "\n```"
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Chart", "# Chart\n\n"+body+"\n")
	writeVaultNote(t, cfg, 12345, "Source", "# Source\n")
	writeVaultNote(t, cfg, 67890, "Unpublished", "# Unpublished\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{12345}}, fakeFrontend(t), out); err != nil {
		t.Fatal(err)
	}
	published := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json")).Note.Body
	if !strings.Contains(published, `"children"`) || strings.Count(published, `"note"`) != 1 ||
		!strings.Contains(published, `"note":"`+PublishID(12345)+`"`) ||
		strings.Contains(published, "12345") || strings.Contains(published, "67890") {
		t.Fatalf("unexpected published evidence: %s", published)
	}
}
