package index

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

func setup(t *testing.T) (*config.Config, *store.Store) {
	t.Helper()
	vault := t.TempDir()
	cfg := &config.Config{
		VaultDir:          vault,
		DBPath:            filepath.Join(vault, ".track", "index.db"),
		Extensions:        []string{".md"},
		DateFormat:        "2006-01-02",
		JournalDateFormat: "20060102",
	}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return cfg, s
}

func writeNote(t *testing.T, cfg *config.Config, id int64, body string, meta note.Metadata) {
	t.Helper()
	path := cfg.NotePath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create note dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body+"\n"), 0o644); err != nil {
		t.Fatalf("write note %d: %v", id, err)
	}
	if err := note.WriteMetadata(cfg.MetadataPath(id), meta); err != nil {
		t.Fatalf("write metadata %d: %v", id, err)
	}
}

func TestFullIndexesAndLinks(t *testing.T) {
	cfg, s := setup(t)
	// Note 1 is titled "リンク".
	// Note 2's body references リンク → link 2->1.
	writeNote(t, cfg, 1, "# リンク\n\nthe target note", note.Metadata{Title: "リンク"})
	writeNote(t, cfg, 2, "本文で [[リンク]] を参照する", note.Metadata{Title: "ノート2"})

	ix := New(cfg, s)
	rep, err := ix.Full()
	if err != nil {
		t.Fatalf("full: %v", err)
	}
	if rep.Indexed != 2 {
		t.Fatalf("indexed = %d, want 2", rep.Indexed)
	}
	if rep.Links != 1 {
		t.Fatalf("links = %d, want 1", rep.Links)
	}

	back, err := s.Backlinks(1)
	if err != nil {
		t.Fatalf("backlinks: %v", err)
	}
	if len(back) != 1 || back[0].NoteID != 2 {
		t.Fatalf("expected note 2 to backlink note 1, got %+v", back)
	}
}

func TestFullIndexesOnlyNoteAndJournalDirs(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "# Note", note.Metadata{Title: "Note"})
	if err := os.MkdirAll(cfg.JournalDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.JournalPath("20260606"), []byte("# Journal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := note.WriteMetadata(cfg.MetadataPath(20260606), note.Metadata{Title: "Journal"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.TemplateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.TemplatePath(2), []byte("# Template\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.VaultDir, "3.md"), []byte("# Root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.NoteDir(), "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.NoteDir(), "nested", "4.md"), []byte("# Nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := New(cfg, s).Full()
	if err != nil {
		t.Fatalf("full: %v", err)
	}
	if rep.Indexed != 2 {
		t.Fatalf("indexed = %d, want note and journal only", rep.Indexed)
	}
	notes, err := s.AllNotes()
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 || notes[0].FileKind != config.KindNote || notes[1].FileKind != config.KindJournal {
		t.Fatalf("unexpected indexed files: %+v", notes)
	}
}

func TestMissingFilesRetainedUntilExplicitReconciliation(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "[[B]]", note.Metadata{Title: "A"})
	writeNote(t, cfg, 2, "[[A]]", note.Metadata{Title: "B"})
	ix := New(cfg, s)
	if _, err := ix.Full(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cfg.NotePath(2)); err != nil {
		t.Fatal(err)
	}
	rep, err := ix.Full()
	if err != nil || rep.Deleted != 0 || rep.ReadState == nil || !rep.ReadState.CacheUsed {
		t.Fatalf("missing data not retained: %+v %v", rep, err)
	}
	back, err := s.Backlinks(2)
	if err != nil || len(back) != 1 || back[0].NoteID != 1 {
		t.Fatalf("lost inbound links: %+v %v", back, err)
	}
	back, err = s.Backlinks(1)
	if err != nil || len(back) != 1 || back[0].NoteID != 2 {
		t.Fatalf("lost outgoing links: %+v %v", back, err)
	}
	if _, err := ix.FullStrict(); err == nil {
		t.Fatal("partial state authorized a strict operation")
	}
	rep, err = ix.ReconcileMissing()
	if err != nil || rep.Deleted != 1 {
		t.Fatalf("explicit cleanup: %+v %v", rep, err)
	}
	if _, found, err := s.ResolveTerm("B"); err != nil || found {
		t.Fatalf("confirmed deletion not removed: %v %v", found, err)
	}
	if _, err := os.Stat(cfg.MetadataPath(2)); err != nil {
		t.Fatal("cleanup touched authoritative metadata", err)
	}
}

func TestMissingDirectoryRetainsEvenOneCachedRow(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "body", note.Metadata{Title: "A"})
	ix := New(cfg, s)
	if _, err := ix.Full(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(cfg.NoteDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := ix.RefreshIfStale(); err != nil {
		t.Fatal(err)
	}
	state, err := s.ReadState()
	if err != nil || !state.Partial || !state.CacheUsed {
		t.Fatalf("missing partial status %+v %v", state, err)
	}
	if _, err := ix.ReconcileMissing(); err == nil {
		t.Fatal("pruned unavailable directory")
	}
	rows, err := s.AllNotes()
	if err != nil || len(rows) != 1 {
		t.Fatalf("lost cache: %+v %v", rows, err)
	}
}

func TestOneUpdatesOutgoingLinks(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "# Go", note.Metadata{Title: "Go"})
	writeNote(t, cfg, 2, "placeholder", note.Metadata{Title: "Two"})
	ix := New(cfg, s)
	if _, err := ix.Full(); err != nil {
		t.Fatal(err)
	}

	// Rewrite note 2 to reference Go, then index just that file.
	writeNote(t, cfg, 2, "now mentions [[Go]] here", note.Metadata{Title: "Two"})
	if err := ix.One(cfg.NotePath(2)); err != nil {
		t.Fatalf("one: %v", err)
	}
	back, _ := s.Backlinks(1)
	if len(back) != 1 || back[0].NoteID != 2 {
		t.Fatalf("expected 2->1 link after One, got %+v", back)
	}
}

func TestRefreshIfStale(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1000, "first", note.Metadata{Title: "First"})
	original := time.Unix(1720000000, 0)
	setMtime(t, cfg.NotePath(1000), original)
	ix := New(cfg, s)
	if _, err := ix.Full(); err != nil {
		t.Fatalf("full: %v", err)
	}

	// In sync: no reindex, no work.
	if changed, err := ix.RefreshIfStale(); err != nil || changed {
		t.Fatalf("RefreshIfStale on unchanged vault = %v, %v; want false, nil", changed, err)
	}

	// A note written by another process (present on disk, not yet indexed) is picked up.
	writeNote(t, cfg, 2000, "本文 [[First]]", note.Metadata{Title: "Second"})
	if changed, err := ix.RefreshIfStale(); err != nil || !changed {
		t.Fatalf("RefreshIfStale after add = %v, %v; want true, nil", changed, err)
	}
	if _, found, err := s.ResolveTerm("Second"); err != nil || !found {
		t.Fatalf("added note not indexed: found=%v err=%v", found, err)
	}

	// An external edit (new mtime) triggers a reindex.
	path := cfg.NotePath(1000)
	setFileAt(t, path, "edited\n", original.Add(2*time.Second))
	if changed, err := ix.RefreshIfStale(); err != nil || !changed {
		t.Fatalf("RefreshIfStale after edit = %v, %v; want true, nil", changed, err)
	}

	// A deletion is reconciled.
	if err := os.Remove(cfg.NotePath(2000)); err != nil {
		t.Fatal(err)
	}
	if changed, err := ix.RefreshIfStale(); err != nil || !changed {
		t.Fatalf("RefreshIfStale after delete = %v, %v; want true, nil", changed, err)
	}
	if _, found, _ := s.ResolveTerm("Second"); !found {
		t.Fatal("unconfirmed missing note was deleted")
	}
	if _, err := ix.ReconcileMissing(); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := s.ResolveTerm("Second"); found {
		t.Fatal("confirmed deleted note still indexed")
	}
}

func TestOneEnsuresDayJournal(t *testing.T) {
	cfg, s := setup(t)
	ix := New(cfg, s)
	writeNote(t, cfg, 1, "body", note.Metadata{Title: "Work"})
	written := time.Date(2026, 6, 18, 12, 0, 0, 0, time.Local)
	setMtime(t, cfg.NotePath(1), written)
	if err := ix.One(cfg.NotePath(1)); err != nil {
		t.Fatalf("one: %v", err)
	}

	// Indexing a note ensures that day's journal exists and is itself indexed (without recursing).
	journalDay := written.Format(cfg.JournalDateFormat)
	if _, err := os.Stat(cfg.JournalPath(journalDay)); err != nil {
		t.Fatalf("the note's journal should be auto-created: %v", err)
	}
	ref, found, err := s.ResolveTerm(journalDay)
	if err != nil || !found {
		t.Fatalf("auto-created journal should be indexed: found=%v err=%v", found, err)
	}
	if ref.FileKind != "journal" {
		t.Fatalf("auto-created note should be a journal, got %q", ref.FileKind)
	}

	// The journal is excluded from note_days, so it never appears as activity.
	notes, err := s.NotesOnDay(written.Format(cfg.DateFormat))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.FileKind == "journal" {
			t.Fatalf("journal must not appear in note_days: %+v", n)
		}
	}
}

func TestActivityDaysRecorded(t *testing.T) {
	cfg, s := setup(t)
	ix := New(cfg, s)

	// One records the file's local modification day, even if indexing happens later.
	writeNote(t, cfg, 1, "body", note.Metadata{Title: "One"})
	written := time.Date(2026, 6, 18, 12, 0, 0, 0, time.Local)
	setMtime(t, cfg.NotePath(1), written)
	if err := ix.One(cfg.NotePath(1)); err != nil {
		t.Fatalf("one: %v", err)
	}
	firstDay := written.Format(cfg.DateFormat)
	meta, _, err := note.ReadMetadata(cfg.MetadataPath(1))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(meta.Days, firstDay) {
		t.Fatalf("One should record %q, got %v", firstDay, meta.Days)
	}

	// The editor/external-edit path (RefreshIfStale) stamps the file's mtime day.
	path := cfg.NotePath(1)
	editDay := written.AddDate(0, 0, 1)
	setFileAt(t, path, "edited\n", editDay)
	if changed, err := ix.RefreshIfStale(); err != nil || !changed {
		t.Fatalf("RefreshIfStale after edit = %v, %v; want true, nil", changed, err)
	}
	want := editDay.Format(cfg.DateFormat)
	meta, _, err = note.ReadMetadata(cfg.MetadataPath(1))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(meta.Days, want) {
		t.Fatalf("RefreshIfStale should record edit day %q, got %v", want, meta.Days)
	}

	// The index exposes the note on that day for agenda lookups.
	notes, err := s.NotesOnDay(want)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].NoteID != 1 {
		t.Fatalf("NotesOnDay(%q) = %+v, want note 1", want, notes)
	}
}

func TestRefreshIfStaleDetectsSidecarOnlyChange(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1, "body", note.Metadata{Title: "One"})
	original := time.Unix(1720000000, 0)
	setMtime(t, cfg.MetadataPath(1), original)
	ix := New(cfg, s)
	if _, err := ix.Full(); err != nil {
		t.Fatal(err)
	}
	if stale, err := ix.RefreshIfStale(); err != nil || stale {
		t.Fatalf("fresh index should not refresh, stale=%v err=%v", stale, err)
	}

	// A sidecar-only edit (synced tag change) never moves the body mtime; it must still be detected.
	if err := note.WriteMetadata(cfg.MetadataPath(1), note.Metadata{Title: "One", Tags: []string{"synced"}}); err != nil {
		t.Fatal(err)
	}
	setMtime(t, cfg.MetadataPath(1), original.Add(2*time.Second))
	stale, err := ix.RefreshIfStale()
	if err != nil || !stale {
		t.Fatalf("sidecar change should trigger a refresh, stale=%v err=%v", stale, err)
	}
	refs, err := s.SearchRefs()
	if err != nil || len(refs) != 1 || len(refs[0].Tags) != 1 || refs[0].Tags[0] != "synced" {
		t.Fatalf("refreshed index should carry the synced tag, got %+v err=%v", refs, err)
	}

	// An orphan sidecar (its note file gone; reads never move it) must not re-trigger refreshes.
	if err := note.WriteMetadata(cfg.MetadataPath(99), note.Metadata{Title: "Orphan"}); err != nil {
		t.Fatal(err)
	}
	if stale, err := ix.RefreshIfStale(); err != nil || stale {
		t.Fatalf("orphan sidecar must not trigger a refresh, stale=%v err=%v", stale, err)
	}
}

func TestFullIndexesCrossVaultRefs(t *testing.T) {
	cfg, s := setup(t)
	cfg.Vaults = map[string]string{"work": "/elsewhere/work"}
	// A local note titled "Local", a qualified ref to work, and an unregistered colon title.
	writeNote(t, cfg, 1, "see [[Local]] and [[work:Remote note]] and [[nobody:Nope]]", note.Metadata{Title: "Source"})
	writeNote(t, cfg, 2, "target", note.Metadata{Title: "Local"})

	ix := New(cfg, s)
	rep, err := ix.Full()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Links != 1 {
		t.Fatalf("local links = %d, want 1 (qualified and unregistered refs are not local edges)", rep.Links)
	}
	ext, err := s.ExtBacklinks([]string{"work"}, "Remote note")
	if err != nil || len(ext) != 1 || ext[0].NoteID != 1 {
		t.Fatalf("expected note 1 to carry an ext edge to work:Remote note, got %+v err=%v", ext, err)
	}
	// The unregistered prefix is a plain (unresolved) local title: no ext edge under any name.
	if ext, _ := s.ExtBacklinks([]string{"nobody"}, "Nope"); len(ext) != 0 {
		t.Fatalf("unregistered prefix must not produce ext edges, got %+v", ext)
	}
}

// A vault is reachable by its own registered name, so a note may write [[self:Title]] for a note
// next to it. That is an ordinary local link — an ext edge there would be invisible to backlinks
// and the graph.
func TestFullTreatsTheVaultsOwnNameAsALocalLink(t *testing.T) {
	cfg, s := setup(t)
	cfg.Vaults = map[string]string{"personal": cfg.VaultDir, "work": "/elsewhere/work"}
	cfg.VaultName = "personal"
	writeNote(t, cfg, 1, "see [[personal:Local]]", note.Metadata{Title: "Source"})
	writeNote(t, cfg, 2, "target", note.Metadata{Title: "Local"})

	ix := New(cfg, s)
	rep, err := ix.Full()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Links != 1 {
		t.Fatalf("self-qualified ref should be a local edge, links = %d, want 1", rep.Links)
	}
	backs, err := s.Backlinks(2)
	if err != nil || len(backs) != 1 || backs[0].NoteID != 1 {
		t.Fatalf("the local note must have note 1 as a backlink, got %+v err=%v", backs, err)
	}
	if ext, _ := s.ExtBacklinks([]string{"personal"}, "Local"); len(ext) != 0 {
		t.Fatalf("the vault's own name must not produce ext edges, got %+v", ext)
	}
}

func TestRetiredMetadataSurvivesEditAndReindex(t *testing.T) {
	cfg, s := setup(t)
	writeNote(t, cfg, 1000, "Saved note", note.Metadata{Title: "Before"})
	path := cfg.MetadataPath(1000)
	legacy := `version: 11
title: Before
seen_at: "2026-09-01T14:00:00+09:00"
read_at: "2026-09-01T14:02:00+09:00"
task_log:
  - {at: "2026-09-01T14:03:00+09:00", line: 1, from: TODO, to: DONE, text: private-task}
exec_log:
  - {at: "2026-09-01T14:04:00+09:00", id: private-attempt, note: 1000, status: completed}
`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	before, found, err := note.ReadMetadata(path)
	if err != nil || !found || len(before.Extra) != 4 {
		t.Fatalf("reading legacy fields: %+v, found=%v, err=%v", before, found, err)
	}
	edited := before
	edited.Title = "Updated"
	if err := note.WriteMetadataAtomic(path, before, edited); err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, s).FullStrict(); err != nil {
		t.Fatal(err)
	}
	after, found, err := note.ReadMetadata(path)
	if err != nil || !found || after.Title != edited.Title || after.Version != 11 || !reflect.DeepEqual(after.Extra, before.Extra) {
		t.Fatalf("unexpected sidecar after indexing: %+v, found=%v, err=%v", after, found, err)
	}
	hits, err := s.Search("Updated", 1)
	if err != nil || len(hits) != 1 || hits[0].NoteID != 1000 {
		t.Fatalf("search: %+v, err=%v", hits, err)
	}
	payload, err := json.Marshal(hits)
	if err != nil {
		t.Fatal(err)
	}
	for key := range before.Extra {
		if bytes.Contains(payload, []byte(key)) {
			t.Errorf("search disclosed %s: %s", key, payload)
		}
	}
}

func TestMarkdownPathsRespectPhysicalLayout(t *testing.T) {
	cfg, s := setup(t)
	cfg.SplitDocuments = true
	writeNote(t, cfg, 1, "target", note.Metadata{Title: "Target"})
	if err := os.MkdirAll(cfg.RecordDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(cfg.NotePath(1), cfg.RecordPath(1)); err != nil {
		t.Fatal(err)
	}
	writeNote(t, cfg, 2, "[first](../record/1.md#part) [same](../record/1.md)", note.Metadata{Title: "Source"})
	writeNote(t, cfg, 3, "[wrong](1.md) ![asset](../record/1.md) [file](../assets/1.md)", note.Metadata{Title: "Other"})
	ix := New(cfg, s)
	report, err := ix.Full()
	if err != nil || report.Links != 1 {
		t.Fatalf("report %+v %v", report, err)
	}
	back, err := s.Backlinks(1)
	if err != nil || len(back) != 1 || back[0].NoteID != 2 {
		t.Fatalf("backlinks %+v %v", back, err)
	}
	writeNote(t, cfg, 2, "[gone](../page/1.md)", note.Metadata{Title: "Source"})
	if err := ix.One(cfg.NotePath(2)); err != nil {
		t.Fatal(err)
	}
	if back, err = s.Backlinks(1); err != nil || len(back) != 0 {
		t.Fatalf("stale backlink %+v %v", back, err)
	}
}
