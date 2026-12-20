package comments

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRevisionAndReplay(t *testing.T) {
	vault := t.TempDir()
	path := filepath.Join(vault, "sample.md")
	raw := []byte("同じ。同じ")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Select(raw, 1, len(raw)); err == nil {
		t.Fatal("split UTF-8 accepted")
	}
	p, err := Select(raw, 9, len(raw))
	if err != nil || p.Quote != "同じ" {
		t.Fatal(p, err)
	}
	create := Change{Operation: "one", Body: "Why?", Passage: &p}
	apply := func(req Change) File {
		t.Helper()
		file, err := Access(vault, path, 42, &req)
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	id := apply(create).Threads[0].ID
	reply := Change{ID: id, Body: "Answer", Revision: 1, Operation: "two"}
	apply(reply)
	c := apply(reply)
	if c.Revision != 2 || len(c.Threads[0].Messages) != 2 {
		t.Fatal("duplicated reply")
	}
	reply.Body = "Changed"
	if _, err := Access(vault, path, 42, &reply); !errors.Is(err, ErrConflict) {
		t.Fatal("reused key accepted")
	}
	selection, _ := Select(raw, 0, 6)
	c = apply(Change{Revision: 2, ID: id, Passage: &selection})
	if c.Threads[0].Passage.End != 6 || len(c.Threads[0].History) != 1 {
		t.Fatal(c)
	}
	if apply(create).Revision != 3 {
		t.Fatal("lost retry state")
	}
}
