package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRmMovesNoteToTrashAndReindexes(t *testing.T) {
	vault := t.TempDir()

	if _, code := runIn(t, vault, "new", "--title", "捨てるノート", "--id", "1000"); code != 0 {
		t.Fatal("new failed")
	}

	removed, code := runIn(t, vault, "rm", "--title", "捨てるノート")
	if code != 0 {
		t.Fatalf("rm failed: %v", removed)
	}
	if removed["id"].(float64) != 1000 {
		t.Fatalf("unexpected id: %v", removed["id"])
	}
	trash := removed["trash"].(string)
	if _, err := os.Stat(trash); err != nil {
		t.Fatalf("trashed file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vault, "note", "1000.md")); !os.IsNotExist(err) {
		t.Fatal("note file should be gone from the vault")
	}
	entries, err := os.ReadDir(filepath.Join(vault, ".track", "trash"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("trash should hold the note and its sidecar, got %v (err %v)", entries, err)
	}

	resolved, code := runIn(t, vault, "resolve", "--term", "捨てるノート")
	if code != 0 {
		t.Fatalf("resolve failed: %v", resolved)
	}
	if resolved["found"] != false {
		t.Fatalf("removed note should not resolve: %v", resolved)
	}
}
