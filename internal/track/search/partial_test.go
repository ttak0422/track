package search

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

func TestPartialBodySearchKeepsHealthyHits(t *testing.T) {
	vault := t.TempDir()
	cfg := &config.Config{VaultDir: vault, DBPath: filepath.Join(vault, "cache.db"), Extensions: []string{".md"}}
	if err := os.MkdirAll(cfg.NoteDir(), 0755); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		id          int64
		title, body string
	}{
		{1, "probe", "xy needle"},
		{2, "second", "xy needle probe"},
		{3, "third", "xy needle"},
	} {
		if err := os.WriteFile(cfg.NotePath(row.id), []byte(row.body), 0644); err != nil {
			t.Fatal(err)
		}
		if err := note.WriteMetadata(cfg.MetadataPath(row.id), note.Metadata{Title: row.title}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cfg.NotePath(2), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(cfg.NotePath(2), 0644)
	if _, err := os.ReadFile(cfg.NotePath(2)); err == nil {
		t.Skip("permission fixture not enforced")
	}
	// The title fills the page. The extra FTS hit proves truncation without a snippet read.
	page, err := Scoped(cfg, s, store.SearchQuery{Text: "probe"}, 1, store.SearchAll)
	if err != nil || !page.Truncated || len(page.Results) != 1 || page.Results[0].NoteID != 1 {
		t.Fatalf("expected one visible title and one hidden body: %+v %v", page, err)
	}
	if state, err := s.ReadState(); err != nil || state.Partial {
		t.Fatalf("hidden body read: %+v %v", state, err)
	}
	// Two characters now use the same FTS contract as longer terms. The
	// unavailable hit is retained, but no unverified snippet is claimed.
	page, err = Scoped(cfg, s, store.SearchQuery{Text: "xy"}, 10, store.SearchBody)
	results := page.Results
	if err != nil || len(results) != 3 {
		t.Fatalf("cached bigram hits lost: %+v %v", results, err)
	}
	for _, hit := range results {
		if hit.NoteID == 2 && (hit.Line != 0 || hit.Snippet != "") {
			t.Fatalf("unverified snippet on an unreadable file: %+v", hit)
		}
		if hit.NoteID != 2 && hit.Line != 1 {
			t.Fatalf("missing verified line: %+v", hit)
		}
	}
	state, err := s.ReadState()
	if err != nil || !state.Partial || !state.CacheUsed {
		t.Fatalf("missing status: %+v %v", state, err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		changed, err := index.New(cfg, s).RefreshIfStale()
		if err != nil || changed {
			t.Fatalf("unchanged query failure bypassed retry backoff: %v %v", changed, err)
		}
	}
	page, err = Scoped(cfg, s, store.SearchQuery{Text: "needle"}, 10, store.SearchBody)
	results = page.Results
	if err != nil || len(results) != 3 {
		t.Fatalf("cached FTS not usable: %+v %v", results, err)
	}
	if err := os.Chmod(cfg.NotePath(2), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatal(err)
	}
	state, err = s.ReadState()
	if err != nil || state.Partial {
		t.Fatalf("recovery status %+v %v", state, err)
	}
}
