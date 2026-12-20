package note

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ttak0422/track/internal/track/config"
)

func TestWriteReadMetadataRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".track", "notes", "1000.yaml")
	in := Metadata{
		Title:   "リンク",
		Tags:    []string{"zettel"},
		Created: "2026-05-24",
	}
	if err := WriteMetadata(path, in); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	got, found, err := ReadMetadata(path)
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if !found {
		t.Fatal("expected metadata to be found")
	}
	in.Version = CurrentMetadataVersion
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("metadata mismatch:\n got %+v\nwant %+v", got, in)
	}
}

func TestNewIDUsesSecondBucketWithSequence(t *testing.T) {
	vault := t.TempDir()
	cfg := &config.Config{VaultDir: vault, Extensions: []string{".md"}}
	now := time.Unix(1_800_000_000, 987_000_000)

	id, err := NewID(cfg, now)
	if err != nil {
		t.Fatalf("new id: %v", err)
	}
	if id != 1_800_000_000_000 {
		t.Fatalf("id = %d, want second bucket ending in 000", id)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.NotePath(id)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.NotePath(id), []byte("# Taken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	next, err := NewID(cfg, now)
	if err != nil {
		t.Fatalf("next id: %v", err)
	}
	if next != id+1 {
		t.Fatalf("next id = %d, want %d", next, id+1)
	}
}

func TestLegacyBlockResultsSurviveMetadataEdits(t *testing.T) {
	for _, version := range []string{"2", "12"} {
		path := filepath.Join(t.TempDir(), "metadata.yaml")
		raw := "version: " + version + "\ntitle: Before\nblocks:\n  hello:\n    language: lua\n    last_run:\n      stdout: '01'\n"
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		got, found, err := ReadMetadata(path)
		if err != nil || !found || got.Extra["blocks"] == nil {
			t.Fatalf("read old v%s sidecar: got=%+v found=%v err=%v", version, got, found, err)
		}
		got.Title = "After"
		if err := WriteMetadata(path, got); err != nil {
			t.Fatal(err)
		}
		reread, found, err := ReadMetadata(path)
		if err != nil || !found || !reflect.DeepEqual(got, reread) {
			t.Fatalf("v%s metadata after edit: got=%+v found=%v err=%v", version, reread, found, err)
		}
	}
}

func TestWriteReadMetadataV3DaysRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".track", "notes", "1000.yaml")
	in := Metadata{
		Title:   "Example",
		Created: "2026-06-20",
		Days:    []string{"2026-06-20", "2026-06-22"},
	}
	if err := WriteMetadata(path, in); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	got, found, err := ReadMetadata(path)
	if err != nil || !found {
		t.Fatalf("read metadata: found=%v err=%v", found, err)
	}
	if got.Version != MetadataVersionV3 {
		t.Fatalf("days should bump to version 3, got %d", got.Version)
	}
	in.Version = MetadataVersionV3
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("v3 metadata mismatch:\n got %+v\nwant %+v", got, in)
	}
}

func TestEnsureDay(t *testing.T) {
	meta := Metadata{Days: []string{"2026-06-20"}}

	meta, changed := EnsureDay(meta, "2026-06-22")
	if !changed {
		t.Fatal("inserting a new day should report a change")
	}
	if _, changed := EnsureDay(meta, "2026-06-22"); changed {
		t.Fatal("re-inserting an existing day should be a no-op")
	}
	// Inserting an earlier day keeps the list sorted.
	meta, _ = EnsureDay(meta, "2026-06-19")
	if want := []string{"2026-06-19", "2026-06-20", "2026-06-22"}; !reflect.DeepEqual(meta.Days, want) {
		t.Fatalf("days not sorted/deduped: got %v want %v", meta.Days, want)
	}
	if _, changed := EnsureDay(meta, ""); changed {
		t.Fatal("an empty day should be ignored")
	}
}

func TestReadMetadataAbsent(t *testing.T) {
	got, found, err := ReadMetadata(filepath.Join(t.TempDir(), ".track", "notes", "missing.yaml"))
	if err != nil {
		t.Fatalf("read absent metadata: %v", err)
	}
	if found {
		t.Fatal("did not expect metadata")
	}
	if !reflect.DeepEqual(got, Metadata{}) {
		t.Fatalf("expected zero metadata, got %+v", got)
	}
}

func TestReadMetadataRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".track", "notes", "1000.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("version: 999\ntitle: bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadMetadata(path); err == nil || !strings.Contains(err.Error(), "unsupported metadata version") {
		t.Fatalf("expected unsupported version error, got %v", err)
	}
}

func TestSplitLegacyFootmatter(t *testing.T) {
	raw := strings.Join([]string{
		"# Title",
		"",
		"本文の リンク について。",
		"",
		"<!--track",
		"title: リンク",
		"tags:",
		"    - zettel",
		"created: 2026-05-24",
		"-->",
		"",
	}, "\n")

	body, legacy, found := SplitLegacyFootmatter(raw)
	if !found {
		t.Fatal("expected legacy footmatter to be found")
	}
	if body != "# Title\n\n本文の リンク について。" {
		t.Fatalf("body mismatch: %q", body)
	}
	got, err := ParseLegacyMetadata(legacy)
	if err != nil {
		t.Fatalf("parse legacy metadata: %v", err)
	}
	want := Metadata{
		Version: CurrentMetadataVersion,
		Title:   "リンク",
		Tags:    []string{"zettel"},
		Created: "2026-05-24",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("metadata mismatch:\n got %+v\nwant %+v", got, want)
	}
}

func TestSplitLegacyFootmatterAbsent(t *testing.T) {
	raw := "# Just a body\n\nno metadata here\n"
	body, legacy, found := SplitLegacyFootmatter(raw)
	if found {
		t.Fatal("did not expect legacy footmatter")
	}
	if body != "# Just a body\n\nno metadata here" {
		t.Fatalf("body mismatch: %q", body)
	}
	if legacy != "" {
		t.Fatalf("expected empty legacy payload, got %q", legacy)
	}
}

func TestParseFileKeepsSidecarTitleIgnoringBodyH1(t *testing.T) {
	vault := t.TempDir()
	cfg := &config.Config{
		VaultDir:   vault,
		DBPath:     filepath.Join(vault, ".track", "index.db"),
		Extensions: []string{".md"},
		DateFormat: "2006-01-02",
	}
	path := cfg.NotePath(1000)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# Body\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteMetadata(cfg.MetadataPath(1000), Metadata{
		Title:   "sidecar",
		Tags:    []string{"tag"},
		Created: "2026-05-30",
	}); err != nil {
		t.Fatal(err)
	}

	n, err := ParseFile(path, cfg)
	if err != nil {
		t.Fatalf("parse file: %v", err)
	}
	if n.Meta.Title != "sidecar" {
		t.Fatalf("expected the sidecar title to stay authoritative, got %+v", n.Meta)
	}
	got, found, err := ReadMetadata(cfg.MetadataPath(1000))
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected the sidecar metadata to remain")
	}
	want := Metadata{
		Version: CurrentMetadataVersion,
		Title:   "sidecar",
		Tags:    []string{"tag"},
		Created: "2026-05-30",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sidecar metadata should be untouched by the body H1:\n got %+v\nwant %+v", got, want)
	}
}

func TestParseFileWithoutSidecarDerivesNoTitle(t *testing.T) {
	vault := t.TempDir()
	cfg := &config.Config{
		VaultDir:   vault,
		DBPath:     filepath.Join(vault, ".track", "index.db"),
		Extensions: []string{".md"},
		DateFormat: "2006-01-02",
	}
	path := cfg.NotePath(1000)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# Created From Body\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	n, err := ParseFile(path, cfg)
	if err != nil {
		t.Fatalf("parse file: %v", err)
	}
	if n.Meta.Title != "" {
		t.Fatalf("expected no title to be derived from the body H1, got %+v", n.Meta)
	}
	if _, found, err := ReadMetadata(cfg.MetadataPath(1000)); err != nil {
		t.Fatal(err)
	} else if found {
		t.Fatal("expected no sidecar to be created from the body title")
	}
}

func TestWriteReadMetadataFlagsBumpsVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".track", "notes", "1002.yaml")
	in := Metadata{Title: "Alpha", Flags: []string{"CONFIDENTIAL", "DEPRECATED"}}
	if err := WriteMetadata(path, in); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	got, found, err := ReadMetadata(path)
	if err != nil || !found {
		t.Fatalf("read metadata: found=%v err=%v", found, err)
	}
	if got.Version < MetadataVersionV10 {
		t.Fatalf("a flags sidecar is at least v%d, got %d", MetadataVersionV10, got.Version)
	}
	in.Version = MetadataVersionV10
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("flags metadata mismatch:\n got %+v\nwant %+v", got, in)
	}
}
