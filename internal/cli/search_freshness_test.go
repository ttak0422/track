package cli

import (
	"os"
	"testing"
	"time"
)

// Exercise the same path used by Telescope, including a fresh SQLite
// connection and the normal pre-search refresh on every invocation.
func TestSearchDetectsSameSecondEdit(t *testing.T) {
	vault := t.TempDir()
	if out, code := runIn(t, vault, "init"); code != 0 {
		t.Fatal(out)
	}
	created, code := runIn(t, vault, "new", "--title", "Fixture", "--id", "800")
	if code != 0 {
		t.Fatal(created)
	}
	path := created["path"].(string)
	write := func(text string, fraction int64) {
		t.Helper()
		if err := os.WriteFile(path, []byte("header\n"+text+"テスト\n"), 0600); err != nil {
			t.Fatal(err)
		}
		at := time.Unix(1720000000, fraction)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	search := func(q string, want int) {
		t.Helper()
		out, code := runIn(t, vault, "search", "--scope", "body", "--query", q)
		if code != 0 || out["read_state"] != nil {
			t.Fatalf("unexpected search response: %v", out)
		}
		results := out["results"].([]any)
		if len(results) != want || (want == 1 && results[0].(map[string]any)["line"] != float64(2)) {
			t.Fatalf("query %q: expected %d matches with current lines, got %v", q, want, out)
		}
	}
	write("旧本文", 100_000_000)
	search("旧本文", 1)
	write("新資料", 800_000_000)
	search("新資料", 1)
	search("資料", 1)
	search("旧本文", 0)
}
