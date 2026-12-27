package cli

import (
	"fmt"
	"go/version"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
)

func TestDumpBareAndRuntimeIgnoreBrokenConfiguration(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "private-user.yml")
	if err := os.WriteFile(bad, []byte("private_setting: secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRACK_CONFIG", bad)
	raw, code := capture(t, func() int { return Run([]string{"dump"}) })
	want := fmt.Sprintf("{\n  \"version\": %q,\n  \"entries\": []\n}\n", Version)
	if code != 0 || raw != want {
		t.Fatalf("bare dump changed: %d %s", code, raw)
	}
	raw, code = capture(t, func() int { return Run([]string{"dump", "runtime"}) })
	output := map[string]any{"version": Version, "entries": []any{map[string]any{
		"section": "runtime", "os": runtime.GOOS, "arch": runtime.GOARCH, "go": version.Lang(runtime.Version()),
	}}}
	if code != 0 || !reflect.DeepEqual(decodeJSON(t, raw), output) {
		t.Fatalf("runtime dump: %d %s", code, raw)
	}
	for _, args := range [][]string{
		{"dump", "vault"}, {"dump", "cache"}, {"dump", "runtime", "vault"},
		{"dump", "private_section"}, {"dump", "vault", "vault"},
		{"dump", "--path", bad}, {"dump", "--vault", "private-vault", "cache"},
	} {
		raw, code := capture(t, func() int { return Run(args) })
		if code == 0 || decodeJSON(t, raw)["error"] == nil || strings.Contains(raw, "private") || strings.Contains(raw, "secret") {
			t.Fatalf("unsafe or missing dump error for %q: %d %s", args, code, raw)
		}
	}
}

func TestDumpSectionsAreReadOnlyAndAllowlisted(t *testing.T) {
	vault := filepath.Join(t.TempDir(), "sensitive-name")
	out, code := runIn(t, vault, "dump", "cache", "vault")
	if code != 0 {
		t.Fatal(out)
	}
	entries := out["entries"].([]any)
	if entries[0].(map[string]any)["index"] != "missing" || entries[1].(map[string]any)["root"] != "missing" {
		t.Fatal(out)
	}
	if _, err := os.Stat(vault); !os.IsNotExist(err) {
		t.Fatalf("dump created the vault: %v", err)
	}
	if out, code = runIn(t, vault, "init"); code != 0 {
		t.Fatal(out)
	}
	// Unreadable note data must not be opened to produce a layout report.
	if err := os.WriteFile(filepath.Join(vault, ".track", "notes", "987654321.yaml"), []byte("private: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "page", "987654321.md"), []byte("confidential content"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code = runIn(t, vault, "dump", "vault", "cache")
	want := map[string]any{"version": Version, "entries": []any{
		map[string]any{
			"section": "vault", "root": "directory", "metadata": "directory",
			"pages": "directory", "records": "directory", "journals": "directory",
		},
		map[string]any{"section": "cache", "expected_schema": float64(config.IndexSchemaVersion), "index": "missing"},
	}}
	if code != 0 || !reflect.DeepEqual(out, want) {
		t.Fatalf("unexpected diagnostic fields: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(vault, ".test-cache")); !os.IsNotExist(err) {
		t.Fatalf("dump created a cache: %v", err)
	}
}

func TestDumpGlobalVaultFlag(t *testing.T) {
	vault, other := t.TempDir(), t.TempDir()
	registry := map[string]string{"personal": vault, "company": other}
	if err := os.Mkdir(filepath.Join(other, "note"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--vault", "company", "dump", "vault"}, {"dump", "vault", "--vault=company"}} {
		out, code := runWithRegistry(t, vault, registry, args...)
		if code != 0 || out["entries"].([]any)[0].(map[string]any)["notes"] != "directory" {
			t.Fatalf("wrong vault: %d %v", code, out)
		}
	}
	out, code := runWithRegistry(t, vault, registry, "--vault", "sensitive", "dump", "vault")
	if code != 1 || out["error"] != "dump: cannot select the requested vault" {
		t.Fatalf("registry disclosed: %d %v", code, out)
	}
}
