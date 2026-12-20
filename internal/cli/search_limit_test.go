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
