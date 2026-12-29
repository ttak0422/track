package cli

import (
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// titles pulls the "title" field out of a notes/results listing for easy assertions.
func titles(list []any) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.(map[string]any)["title"].(string))
	}
	return out
}

func TestNotesUntaggedAndTagWritePath(t *testing.T) {
	vault := t.TempDir()
	if _, code := runIn(t, vault, "new", "--title", "Tagged", "--tag", "topic"); code != 0 {
		t.Fatalf("create tagged note failed")
	}
	if _, code := runIn(t, vault, "new", "--title", "Bare"); code != 0 {
		t.Fatalf("create bare note failed")
	}

	// The plain listing carries every real note (journals excluded), newest first.
	all, code := runIn(t, vault, "notes")
	if code != 0 {
		t.Fatalf("notes failed: %v", all)
	}
	if got := titles(all["notes"].([]any)); len(got) != 2 {
		t.Fatalf("expected both notes, got %v", got)
	}

	// --untagged pulls exactly the note that still needs tags.
	untagged, code := runIn(t, vault, "notes", "--untagged")
	if code != 0 {
		t.Fatalf("notes --untagged failed: %v", untagged)
	}
	if got := titles(untagged["notes"].([]any)); len(got) != 1 || got[0] != "Bare" {
		t.Fatalf("expected only Bare untagged, got %v", got)
	}

	// The write path: append merges a tag into the existing note, so it drops off the untagged list.
	if _, code := runIn(t, vault, "append", "--title", "Bare", "--tag", "topic"); code != 0 {
		t.Fatalf("append --tag failed")
	}
	after, code := runIn(t, vault, "notes", "--untagged")
	if code != 0 {
		t.Fatalf("notes --untagged (after) failed: %v", after)
	}
	if got := after["notes"].([]any); len(got) != 0 {
		t.Fatalf("expected no untagged notes after tagging, got %v", titles(got))
	}
}

func TestNotesCreationAndExplicitIDOrder(t *testing.T) {
	vault := t.TempDir()
	run := func(args ...string) map[string]any {
		t.Helper()
		out, code := runIn(t, vault, args...)
		if code != 0 {
			t.Fatalf("%v: %v", args, out)
		}
		return out
	}
	check := func(want []string, args ...string) []any {
		t.Helper()
		rows := run(append([]string{"notes"}, args...)...)["notes"].([]any)
		if got := titles(rows); !slices.Equal(got, want) {
			t.Fatalf("notes %v = %v, want %v", args, got, want)
		}
		return rows
	}
	run("init")
	check(nil, "--sort", "created")
	old := run("new", "--id", "100", "--title", "Older")
	record := run("new", "--id", "300", "--kind", "record", "--title", "Newest", "--tag", "fresh")
	run("new", "--id", "200", "--title", "Middle")
	journal := run("journal")
	day := strconv.FormatInt(int64(journal["id"].(float64)), 10)
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(old["path"].(string), later, later); err != nil {
		t.Fatal(err)
	}
	check([]string{"Older"}, "--limit", "1")
	check([]string{"Newest", "Middle", "Older"}, "--sort", "created")
	rows := check([]string{"Newest"}, "--sort", "created", "--limit", "1")
	if rows[0].(map[string]any)["path"] != record["path"] {
		t.Fatalf("wrong record path: %v", rows)
	}
	check([]string{"Middle"}, "--sort", "created", "--untagged", "--limit", "1")

	run("rename", "--id", "100", "--to", "Renamed")
	run("rm", "--id", "200")
	rows = check([]string{"Renamed", day, "Newest"}, "--id", "100,200,"+day, "--id", "100,300")
	if rows[1].(map[string]any)["path"] != journal["path"] {
		t.Fatalf("wrong journal path: %v", rows)
	}
	check(nil, "--id", "200")
	for _, args := range [][]string{{"--sort", "typo"}, {"--id", ""}, {"--id", "xyz"}, {"--id", "300", "--sort", "created"}} {
		if out, code := runIn(t, vault, append([]string{"notes"}, args...)...); code == 0 || out["error"] == nil {
			t.Fatalf("accepted %v: %v", args, out)
		}
	}
}

func TestRefreshAllRunsPipeline(t *testing.T) {
	vault := t.TempDir()
	runIn(t, vault, "new", "--title", "One", "--id", "100")
	runIn(t, vault, "new", "--title", "Two", "--id", "200")

	run := func() map[string]any {
		out, code := runIn(t, vault, "refresh-all")
		if code != 0 {
			t.Fatalf("refresh-all failed: %v", out)
		}
		reindex := out["reindex"].(map[string]any)
		if reindex["indexed"].(float64) < 2 {
			t.Fatalf("expected at least 2 indexed notes, got %v", reindex["indexed"])
		}
		doc := out["doctor"].(map[string]any)
		if doc["ok"] != true {
			t.Fatalf("expected a clean doctor report, got %v", doc)
		}
		return out
	}

	// Idempotent: a second pass over the same vault yields the same clean result.
	run()
	run()
}
