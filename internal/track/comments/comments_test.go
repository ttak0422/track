package comments

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepeatedContextSurvivesRepliesAndReattachment(t *testing.T) {
	vault := t.TempDir()
	path := filepath.Join(vault, "sample.md")
	raw := "採用する。\n採用する。\n決定は採用する。\n"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	start := len("採用する。\n")
	p, err := Select([]byte(raw), start, start+len("採用する"))
	if err != nil {
		t.Fatal(err)
	}
	apply := func(change Change) Thread {
		t.Helper()
		file, err := Access(vault, path, 7, &change)
		if err != nil {
			t.Fatal(err)
		}
		return file.Threads[0]
	}
	create := Change{Operation: "a", Body: "Why?", Passage: &p}
	thread := apply(create)
	if !thread.Passage.RepeatedContext || *thread.Passage.Start != start {
		t.Fatal(thread)
	}
	if apply(create).ID != thread.ID || p.RepeatedContext {
		t.Fatal("storing the evidence changed the request or its replay")
	}
	apply(Change{ID: thread.ID, Revision: 1, Body: "Reply"})
	later := strings.LastIndex(raw, "採用する")
	next, err := Select([]byte(raw), later, later+len("採用する"))
	if err != nil {
		t.Fatal(err)
	}
	moved := apply(Change{ID: thread.ID, Revision: 2, Passage: &next})
	if moved.Passage.RepeatedContext || len(moved.History) != 1 || !moved.History[0].RepeatedContext ||
		len(moved.Messages) != 2 || moved.Messages[1].Body != "Reply" {
		t.Fatal(moved)
	}
}

func TestOverlappingContextAndQuoteCheck(t *testing.T) {
	vault := t.TempDir()
	path := filepath.Join(vault, "sample.md")
	raw := []byte(strings.Repeat("a", 194))
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Select(raw, 96, 97)
	if err != nil {
		t.Fatal(err)
	}
	change := Change{Body: "Question", Passage: &p}
	p.Quote = "b"
	if _, err := Access(vault, path, 8, &change); !errors.Is(err, ErrInvalid) {
		t.Fatalf("mismatched quote accepted: %v", err)
	}
	p.Quote = "a"
	file, err := Access(vault, path, 8, &change)
	if err != nil || !file.Threads[0].Passage.RepeatedContext {
		t.Fatal(file, err)
	}
}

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
