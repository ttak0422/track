package store

import (
	"testing"

	"github.com/ttak0422/track/internal/track/note"
)

func TestSearchSnapshotPinsBodiesRanksAndReadState(t *testing.T) {
	writer := newTestStore(t)
	put := func(text string) {
		t.Helper()
		if err := writer.UpsertNote(&note.Note{ID: 123, Body: text, Meta: note.Metadata{Title: text}}); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := func(format string) *Store {
		t.Helper()
		s, err := OpenSearchSnapshot(writer.OpenedPath(), format)
		if err != nil {
			t.Fatal(err)
		}
		if s != nil {
			t.Cleanup(func() { s.Close() })
		}
		return s
	}
	if snapshot("") != nil {
		t.Fatal("schema alone must not count as published")
	}
	put("検索ノート")
	if err := writer.SetIndexedLinkFormat("id-v1"); err != nil {
		t.Fatal(err)
	}
	if snapshot("") != nil {
		t.Fatal("wrong link format must not be used")
	}
	old := snapshot("id-v1")
	if old == nil {
		t.Fatal("expected published index")
	}
	if err := old.SetReadState(ReadState{Partial: true}); err == nil {
		t.Fatal("snapshot permits writes")
	}
	put("設定ガイド")
	if err := writer.SetReadState(ReadState{Partial: true}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"検索", "検索ノート"} {
		hits, err := old.SearchBodyFTS(SearchQuery{Text: q}, 5)
		if err != nil || len(hits) != 1 || hits[0].Title != "検索ノート" {
			t.Fatalf("mixed FTS generations: %+v %v", hits, err)
		}
	}
	if hits, err := old.ScanCachedLiteral(SearchQuery{Text: "検"}, 1); err != nil || len(hits) != 1 || hits[0].Title != "検索ノート" {
		t.Fatalf("mixed literal search generations: %+v %v", hits, err)
	}
	if hits, err := old.SearchScoped(SearchQuery{Text: "検索"}, 1, SearchTitle); err != nil || len(hits) != 1 {
		t.Fatalf("mixed titles: %+v %v", hits, err)
	}
	if results, err := old.SearchByID(123, SearchQuery{}); err != nil || len(results) != 1 || results[0].Title != "検索ノート" {
		t.Fatalf("mixed paths: %+v %v", results, err)
	}
	if body, err := old.CachedBody(123); err != nil || body != "検索ノート" {
		t.Fatalf("mixed snippet: %q %v", body, err)
	}
	if state, err := old.ReadState(); err != nil || state.Partial {
		t.Fatalf("mixed verification state: %+v %v", state, err)
	}
	next := snapshot("id-v1")
	if next == nil {
		t.Fatal("missing refreshed snapshot")
	}
	if body, err := next.CachedBody(123); err != nil || body != "設定ガイド" {
		t.Fatalf("old snippet: %q %v", body, err)
	}
	if hits, err := next.ScanCachedLiteral(SearchQuery{Text: "検"}, 1); err != nil || len(hits) != 0 {
		t.Fatalf("old literal search results: %+v %v", hits, err)
	}
	if state, err := next.ReadState(); err != nil || !state.Partial {
		t.Fatalf("old verification state: %+v %v", state, err)
	}
}

func TestCachedBodyScanOrderAndLimit(t *testing.T) {
	s := newTestStore(t)
	for _, n := range []*note.Note{
		{ID: 1, Mtime: 15, Body: "x"},
		{ID: 2, Mtime: 14, Body: "no"},
		{ID: 3, Mtime: 14, Body: "x"},
		{ID: 4, Mtime: 15, Body: "x", Meta: note.Metadata{Title: "First", Tags: []string{"tag"}}},
	} {
		if err := s.UpsertNote(n); err != nil {
			t.Fatal(err)
		}
	}
	seen := 0
	hits, err := s.ScanCachedBodies(SearchQuery{}, 2, func(body string) bool { seen++; return body == "x" })
	if err != nil || seen != 2 || len(hits) != 2 || hits[0].NoteID != 4 || hits[1].NoteID != 1 || len(hits[0].Tags) != 1 {
		t.Fatalf("scan results %+v seen=%v err=%v", hits, seen, err)
	}
}
