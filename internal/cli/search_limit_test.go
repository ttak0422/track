package cli

import (
	"math"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

// Probe after composing all scopes: matching the title and the body of
// one note must not turn an exact-size response into a truncated one.
func TestSearchSignalsAdditionalMatches(t *testing.T) {
	vault := t.TempDir()
	for _, note := range []struct{ id, title, body string }{
		{"801", "subject 資料", "subject standalone 801 資料"},
		{"802", "memo", "subject other 資料"},
		{"803", "memo plus", "other"},
	} {
		if out, code := runIn(t, vault, "new", "--id", note.id, "--title", note.title, "--body", note.body); code != 0 {
			t.Fatal(out)
		}
	}
	for _, tc := range []struct {
		scope, query string
		count        int
	}{
		{"all", "subject", 2}, // a title repeated in the body and a distinct body hit
		{"title", "memo", 2},
		{"body", "other", 2},
		{"body", "ot", 2},
		{"all", "資料", 2},
		{"body", "資料", 2},
		{"all", "801", 1}, // body and path spell the same note
		{"all", "standalone", 1},
		{"body", "missing", 0},
	} {
		t.Run(tc.scope+"/"+tc.query, func(t *testing.T) {
			full, code := runIn(t, vault, "search", "--scope", tc.scope, "--query", tc.query)
			if code != 0 || len(full["results"].([]any)) != tc.count {
				t.Fatal(full)
			}
			for _, limit := range []int{1, 2, 0, -1, math.MaxInt} {
				out, code := runIn(t, vault, "search", "--scope", tc.scope, "--query", tc.query, "--limit", strconv.Itoa(limit))
				want := full["results"].([]any)
				more := limit > 0 && limit < len(want)
				if more {
					want = want[:limit]
				}
				_, hasFlag := out["truncated"]
				if code != 0 || !reflect.DeepEqual(out["results"], want) || hasFlag != more || (more && out["truncated"] != true) {
					t.Fatalf("limit %d: want %v, truncated %v, got %+v", limit, want, more, out)
				}
			}
		})
	}
}

func TestFederatedSearchSignalsAdditionalMatches(t *testing.T) {
	home, work, cache := t.TempDir(), t.TempDir(), t.TempDir()
	registry := map[string]string{"work": work, "offline": filepath.Join(t.TempDir(), "unmounted")}
	for _, vault := range []string{home, work} {
		title := "memo"
		if vault == home {
			title = "subject"
		}
		if out, code := runWithRegistryCache(t, cache, vault, nil, "new", "--id", "901", "--title", title, "--body", "subject common 資料"); code != 0 {
			t.Fatal(out)
		}
	}
	for _, query := range []string{"subject", "common", "資料", "901.md"} {
		args := []string{"search", "--query", query, "--limit"}
		full, code := runWithRegistryCache(t, cache, home, registry, append(args, "2")...)
		if code != 0 || len(full["results"].([]any)) != 2 || full["truncated"] == true {
			t.Fatalf("exact: %+v", full)
		}
		out, code := runWithRegistryCache(t, cache, home, registry, append(args, "1")...)
		if code != 0 || !reflect.DeepEqual(out["results"], full["results"].([]any)[:1]) || out["truncated"] != true || len(out["unavailable"].([]any)) != 1 {
			t.Fatalf("limited: %+v", out)
		}
	}
}

// A direct reference can name a different document than the highest-ranked
// title. A passage can be outside the first page, or on an already listed note.
func TestSearchReferenceAndRetryAcrossVaults(t *testing.T) {
	home, work, cache := canonicalTestPath(t, t.TempDir()), canonicalTestPath(t, t.TempDir()), t.TempDir()
	registry := map[string]string{"home": home, "work": work}
	exact := linkDocument(t, home, "page", "1", "検索", "検索 summary")
	for i := 2; i <= 51; i++ {
		id := strconv.Itoa(i)
		linkDocument(t, home, "page", id, "検索 aXb "+id, "unrelated")
	}
	linkDocument(t, home, "page", "700", "Different document", "different")
	linkDocument(t, work, "page", "701", "700.md", "different")
	target := linkDocument(t, work, "page", "700", "Evidence", "first line\n検索 a_b")
	run := func(args ...string) map[string]any {
		t.Helper()
		out, code := runWithRegistryCache(t, cache, home, registry, args...)
		if code != 0 {
			t.Fatalf("%v: %v", args, out)
		}
		return out
	}
	run("search", "--refresh-only")
	first := run("search", "--cached", "--query", "検索")
	head := first["results"].([]any)
	if len(head) != 50 || first["truncated"] != true || head[0].(map[string]any)["path"] != exact {
		t.Fatalf("expected a full page starting with the exact title: %v", first)
	}
	all := run("search", "--cached", "--query", "検索", "--limit", "52")
	rows := all["results"].([]any)
	if len(rows) != 52 || all["truncated"] != nil || !reflect.DeepEqual(rows[:50], head) || rows[51].(map[string]any)["path"] != target {
		t.Fatalf("missing the distinct body hit after a wider retry: %v", all)
	}
	if resolved := run("--vault", "home", "resolve", "--term", "検索"); resolved["path"] != exact {
		t.Fatal(resolved)
	}
	for _, tc := range []struct {
		args  []string
		match string
	}{
		{[]string{"search", "--query", "a_b", "--limit", "1"}, "body"},
		{[]string{"search", "--cached", "--scope", "body", "--query", "検索 a_b"}, "body"},
		{[]string{"--vault", "work", "search", "--cached", "--scope", "path", "--query", "700.md"}, "path"},
	} {
		out := run(tc.args...)
		results := out["results"].([]any)
		if len(results) != 1 || out["truncated"] != nil {
			t.Errorf("%v: %v", tc.args, out)
			continue
		}
		hit := results[0].(map[string]any)
		if hit["path"] != target || hit["match"] != tc.match || (tc.match == "body" && hit["line"] != float64(2)) {
			t.Errorf("%v: %v", tc.args, hit)
		}
	}
}
