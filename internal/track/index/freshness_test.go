package index

import (
	"os"
	"testing"
	"time"

	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

func setFileAt(t *testing.T, path, body string, ts time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	setMtime(t, path, ts)
}

func setMtime(t *testing.T, path string, ts time.Time) {
	t.Helper()
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func requireRefresh(t *testing.T, ix *Indexer, want bool) {
	t.Helper()
	if got, err := ix.RefreshIfStale(); err != nil || got != want {
		t.Fatalf("refresh=%v, want %v, err=%v", got, want, err)
	}
}

func TestRefreshPreciseVersions(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "original", note.Metadata{Title: "Old"})
	body, meta := cfg.NotePath(1), cfg.MetadataPath(1)
	ts := time.Unix(1720000000, 100_000_000)
	setFileAt(t, meta, "version: 3\ntitle: Old\n", ts)
	setFileAt(t, body, "original", ts)
	ix := New(cfg, s)
	requireRefresh(t, ix, true)
	requireRefresh(t, ix, false)
	setFileAt(t, meta, "version: 3\ntitle: New\n", ts.Add(time.Millisecond))
	requireRefresh(t, ix, true)
	if _, ok, err := s.ResolveTerm("New"); err != nil || !ok {
		t.Fatalf("sidecar title stale: %v", err)
	}
	requireRefresh(t, ix, false)
	// A sync client may preserve mtime on a changed-length write or on
	// atomic replacement of a file of the very same size.
	setFileAt(t, body, "alpha", ts)
	requireRefresh(t, ix, true)
	requireRefresh(t, ix, false)
	setFileAt(t, body+".tmp", "bravo", ts)
	if err := os.Rename(body+".tmp", body); err != nil {
		t.Fatal(err)
	}
	requireRefresh(t, ix, true)
	hits, err := s.SearchBodyFTS(store.SearchQuery{Text: "bravo"}, 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("replacement not indexed: %v %v", hits, err)
	}
	times, err := s.NoteMtimes()
	if err != nil || times[1] != ts.Unix() {
		t.Fatalf("ranking mtime must remain in seconds: %v %v", times, err)
	}
	requireRefresh(t, ix, false)
}

func TestRefreshPartialSameSecond(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "original", note.Metadata{Title: "Good"})
	writeNote(t, cfg, 2, "other", note.Metadata{Title: "Unavailable"})
	ts := time.Unix(1720000000, 100_000_000)
	setFileAt(t, cfg.NotePath(1), "original", ts)
	setFileAt(t, cfg.MetadataPath(2), "version: 3\ntitle: [broken\n", ts)
	ix := New(cfg, s)
	report, err := ix.Full()
	if err != nil || report.ReadState == nil {
		t.Fatalf("want partial read: %+v %v", report, err)
	}
	requireRefresh(t, ix, false)
	setFileAt(t, cfg.NotePath(1), "modified", ts.Add(time.Millisecond))
	requireRefresh(t, ix, true)
	requireRefresh(t, ix, false)
	setFileAt(t, cfg.MetadataPath(2), "version: 3\ntitle: Healthy\n", ts.Add(time.Millisecond))
	requireRefresh(t, ix, true)
	if state, err := s.ReadState(); err != nil || state.Partial {
		t.Fatalf("repaired note still stale: %+v %v", state, err)
	}
	if _, ok, err := s.ResolveTerm("Healthy"); err != nil || !ok {
		t.Fatal("missed repaired title", err)
	}
	requireRefresh(t, ix, false)
}
