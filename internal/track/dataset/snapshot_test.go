package dataset

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSnapshotReadsEachPathOnceWithOriginalMetadata(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sample.jsonl")
	write := func(value string, stamp time.Time) {
		t.Helper()
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	first := time.Unix(100000, 0)
	write(`{"value":1}`, first)
	var files Snapshot
	rows, info, err := files.ReadIn(dir, "./sample.jsonl")
	if err != nil || len(rows) != 1 || !info.ModTime().Equal(first) {
		t.Fatalf("first read: %v %v %v", rows, info, err)
	}
	next := first.Add(time.Hour)
	write(`{"value":2}`, next)
	again, stat, err := files.ReadIn(dir, "sample.jsonl")
	if err != nil || len(again) != 1 || &rows[0] != &again[0] || !stat.ModTime().Equal(first) {
		t.Fatalf("expected same decoded records and metadata: %v %v %v", again, stat, err)
	}
	fresh, stat, err := new(Snapshot).ReadIn(dir, "sample.jsonl")
	if err != nil || len(fresh) != 1 || !stat.ModTime().Equal(next) {
		t.Fatalf("fresh read: %v %v %v", fresh, stat, err)
	}
	if v, _ := fresh[0].Float("value"); v != 2 {
		t.Fatalf("fresh value = %v", v)
	}
}

func TestSnapshotRemembersOpenAndDecodeErrorsOnlyForThisOperation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.jsonl")
	var missing, malformed Snapshot
	if _, err := missing.ReadFile(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(path, []byte("{}\ninvalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := missing.ReadFile(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("changed open error: %v", err)
	}
	_, _, original := malformed.ReadIn(dir, "broken.jsonl")
	if original == nil || !strings.Contains(original.Error(), "line 2") {
		t.Fatalf("decode error: %v", original)
	}
	if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := malformed.ReadIn(dir, "./broken.jsonl"); err != original {
		t.Fatalf("lost original decode error: %v", err)
	}
	if _, _, err := new(Snapshot).ReadIn(dir, "broken.jsonl"); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotDoesNotShareAcrossRootsOrBypassConfinement(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	path := filepath.Join(left, "data.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var files Snapshot
	if _, err := files.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := files.ReadIn(left, "data.jsonl"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(right, "data.jsonl")); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{path, "../data.jsonl", "data.jsonl"} {
		if _, _, err := files.ReadIn(right, source); err == nil {
			t.Fatalf("accepted out-of-root path %q", source)
		}
	}
}
