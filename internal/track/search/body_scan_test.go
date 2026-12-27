package search

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

func openScanStore(t testing.TB, notes []note.Note) (*config.Config, *store.Store) {
	t.Helper()
	cfg := &config.Config{VaultDir: t.TempDir(), DBPath: filepath.Join(t.TempDir(), "index.sqlite")}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Atomic(func(tx *store.Store) error {
		for i := range notes {
			if err := tx.UpsertNote(&notes[i]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return cfg, s
}

func TestLiteralBodyRune(t *testing.T) {
	for _, query := range []string{"京", "は", "ン", "𠮷", "😺", "%", "_"} {
		if got := literalBodyRune(store.BodyGroups(query)); got != query {
			t.Errorf("expected a literal scan for %q", query)
		}
	}
	for _, query := range []string{"", "東京", "Ａ", "i", "İ", "ſ", "京 OR 都", "京 都", "\xff", "�"} {
		if got := literalBodyRune(store.BodyGroups(query)); got != "" {
			t.Errorf("unsafe literal scan for %q", query)
		}
	}
	// Neither side of a nontrivial lowercase mapping may use literal matching.
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if lower := unicode.ToLower(r); lower != r {
			for _, side := range []rune{r, lower} {
				if literalBodyRune([][]string{{string(side)}}) != "" {
					t.Fatalf("case mapping %U → %U admitted %U", r, lower, side)
				}
			}
		}
	}
}

func TestSingleRuneBodyPages(t *testing.T) {
	cfg, s := openScanStore(t, []note.Note{
		{ID: 1, Mtime: 30, Body: "前の行\n 東京の旅 😺ひとり \n", Meta: note.Metadata{Title: "Trip", Tags: []string{"tag"}}},
		{ID: 2, Mtime: 40, Body: "not this one"},
		{ID: 3, Mtime: 30, Body: "東京 𠮷 Ä İ % _", Kind: "journal"},
		{ID: 4, Mtime: 10, Body: "東京の記録 Ａ 😺\n次の行"},
	})
	for _, query := range []string{"京", "ひ", "𠮷", "😺", "%", "_", "ä", "i", "ａ", "京 OR Ä", "旅 ひ", "鷲"} {
		t.Run(query, func(t *testing.T) {
			groups := store.BodyGroups(query)
			expected, err := s.ScanCachedBodies(store.SearchQuery{Text: query}, 100, func(body string) bool { return bodyMatchesAnyGroup(body, groups) })
			if err != nil {
				t.Fatal(err)
			}
			for i := range expected {
				r := &expected[i]
				r.Path = cfg.PathForKind(r.FileKind, r.NoteID)
				body, err := s.CachedBody(r.NoteID)
				if err != nil {
					t.Fatal(err)
				}
				r.Line, r.Snippet = bodyLineMatchGroups(body, groups)
			}
			mark(expected, MatchBody)
			for _, limit := range []int{1, 2, 4} {
				got, err := Scoped(cfg, s, store.SearchQuery{Text: query}, limit, store.SearchBody)
				if err != nil {
					t.Fatal(err)
				}
				want := page(expected, limit)
				if got.Truncated != want.Truncated || len(got.Results) != len(want.Results) {
					t.Fatalf("page %d: %+v want %+v", limit, got, want)
				}
				for i, r := range got.Results {
					if !reflect.DeepEqual(r, want.Results[i]) {
						t.Fatalf("page %d row %d: %+v want %+v", limit, i, r, want.Results[i])
					}
				}
			}
		})
	}
}

func BenchmarkSingleRuneBody(b *testing.B) {
	docs := make([]note.Note, 1024)
	text := strings.Repeat("Track のメモを Neovim で開いて Go と SQLite のログを確認しました。\n", 24)
	for i := range docs {
		id := int64(i + 1)
		docs[i] = note.Note{ID: id, Mtime: id, Body: text}
		if i%17 == 0 {
			docs[i].Body += "航海日誌\n"
		}
	}
	cfg, s := openScanStore(b, docs)
	for _, tc := range []struct {
		query string
		want  int
	}{{"航", 20}, {"鷲", 0}, {"m", 20}} {
		b.Run(tc.query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				p, err := Scoped(cfg, s, store.SearchQuery{Text: tc.query}, 20, store.SearchBody)
				if err != nil || len(p.Results) != tc.want {
					b.Fatalf("got %d hits: %v", len(p.Results), err)
				}
			}
		})
	}
}
