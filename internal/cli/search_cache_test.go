package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchCacheLifecycle(t *testing.T) {
	vault := t.TempDir()
	if out, code := runIn(t, vault, "init"); code != 0 {
		t.Fatal(out)
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		out, code := runIn(t, vault, append([]string{"search"}, args...)...)
		if code != 0 {
			t.Fatalf("%v: %v", args, out)
		}
		return out
	}
	cached := func(q string) map[string]any {
		t.Helper()
		out := run("--cached", "--query", q, "--scope", "body")
		if out["cached"] != true {
			t.Fatalf("cached response not identified: %v", out)
		}
		return out
	}
	if out := cached("検索"); out["cache_pending"] != true || len(out["results"].([]any)) != 0 {
		t.Fatalf("cold cache: %v", out)
	}
	if _, err := os.Stat(filepath.Join(vault, ".test-cache")); !os.IsNotExist(err) {
		t.Fatalf("cold query created a cache: %v", err)
	}
	if out := run("--refresh-only"); out["refreshed"] != true || out["results"] != nil {
		t.Fatalf("refresh: %v", out)
	}
	if out := cached("検索"); out["cache_pending"] != nil || len(out["results"].([]any)) != 0 {
		t.Fatalf("published empty cache: %v", out)
	}
	created, code := runIn(t, vault, "new", "--title", "One", "--body", "header\n検索結果 αβ")
	if code != 0 {
		t.Fatal(created)
	}
	path := created["path"].(string)
	if err := os.WriteFile(path, []byte("updated\nbody\n新規の内容\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"検", "検索", "検索結果", "α 検索", "検索 ΑΒ", "検索 結果", "検索 OR another"} {
		out := cached(q)
		rows := out["results"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["line"] != float64(2) || rows[0].(map[string]any)["snippet"] != "検索結果 αβ" || out["read_state"] != nil {
			t.Fatalf("cached %q: %v", q, out)
		}
	}
	if out := cached("新規"); len(out["results"].([]any)) != 0 {
		t.Fatalf("query refreshed the vault: %v", out)
	}
	if out := run("--refresh-only"); out["refreshed"] != true || out["read_state"] != nil {
		t.Fatalf("refresh: %v", out)
	}
	if out := cached("新規"); len(out["results"].([]any)) != 1 || out["results"].([]any)[0].(map[string]any)["line"] != float64(3) {
		t.Fatalf("stale cache: %v", out)
	}
	if out := cached("検索"); len(out["results"].([]any)) != 0 {
		t.Fatalf("removed match still present: %v", out)
	}
	if err := os.WriteFile(path, []byte("direct CLI observes 外部 changes"), 0600); err != nil {
		t.Fatal(err)
	}
	out := run("--query", "外部", "--scope", "body")
	if len(out["results"].([]any)) != 1 || out["cached"] != nil {
		t.Fatalf("normal search failed to refresh: %v", out)
	}
}

func TestSearchCacheRefusesConflictingModes(t *testing.T) {
	for _, args := range [][]string{{"--cached"}, {"--cached", "--refresh-only"}, {"--query", "hello", "--refresh-only"}, {"--cached", "--query", "hello", "--scope", "invalid"}} {
		if out, code := runIn(t, t.TempDir(), append([]string{"search"}, args...)...); code == 0 || out["error"] == nil {
			t.Fatalf("expected rejection for %v: %v", args, out)
		}
	}
}

func TestSearchCacheFederated(t *testing.T) {
	home, work, cache := t.TempDir(), t.TempDir(), t.TempDir()
	registry := map[string]string{"home": home, "work": work, "offline": filepath.Join(t.TempDir(), "unmounted")}
	run := func(args ...string) map[string]any {
		t.Helper()
		out, code := runWithRegistryCache(t, cache, home, registry, args...)
		if code != 0 {
			t.Fatalf("%v: %v", args, out)
		}
		return out
	}
	run("new", "--vault", "home", "--title", "Local", "--body", "検索結果")
	args := []string{"search", "--cached", "--scope", "body", "--query", "検索"}
	out := run(args...)
	if out["cache_pending"] != true || len(out["unavailable"].([]any)) != 1 || len(out["results"].([]any)) != 1 {
		t.Fatalf("pending vault swallowed good hits: %v", out)
	}
	out = run("search", "--refresh-only")
	if out["active_vault"] != "home" || out["refreshed"] != true || len(out["unavailable"].([]any)) != 1 || out["results"] != nil {
		t.Fatalf("check: %v", out)
	}
	out = run(args...)
	if out["cache_pending"] != nil || len(out["results"].([]any)) != 1 {
		t.Fatalf("refreshed: %v", out)
	}
	made := run("new", "--vault", "work", "--title", "Remote", "--body", "検索結果")
	if err := os.Remove(made["path"].(string)); err != nil {
		t.Fatal(err)
	}
	out = run("search", "--refresh-only")
	if len(out["partial"].([]any)) != 1 || out["partial"].([]any)[0].(map[string]any)["name"] != "work" {
		t.Fatalf("partial refresh: %v", out)
	}
	out = run(append(args, "--limit", "1")...)
	if out["cached"] != true || out["truncated"] != true || len(out["partial"].([]any)) != 1 || len(out["unavailable"].([]any)) != 1 {
		t.Fatalf("expected independent result metadata: %v", out)
	}
	out = run(append(args, "--vault", "home")...)
	if out["partial"] != nil || out["unavailable"] != nil || len(out["results"].([]any)) != 1 {
		t.Fatalf("selected vault: %v", out)
	}
}

func TestSearchCacheKeepsTitleAuditOnRefresh(t *testing.T) {
	vault := t.TempDir()
	linkFixture(t, vault, ".track/config.yml", "link_format: id-v1\n")
	linkDocument(t, vault, "record", "88", "Safe", "本文テスト")
	if out, code := runIn(t, vault, "search", "--refresh-only"); code != 0 {
		t.Fatal(out)
	}
	// A cached keystroke must not walk every sidecar or authorize a write.
	linkFixture(t, vault, ".track/notes/88.yaml", "version: 10\ntitle: 'id:42'\n")
	if out, code := runIn(t, vault, "search", "--cached", "--query", "本文"); code != 0 || out["cached"] != true || len(out["results"].([]any)) != 1 {
		t.Fatalf("cached search must read the previous snapshot: %v", out)
	}
	for _, flags := range [][]string{{"--refresh-only"}, {"--query", "本文"}} {
		if out, code := runIn(t, vault, append([]string{"search"}, flags...)...); code == 0 || out["error"] == nil {
			t.Fatalf("strict title audit bypassed: %v %v", flags, out)
		}
	}
}
