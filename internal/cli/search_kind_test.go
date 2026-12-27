package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchKindBeforeLimit(t *testing.T) {
	vault := canonicalTestPath(t, t.TempDir())
	const body = "common 検索語 #topic"
	page := linkDocument(t, vault, "page", "1", "Common page", body)
	record := linkDocument(t, vault, "record", "2", "Common", body)
	journal := linkDocument(t, vault, "journal", "20261227", "Common journal", body)
	run := func(args ...string) map[string]any {
		t.Helper()
		out, code := runIn(t, vault, append([]string{"search"}, args...)...)
		if code != 0 {
			t.Fatalf("search %v: %v", args, out)
		}
		return out
	}
	run("--refresh-only")
	for _, tc := range []struct{ scope, query string }{
		{"title", "common"}, {"title", "#topic"}, {"title", "#topic common"},
		{"body", "検"}, {"body", " 検 "}, {"body", "C"}, {"body", "検 common"},
		{"body", "検索"}, {"body", "検索語"}, {"all", "common"},
	} {
		args := []string{"--scope", tc.scope, "--query", tc.query, "--cached"}
		if out := run(args...); len(out["results"].([]any)) != 3 {
			t.Fatalf("unfiltered %v: %v", tc, out)
		}
		for kind, path := range map[string]string{"page": page, "record": record, "journal": journal} {
			out := run(append(args, "--kind", kind, "--limit", "1")...)
			rows := out["results"].([]any)
			if len(rows) != 1 || rows[0].(map[string]any)["path"] != path || out["truncated"] != nil {
				t.Fatalf("%v %s: %v", tc, kind, out)
			}
			if tc.scope == "body" && rows[0].(map[string]any)["snippet"] != body {
				t.Fatalf("missing %s snippet: %v", kind, out)
			}
		}
	}
	for _, scope := range []string{"path", "all"} {
		out := run("--scope", scope, "--query", "2.md", "--kind", "page")
		if len(out["results"].([]any)) != 0 {
			t.Fatalf("record found by filename in %s: %v", scope, out)
		}
	}
	if out, code := runIn(t, vault, "search", "--cached", "--kind", "unknown", "--query", "common"); code == 0 || out["error"] == nil {
		t.Fatalf("invalid kind accepted: %v", out)
	}
}

func TestSearchKindAcrossVaultsAndMoves(t *testing.T) {
	home, legacy, cache := canonicalTestPath(t, t.TempDir()), canonicalTestPath(t, t.TempDir()), t.TempDir()
	registry := map[string]string{"home": home, "old": legacy}
	local := linkDocument(t, home, "record", "1", "Common", "common")
	old := linkDocument(t, legacy, "note", "1", "Common page", "common")
	run := func(args ...string) map[string]any {
		t.Helper()
		out, code := runWithRegistryCache(t, cache, home, registry, append([]string{"search"}, args...)...)
		if code != 0 {
			t.Fatalf("search %v: %v", args, out)
		}
		return out
	}
	run("--refresh-only")
	for _, scope := range []string{"title", "body", "all", "path"} {
		q := "common"
		if scope == "path" {
			q = "1.md"
		}
		for kind, path := range map[string]string{"page": old, "record": local} {
			out := run("--cached", "--scope", scope, "--query", q, "--kind", kind, "--limit", "1")
			rows := out["results"].([]any)
			if len(rows) != 1 || rows[0].(map[string]any)["path"] != path || out["truncated"] != nil {
				t.Fatalf("federated %s %s: %v", scope, kind, out)
			}
		}
	}
	if err := os.Mkdir(filepath.Join(home, "page"), 0700); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(home, "page", "1.md")
	if err := os.Rename(local, moved); err != nil {
		t.Fatal(err)
	}
	// A provisional match must not follow a file across kinds on disk.
	for _, scope := range []string{"title", "body"} {
		out := run("--cached", "--scope", scope, "--kind", "record", "--query", "common")
		rows := out["results"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["path"] != local {
			t.Fatalf("mixed snapshot with newly moved path in %s: %v", scope, out)
		}
	}
	out := run("--scope", "title", "--kind", "page", "--query", "common", "--limit", "1")
	rows := out["results"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["path"] != moved || out["truncated"] != true {
		t.Fatalf("moved page missing: %v", out)
	}
	if out := run("--cached", "--kind", "record", "--query", "common"); len(out["results"].([]any)) != 0 {
		t.Fatalf("obsolete record after refresh: %v", out)
	}
}
