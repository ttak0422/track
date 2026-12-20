package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// runWithRegistry runs one Run invocation against a machine config whose vaults: registry maps the
// given names to paths, with the default vault pointed at defaultVault. Each call gets a fresh
// cache dir; use runWithRegistryCache when a test needs index state to persist across calls the
// way a real machine's stable cache does.
func runWithRegistry(t *testing.T, defaultVault string, registry map[string]string, args ...string) (map[string]any, int) {
	t.Helper()
	return runWithRegistryCache(t, filepath.Join(t.TempDir(), "cache"), defaultVault, registry, args...)
}

func runWithRegistryCache(t *testing.T, cacheDir, defaultVault string, registry map[string]string, args ...string) (map[string]any, int) {
	t.Helper()
	body := "vaults:\n"
	for name, path := range registry {
		body += "  " + name + ": " + path + "\n"
	}
	configPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(configPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRACK_CONFIG", configPath)
	t.Setenv("TRACK_VAULT", defaultVault)
	t.Setenv("TRACK_CACHE_DIR", cacheDir)
	out, code := capture(t, func() int { return Run(args) })
	decoded := decodeJSON(t, out)
	return decoded, code
}

func decodeJSON(t *testing.T, out string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("output is not JSON: %q (err %v)", out, err)
	}
	return decoded
}

func TestVaultFlagSelectsRegisteredVault(t *testing.T) {
	defaultVault := t.TempDir()
	work := t.TempDir()
	if _, code := runWithRegistry(t, defaultVault, map[string]string{"work": work},
		"--vault", "work", "new", "--title", "In work", "--body", "b"); code != 0 {
		t.Fatal("new --vault work failed")
	}
	// The note landed in the registered vault, not the default one.
	notes, _ := filepath.Glob(filepath.Join(work, "note", "*.md"))
	if len(notes) != 1 {
		t.Fatalf("want 1 note in the selected vault, got %v", notes)
	}
	if stray, _ := filepath.Glob(filepath.Join(defaultVault, "note", "*.md")); len(stray) != 0 {
		t.Fatalf("default vault must stay untouched, got %v", stray)
	}
}

func TestVaultFlagRejectsUnknownName(t *testing.T) {
	decoded, code := runWithRegistry(t, t.TempDir(), map[string]string{"work": t.TempDir()},
		"--vault=blog", "notes")
	if code == 0 || decoded["error"] == nil {
		t.Fatalf("unknown vault name must fail, got %v", decoded)
	}
}

func TestMoveTransfersNoteToRegisteredVault(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}

	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "100", "--title", "Post", "--body", "public body"); code != 0 {
		t.Fatal("create source note failed")
	}
	moved, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog")
	if code != 0 {
		t.Fatalf("mv failed: %v", moved)
	}

	dstPath := filepath.Join(blog, "note", "100.md")
	raw, err := os.ReadFile(dstPath)
	if err != nil || string(raw) != "public body\n" {
		t.Fatalf("destination body = %q, err %v", raw, err)
	}
	meta, err := os.ReadFile(filepath.Join(blog, ".track", "notes", "100.yaml"))
	if err != nil || !strings.Contains(string(meta), "title: Post") {
		t.Fatalf("destination metadata = %q, err %v", meta, err)
	}
	if _, err := os.Stat(filepath.Join(home, "note", "100.md")); !os.IsNotExist(err) {
		t.Fatalf("source note must leave its original path, stat err=%v", err)
	}
	trash, err := filepath.Glob(filepath.Join(home, ".track", "trash", "*-100.md"))
	if err != nil || len(trash) != 1 {
		t.Fatalf("source note must be soft-deleted, trash=%v err=%v", trash, err)
	}

	if out, code := runWithRegistryCache(t, cache, blog, registry,
		"resolve", "--term", "Post"); code != 0 || out["found"] != true {
		t.Fatalf("destination index must resolve moved note: code=%d out=%v", code, out)
	}
	if out, code := runWithRegistryCache(t, cache, home, registry,
		"resolve", "--term", "Post"); code != 0 || out["found"] != false {
		t.Fatalf("source index must no longer resolve moved note: code=%d out=%v", code, out)
	}
}

func TestMoveRefusesUnresolvedDestinationLinksBeforeWriting(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "101", "--title", "Secret", "--body", "private"); code != 0 {
		t.Fatal("create linked note failed")
	}
	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "100", "--title", "Post", "--body", "see [[Secret]]"); code != 0 {
		t.Fatal("create source note failed")
	}
	indexesBefore, err := filepath.Glob(filepath.Join(cache, "*", "index-v*.db"))
	if err != nil {
		t.Fatal(err)
	}

	out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog")
	if code == 0 || !strings.Contains(out["error"].(string), "Secret") {
		t.Fatalf("mv must name the unresolved link: code=%d out=%v", code, out)
	}
	if _, err := os.Stat(filepath.Join(blog, "note", "100.md")); !os.IsNotExist(err) {
		t.Fatalf("preflight failure must not write destination body, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(blog, ".track", "notes", "100.yaml")); !os.IsNotExist(err) {
		t.Fatalf("preflight failure must not write destination metadata, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "note", "100.md")); err != nil {
		t.Fatalf("preflight failure must leave source in place: %v", err)
	}
	indexesAfter, err := filepath.Glob(filepath.Join(cache, "*", "index-v*.db"))
	if err != nil || len(indexesAfter) != len(indexesBefore) {
		t.Fatalf("preflight failure must not create a destination index: before=%v after=%v err=%v", indexesBefore, indexesAfter, err)
	}
}

func TestMoveQualifiesBrokenLinksAndSourceBacklinks(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	for _, args := range [][]string{
		{"new", "--id", "101", "--title", "Secret", "--body", "private"},
		{"new", "--id", "100", "--title", "Post", "--body", "see [[Secret#Details|the secret]]"},
		{"new", "--id", "102", "--title", "Pointer", "--body", "read [[Post|the post]]"},
	} {
		if out, code := runWithRegistryCache(t, cache, home, registry, args...); code != 0 {
			t.Fatalf("fixture command %v failed: %v", args, out)
		}
	}

	out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog", "--qualify")
	if code != 0 {
		t.Fatalf("qualified mv failed: %v", out)
	}
	moved, err := os.ReadFile(filepath.Join(blog, "note", "100.md"))
	if err != nil || string(moved) != "see [[home:Secret#Details|the secret]]\n" {
		t.Fatalf("qualified destination body = %q, err=%v", moved, err)
	}
	pointer, err := os.ReadFile(filepath.Join(home, "note", "102.md"))
	if err != nil || string(pointer) != "read [[blog:Post|the post]]\n" {
		t.Fatalf("rewritten source backlink = %q, err=%v", pointer, err)
	}
	resolved, code := runWithRegistryCache(t, cache, home, registry,
		"resolve", "--term", "blog:Post")
	if code != 0 || resolved["found"] != true {
		t.Fatalf("source index must resolve rewritten cross-vault backlink: code=%d out=%v", code, resolved)
	}
}

func TestMoveUnlinksBrokenLinksUsingTheirDisplayText(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "100", "--title", "Post", "--body", "see [[Secret|private label]]"); code != 0 {
		t.Fatal("create source note failed")
	}

	out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog", "--unlink")
	if code != 0 {
		t.Fatalf("unlink mv failed: %v", out)
	}
	moved, err := os.ReadFile(filepath.Join(blog, "note", "100.md"))
	if err != nil || string(moved) != "see private label\n" {
		t.Fatalf("unlinked destination body = %q, err=%v", moved, err)
	}
}

func TestMoveCopiesReferencedAssetsAndPreservesSlugSidecar(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "100", "--title", "Post", "--body", "![diagram](assets/diagram.bin)"); code != 0 {
		t.Fatal("create source note failed")
	}
	if err := os.MkdirAll(filepath.Join(home, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "assets", "diagram.bin"), []byte{0, 1, 2, 255}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "assets", "cover.png"), []byte("cover"), 0o644); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(home, ".track", "notes", "100.yaml")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	meta = []byte(strings.Replace(string(meta), "version: 3", "version: 8", 1) + "image: assets/cover.png\nslug: stable-post\n")
	if err := os.WriteFile(metaPath, meta, 0o644); err != nil {
		t.Fatal(err)
	}

	out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog")
	if code != 0 {
		t.Fatalf("mv with assets failed: %v", out)
	}
	for name, want := range map[string][]byte{
		"diagram.bin": {0, 1, 2, 255},
		"cover.png":   []byte("cover"),
	} {
		got, err := os.ReadFile(filepath.Join(blog, "assets", name))
		if err != nil || string(got) != string(want) {
			t.Fatalf("destination asset %s = %v, err=%v", name, got, err)
		}
		if _, err := os.Stat(filepath.Join(home, "assets", name)); err != nil {
			t.Fatalf("source asset %s should remain for other private notes: %v", name, err)
		}
	}
	movedMeta, err := os.ReadFile(filepath.Join(blog, ".track", "notes", "100.yaml"))
	if err != nil || string(movedMeta) != string(meta) {
		t.Fatalf("sidecar bytes were not preserved: got %q want %q err=%v", movedMeta, meta, err)
	}
}

func TestMovePreservesPublishedURLAcrossVaults(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "100", "--title", "Post", "--body", "published body"); code != 0 {
		t.Fatal("create source note failed")
	}
	metaPath := filepath.Join(home, ".track", "notes", "100.yaml")
	meta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	meta = []byte(strings.Replace(string(meta), "version: 3", "version: 8", 1) + "slug: stable-post\n")
	if err := os.WriteFile(metaPath, meta, 0o644); err != nil {
		t.Fatal(err)
	}

	before := filepath.Join(t.TempDir(), "before")
	if out, code := runWithRegistryCache(t, cache, home, registry,
		"export-site", "--all", "--root", "100", "--frontend", fakeFrontend(t), "--out", before); code != 0 {
		t.Fatalf("source export failed: %v", out)
	}
	if _, err := os.Stat(filepath.Join(before, "notes", "stable-post", "index.html")); err != nil {
		t.Fatalf("source published URL missing: %v", err)
	}
	if out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog"); code != 0 {
		t.Fatalf("mv failed: %v", out)
	}
	after := filepath.Join(t.TempDir(), "after")
	if out, code := runWithRegistryCache(t, cache, blog, registry,
		"export-site", "--all", "--root", "100", "--frontend", fakeFrontend(t), "--out", after); code != 0 {
		t.Fatalf("destination export failed: %v", out)
	}
	if _, err := os.Stat(filepath.Join(after, "notes", "stable-post", "index.html")); err != nil {
		t.Fatalf("destination published URL changed: %v", err)
	}
}

func TestMoveFailureAfterDestinationBodyWriteLeavesSource(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	if _, code := runWithRegistryCache(t, cache, home, registry,
		"new", "--id", "100", "--title", "Post", "--body", "do not lose me"); code != 0 {
		t.Fatal("create source note failed")
	}
	if err := os.MkdirAll(filepath.Join(blog, ".track"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, ".track", "notes"), []byte("blocks metadata dir"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", "100", "--to", "blog")
	if code == 0 {
		t.Fatalf("mv should fail after writing the destination body: %v", out)
	}
	for _, path := range []string{filepath.Join(home, "note", "100.md"), filepath.Join(blog, "note", "100.md")} {
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != "do not lose me\n" {
			t.Fatalf("body must remain recoverable at %s: %q err=%v", path, raw, err)
		}
	}
}

func TestMovePreflightRejectsIDAndAssetConflictsWithoutWriting(t *testing.T) {
	t.Run("note id", func(t *testing.T) {
		home := t.TempDir()
		blog := t.TempDir()
		cache := filepath.Join(t.TempDir(), "cache")
		registry := map[string]string{"home": home, "blog": blog}
		if _, code := runWithRegistryCache(t, cache, home, registry,
			"new", "--id", "100", "--title", "Post", "--body", "source"); code != 0 {
			t.Fatal("create source failed")
		}
		if _, code := runWithRegistryCache(t, cache, blog, registry,
			"new", "--id", "100", "--title", "Other", "--body", "destination"); code != 0 {
			t.Fatal("create destination collision failed")
		}

		out, code := runWithRegistryCache(t, cache, home, registry,
			"mv", "--id", "100", "--to", "blog")
		if code == 0 || !strings.Contains(out["error"].(string), "note id 100") {
			t.Fatalf("id collision must fail clearly: code=%d out=%v", code, out)
		}
		raw, _ := os.ReadFile(filepath.Join(blog, "note", "100.md"))
		if string(raw) != "destination\n" {
			t.Fatalf("destination collision was overwritten: %q", raw)
		}
	})

	t.Run("asset content", func(t *testing.T) {
		home := t.TempDir()
		blog := t.TempDir()
		cache := filepath.Join(t.TempDir(), "cache")
		registry := map[string]string{"home": home, "blog": blog}
		if _, code := runWithRegistryCache(t, cache, home, registry,
			"new", "--id", "100", "--title", "Post", "--body", "![](assets/shared.png)"); code != 0 {
			t.Fatal("create source failed")
		}
		for root, data := range map[string]string{home: "source", blog: "different"} {
			if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "assets", "shared.png"), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		out, code := runWithRegistryCache(t, cache, home, registry,
			"mv", "--id", "100", "--to", "blog")
		if code == 0 || !strings.Contains(out["error"].(string), "different content") {
			t.Fatalf("asset collision must fail clearly: code=%d out=%v", code, out)
		}
		if _, err := os.Stat(filepath.Join(blog, "note", "100.md")); !os.IsNotExist(err) {
			t.Fatalf("asset preflight failure must not write destination note, stat err=%v", err)
		}
		if _, err := os.Stat(filepath.Join(home, "note", "100.md")); err != nil {
			t.Fatalf("asset preflight failure must leave source: %v", err)
		}
	})

	t.Run("template id", func(t *testing.T) {
		home := t.TempDir()
		blog := t.TempDir()
		cache := filepath.Join(t.TempDir(), "cache")
		registry := map[string]string{"home": home, "blog": blog}
		if _, code := runWithRegistryCache(t, cache, home, registry,
			"new", "--id", "100", "--title", "Post", "--body", "source"); code != 0 {
			t.Fatal("create source failed")
		}
		if out, code := runWithRegistryCache(t, cache, blog, registry,
			"template", "new", "--id", "100", "--name", "Existing"); code != 0 {
			t.Fatalf("create destination template failed: %v", out)
		}

		out, code := runWithRegistryCache(t, cache, home, registry,
			"mv", "--id", "100", "--to", "blog")
		if code == 0 || !strings.Contains(out["error"].(string), "note id 100") {
			t.Fatalf("template id collision must fail clearly: code=%d out=%v", code, out)
		}
	})

	t.Run("cover traversal", func(t *testing.T) {
		home := t.TempDir()
		blog := t.TempDir()
		cache := filepath.Join(t.TempDir(), "cache")
		registry := map[string]string{"home": home, "blog": blog}
		if _, code := runWithRegistryCache(t, cache, home, registry,
			"new", "--id", "100", "--title", "Post", "--body", "source"); code != 0 {
			t.Fatal("create source failed")
		}
		metaPath := filepath.Join(home, ".track", "notes", "100.yaml")
		meta, err := os.ReadFile(metaPath)
		if err != nil {
			t.Fatal(err)
		}
		meta = []byte(strings.Replace(string(meta), "version: 3", "version: 4", 1) + "image: assets/../../escape.png\n")
		if err := os.WriteFile(metaPath, meta, 0o644); err != nil {
			t.Fatal(err)
		}

		out, code := runWithRegistryCache(t, cache, home, registry,
			"mv", "--id", "100", "--to", "blog")
		if code == 0 || !strings.Contains(out["error"].(string), "plain assets") {
			t.Fatalf("cover traversal must fail clearly: code=%d out=%v", code, out)
		}
		if _, err := os.Stat(filepath.Join(blog, "note", "100.md")); !os.IsNotExist(err) {
			t.Fatalf("cover traversal must fail before destination write, stat err=%v", err)
		}
	})
}

func TestMoveHonorsDestinationJournalPolicy(t *testing.T) {
	home := t.TempDir()
	blog := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	registry := map[string]string{"home": home, "blog": blog}
	if err := os.MkdirAll(filepath.Join(blog, ".track"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, ".track", "config.yml"), []byte("journal: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	created, code := runWithRegistryCache(t, cache, home, registry,
		"journal", "--body", "private journal")
	if code != 0 {
		t.Fatalf("create source journal failed: %v", created)
	}
	id := strconv.FormatInt(int64(created["id"].(float64)), 10)

	out, code := runWithRegistryCache(t, cache, home, registry,
		"mv", "--id", id, "--to", "blog")
	if code == 0 || !strings.Contains(out["error"].(string), "journal") {
		t.Fatalf("journal-disabled destination must refuse a journal: code=%d out=%v", code, out)
	}
	if matches, _ := filepath.Glob(filepath.Join(blog, "journal", "*.md")); len(matches) != 0 {
		t.Fatalf("journal policy failure must not write destination files: %v", matches)
	}
}

func TestVaultFlagRefusesMissingVaultDir(t *testing.T) {
	// A registered path that does not exist (unmounted drive, stale entry) must never be
	// auto-created by an ordinary command; only track init creates it explicitly.
	missing := filepath.Join(t.TempDir(), "unmounted")
	decoded, code := runWithRegistry(t, t.TempDir(), map[string]string{"work": missing},
		"--vault", "work", "new", "--title", "x", "--body", "b")
	if code == 0 || decoded["error"] == nil {
		t.Fatalf("missing vault dir must fail, got %v", decoded)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing vault dir must not be created, stat err=%v", err)
	}

	if _, code := runWithRegistry(t, t.TempDir(), map[string]string{"work": missing},
		"--vault", "work", "init"); code != 0 {
		t.Fatal("track init --vault work should create the vault explicitly")
	}
	if _, err := os.Stat(filepath.Join(missing, "page")); err != nil {
		t.Fatalf("init should have laid down the skeleton: %v", err)
	}
}

func TestVaultListCurrentWhich(t *testing.T) {
	defaultVault := t.TempDir()
	work := t.TempDir()
	blog := t.TempDir()
	registry := map[string]string{"work": work, "blog": blog}

	decoded, code := runWithRegistry(t, defaultVault, registry, "--vault", "work", "vault", "list")
	if code != 0 {
		t.Fatalf("vault list failed: %v", decoded)
	}
	active := decoded["active"].(map[string]any)
	if active["name"] != "work" {
		t.Fatalf("active = %v, want work", active)
	}
	rows := decoded["vaults"].([]any)
	if len(rows) != 2 {
		t.Fatalf("want 2 registered vaults, got %v", rows)
	}
	first := rows[0].(map[string]any) // sorted by name: blog, work
	second := rows[1].(map[string]any)
	if first["name"] != "blog" || first["active"] != false || second["name"] != "work" || second["active"] != true {
		t.Fatalf("unexpected rows: %v", rows)
	}

	// Without --vault the active vault is the default one: unregistered, so its name is empty.
	decoded, _ = runWithRegistry(t, defaultVault, registry, "vault", "current")
	if decoded["name"] != "" || decoded["path"] != defaultVault {
		t.Fatalf("current = %v, want unnamed default %s", decoded, defaultVault)
	}

	// A TRACK_VAULT path that matches a registered vault resolves back to its name.
	decoded, _ = runWithRegistry(t, blog, registry, "vault", "current")
	if decoded["name"] != "blog" {
		t.Fatalf("current = %v, want blog", decoded)
	}

	decoded, _ = runWithRegistry(t, defaultVault, registry, "vault", "which", "work")
	if decoded["name"] != "work" || decoded["path"] != work {
		t.Fatalf("which = %v, want work at %s", decoded, work)
	}
	if decoded, code := runWithRegistry(t, defaultVault, registry, "vault", "which", "nope"); code == 0 || decoded["error"] == nil {
		t.Fatalf("which on an unknown name must fail, got %v", decoded)
	}
}

// runWithMachineConfig runs one invocation against a machine config written verbatim, with no
// TRACK_VAULT in the environment — the only way to exercise the config-selected vault sources.
func runWithMachineConfig(t *testing.T, body string, args ...string) map[string]any {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(configPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRACK_CONFIG", configPath)
	t.Setenv("TRACK_VAULT", "")
	t.Setenv("TRACK_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))
	out, _ := capture(t, func() int { return Run(args) })
	return decodeJSON(t, out)
}

// `track vault current` reports what selected the vault. Name and path alone cannot show it: a
// TRACK_VAULT exported once in a shell profile makes default_vault inert for every later command and
// still reads as a perfectly ordinary configured vault.
func TestVaultCurrentReportsSelectionSource(t *testing.T) {
	defaultVault := t.TempDir()
	work := t.TempDir()
	registry := map[string]string{"work": work}

	decoded, _ := runWithRegistry(t, defaultVault, registry, "--vault", "work", "vault", "current")
	if decoded["source"] != "flag" {
		t.Fatalf("--vault should report source=flag, got %v", decoded)
	}
	decoded, _ = runWithRegistry(t, defaultVault, registry, "vault", "current")
	if decoded["source"] != "env" {
		t.Fatalf("TRACK_VAULT should report source=env, got %v", decoded)
	}

	// The same vault, selected by the machine config instead of the environment.
	decoded = runWithMachineConfig(t, "vaults:\n  work: "+work+"\ndefault_vault: work\n", "vault", "current")
	if decoded["source"] != "default_vault" || decoded["name"] != "work" {
		t.Fatalf("default_vault should report source=default_vault, got %v", decoded)
	}

	decoded = runWithMachineConfig(t, "vault_dir: "+work+"\n", "vault", "current")
	if decoded["source"] != "vault_dir" {
		t.Fatalf("a registry-less config should report source=vault_dir, got %v", decoded)
	}

	// Nothing configured and nothing in the environment: the $HOME/track fallback (ADR 0015).
	t.Setenv("HOME", t.TempDir())
	decoded = runWithMachineConfig(t, "", "vault", "current")
	if decoded["source"] != "default" {
		t.Fatalf("the $HOME/track fallback should report source=default, got %v", decoded)
	}
}

func TestMaintenanceSweepsRegistry(t *testing.T) {
	defaultVault := t.TempDir()
	work := t.TempDir()
	missing := filepath.Join(t.TempDir(), "unmounted")
	registry := map[string]string{"work": work, "gone": missing}

	// Seed one note per reachable vault so the sweep has something to index.
	if _, code := runWithRegistry(t, defaultVault, nil, "new", "--title", "Default note", "--body", "d"); code != 0 {
		t.Fatal("seed default vault")
	}
	if _, code := runWithRegistry(t, work, nil, "new", "--title", "Work note", "--body", "w"); code != 0 {
		t.Fatal("seed work vault")
	}

	decoded, code := runWithRegistry(t, defaultVault, registry, "refresh-all")
	if code != 0 {
		t.Fatalf("refresh-all sweep failed: %v", decoded)
	}
	if decoded["ok"] != false {
		t.Fatalf("aggregate ok must drop for the unreachable vault, got %v", decoded)
	}
	rows := decoded["vaults"].([]any)
	// Unregistered active vault first, then registered names sorted: gone, work.
	if len(rows) != 3 {
		t.Fatalf("want 3 rows (default + 2 registered), got %v", rows)
	}
	byName := map[string]map[string]any{}
	for _, r := range rows {
		row := r.(map[string]any)
		byName[row["name"].(string)] = row
	}
	if byName[""]["reindex"].(map[string]any)["indexed"].(float64) < 1 {
		t.Fatalf("default vault row should have indexed notes: %v", byName[""])
	}
	if byName["work"]["ok"] != true {
		t.Fatalf("work vault should be healthy: %v", byName["work"])
	}
	if byName["gone"]["error"] == nil {
		t.Fatalf("unreachable vault must carry an error: %v", byName["gone"])
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("sweep must not create the unreachable vault, stat err=%v", err)
	}

	// --vault scopes maintenance back to one vault with the single-vault output shape.
	decoded, code = runWithRegistry(t, defaultVault, registry, "--vault", "work", "reindex")
	if code != 0 || decoded["vaults"] != nil || decoded["indexed"].(float64) < 1 {
		t.Fatalf("scoped reindex should use the single-vault contract, got %v", decoded)
	}

	// doctor sweeps read-only, but --fix must not fan out over every vault.
	if decoded, code := runWithRegistry(t, defaultVault, registry, "doctor", "--fix"); code == 0 || decoded["error"] == nil {
		t.Fatalf("doctor --fix without --vault must fail under a registry, got %v", decoded)
	}
	decoded, code = runWithRegistry(t, defaultVault, registry, "doctor")
	if code != 0 || len(decoded["vaults"].([]any)) != 3 {
		t.Fatalf("doctor sweep should report every vault, got %v", decoded)
	}
}

func TestFederatedSearchAcrossVaults(t *testing.T) {
	defaultVault := t.TempDir()
	work := t.TempDir()
	missing := filepath.Join(t.TempDir(), "unmounted")
	registry := map[string]string{"work": work, "gone": missing}

	if _, code := runWithRegistry(t, defaultVault, nil, "new", "--title", "Shared topic home", "--body", "the needle lives here"); code != 0 {
		t.Fatal("seed default vault")
	}
	if _, code := runWithRegistry(t, work, nil, "new", "--title", "Shared topic work", "--body", "another needle body"); code != 0 {
		t.Fatal("seed work vault")
	}

	// Title search crosses vaults and labels each hit with its vault name.
	decoded, code := runWithRegistry(t, defaultVault, registry, "search", "--query", "Shared topic")
	if code != 0 {
		t.Fatalf("federated search failed: %v", decoded)
	}
	results := decoded["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("want hits from both vaults, got %v", results)
	}
	byVault := map[string]map[string]any{}
	for _, r := range results {
		row := r.(map[string]any)
		vault, _ := row["vault"].(string)
		byVault[vault] = row
	}
	if byVault[""] == nil || byVault[""]["title"] != "Shared topic home" {
		t.Fatalf("active vault hit missing or unlabeled: %v", results)
	}
	if byVault["work"] == nil || byVault["work"]["title"] != "Shared topic work" {
		t.Fatalf("work vault hit missing: %v", results)
	}
	if p, _ := byVault["work"]["path"].(string); !strings.HasPrefix(p, canonicalTestPath(t, work)) {
		t.Fatalf("work hit path should resolve inside the work vault, got %q", p)
	}
	unavailable := decoded["unavailable"].([]any)
	if len(unavailable) != 1 || unavailable[0].(map[string]any)["name"] != "gone" {
		t.Fatalf("unreachable vault should be reported: %v", decoded["unavailable"])
	}

	// Body search (FTS) crosses too and carries line/snippet from each vault's own files.
	decoded, _ = runWithRegistry(t, defaultVault, registry, "search", "--query", "needle", "--scope", "body")
	results = decoded["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("want body hits from both vaults, got %v", results)
	}
	for _, r := range results {
		row := r.(map[string]any)
		if row["line"].(float64) < 1 || row["snippet"] == "" {
			t.Fatalf("body hit should carry line and snippet: %v", row)
		}
	}

	// --vault scopes search back to one vault: single-vault contract, no vault labels.
	decoded, _ = runWithRegistry(t, defaultVault, registry, "--vault", "work", "search", "--query", "Shared topic")
	results = decoded["results"].([]any)
	if len(results) != 1 || results[0].(map[string]any)["vault"] != nil {
		t.Fatalf("scoped search should be single-vault and unlabeled, got %v", results)
	}
	if decoded["unavailable"] != nil {
		t.Fatalf("scoped search must keep the single-vault shape, got %v", decoded)
	}
}

func TestFederatedSearchCoversMoreVaultsThanSQLiteCanAttach(t *testing.T) {
	// Cross-vault search used to be one query over every vault's index ATTACHed to a single
	// connection, and SQLite attaches at most 10: past that, the surplus vaults dropped out and the
	// command answered from the first ten without saying so. Per-vault queries merged in Go have no
	// such ceiling, and a vault that is simply empty of hits is still a vault that was asked.
	cache := filepath.Join(t.TempDir(), "cache") // stable across calls, like a real machine
	registry := map[string]string{}
	for i := range 12 {
		name := fmt.Sprintf("v%02d", i)
		registry[name] = t.TempDir()
		if _, code := runWithRegistryCache(t, cache, registry[name], nil,
			"new", "--title", "Shared topic "+name, "--body", "b"); code != 0 {
			t.Fatalf("seed vault %s", name)
		}
	}

	decoded, code := runWithRegistryCache(t, cache, registry["v00"], registry, "search", "--query", "Shared topic")
	if code != 0 {
		t.Fatalf("federated search failed: %v", decoded)
	}
	seen := map[string]bool{}
	for _, r := range decoded["results"].([]any) {
		vault, _ := r.(map[string]any)["vault"].(string)
		seen[vault] = true
	}
	if len(seen) != len(registry) {
		t.Fatalf("every registered vault must be searched, got hits from %d of %d: %v", len(seen), len(registry), seen)
	}
}

func TestFederatedSearchKeepsCachedBigramHitsOnPartialRead(t *testing.T) {
	// A file may become unreadable after indexing. The BM25 match remains
	// useful, but only the other vault can return a verified line and snippet.
	if os.Geteuid() == 0 {
		t.Skip("root reads a 0o000 file, so the vault would not fail")
	}
	cache := filepath.Join(t.TempDir(), "cache") // shared, so both vaults stay indexed across calls
	defaultVault, work := t.TempDir(), t.TempDir()
	registry := map[string]string{"work": work}

	if _, code := runWithRegistryCache(t, cache, defaultVault, nil,
		"new", "--title", "Home", "--body", "abacus in the home vault"); code != 0 {
		t.Fatal("seed default vault")
	}
	if _, code := runWithRegistryCache(t, cache, work, nil,
		"new", "--title", "Work", "--body", "abacus in the work vault"); code != 0 {
		t.Fatal("seed work vault")
	}
	notes, err := filepath.Glob(filepath.Join(work, "note", "*.md"))
	if err != nil || len(notes) != 1 {
		t.Fatalf("want one seeded note in the work vault, got %v (err %v)", notes, err)
	}
	// chmod leaves the mtime alone, so the index self-heal ahead of the search finds nothing to
	// re-read: the vault opens cleanly and only the query itself trips over the file.
	if err := os.Chmod(notes[0], 0o000); err != nil {
		t.Fatal(err)
	}

	// A two-character match uses the pair index, then reads visible snippets.
	decoded, code := runWithRegistryCache(t, cache, defaultVault, registry, "search", "--query", "ab", "--scope", "body")
	if code != 0 {
		t.Fatalf("one vault's failed query must not fail the search: %v", decoded)
	}
	results := decoded["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("missing indexed results: %v", results)
	}
	byTitle := map[string]map[string]any{}
	for _, v := range results {
		hit := v.(map[string]any)
		byTitle[hit["title"].(string)] = hit
	}
	if byTitle["Home"]["line"] != float64(1) || byTitle["Work"]["vault"] != "work" || byTitle["Work"]["line"] != nil || byTitle["Work"]["snippet"] != nil {
		t.Fatalf("failed to distinguish cached hit from verified text: %v", results)
	}
	partial := decoded["partial"].([]any)
	if len(partial) != 1 {
		t.Fatalf("missing per-file partial state: %v", decoded)
	}
	gap := partial[0].(map[string]any)
	state := gap["read_state"].(map[string]any)
	if gap["name"] != "work" || state["partial"] != true || state["cache_used"] != true {
		t.Fatalf("wrong partial state: %v", gap)
	}

}

func TestCrossVaultRefsResolveAndBacklinks(t *testing.T) {
	home := t.TempDir()
	work := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache") // stable across calls, like a real machine
	registry := map[string]string{"home": home, "work": work}

	// work has the target; home references it as [[work:Target note]].
	decoded, code := runWithRegistryCache(t, cache, work, registry, "new", "--title", "Target note", "--body", "the target")
	if code != 0 {
		t.Fatalf("seed work: %v", decoded)
	}
	targetID := int64(decoded["id"].(float64))
	if _, code := runWithRegistryCache(t, cache, home, registry, "new", "--title", "Pointer", "--body", "see [[work:Target note]]"); code != 0 {
		t.Fatal("seed home")
	}

	// resolve crosses: the qualified term resolves to the work vault's note and path.
	decoded, code = runWithRegistryCache(t, cache, home, registry, "resolve", "--term", "work:Target note")
	if code != 0 || decoded["found"] != true || decoded["vault"] != "work" {
		t.Fatalf("qualified resolve failed: %v", decoded)
	}
	if int64(decoded["note_id"].(float64)) != targetID {
		t.Fatalf("resolved wrong note: %v", decoded)
	}
	if p := decoded["path"].(string); !strings.HasPrefix(p, canonicalTestPath(t, work)) {
		t.Fatalf("resolved path should live in work, got %q", p)
	}

	// A reachable vault without the title is found=false, not an error.
	decoded, code = runWithRegistryCache(t, cache, home, registry, "resolve", "--term", "work:No such note")
	if code != 0 || decoded["found"] != false {
		t.Fatalf("missing title should be found=false: %v", decoded)
	}

	// backlinks on the target (in work) reports the home note as an external inbound ref.
	decoded, code = runWithRegistryCache(t, cache, work, registry, "--vault", "work", "backlinks", "--id", decodeID(t, targetID))
	if code != 0 {
		t.Fatalf("backlinks failed: %v", decoded)
	}
	external := decoded["external"].([]any)
	if len(external) != 1 {
		t.Fatalf("want 1 external backlink, got %v", decoded)
	}
	ext := external[0].(map[string]any)
	if ext["vault"] != "home" || ext["title"] != "Pointer" {
		t.Fatalf("unexpected external backlink: %v", ext)
	}
	if len(decoded["unavailable"].([]any)) != 0 {
		t.Fatalf("both vaults reachable, got unavailable: %v", decoded["unavailable"])
	}
}

// decodeID formats an id for CLI args.
func decodeID(t *testing.T, id int64) string {
	t.Helper()
	return strconv.FormatInt(id, 10)
}

// A --path names its own vault: a note sits directly under <vault>/note/, so the path says which
// vault it belongs to without any search. This is what makes a command addressing a file agree with
// the editor editing it, and it only ever replaces a hard error — a path outside the active vault is
// "not a vault note" today.
func TestPathOutsideTheActiveVaultSelectsItsOwnVault(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	if _, code := runIn(t, home, "new", "--title", "Mine", "--id", "100", "--body", "# Mine\n"); code != 0 {
		t.Fatal("new in the home vault failed")
	}
	if _, code := runIn(t, other, "new", "--title", "Theirs", "--id", "200", "--body", "# Theirs\n"); code != 0 {
		t.Fatal("new in the other vault failed")
	}

	// Active vault is `home`; the path points into `other`.
	notePath := filepath.Join(other, "note", "200.md")
	out, code := runIn(t, home, "meta", "--path", notePath)
	if code != 0 {
		t.Fatalf("meta on another vault's note should work, got code=%d out=%v", code, out)
	}
	if out["title"] != "Theirs" {
		t.Fatalf("the path's own vault should have answered, got %v", out)
	}

	// The sidecar it wrote belongs to that vault, not the active one.
	if _, code := runIn(t, home, "meta", "--path", notePath, "--description", "from outside"); code != 0 {
		t.Fatalf("meta write failed")
	}
	raw, err := os.ReadFile(filepath.Join(other, ".track", "notes", "200.yaml"))
	if err != nil {
		t.Fatalf("read the other vault's sidecar: %v", err)
	}
	if !strings.Contains(string(raw), "from outside") {
		t.Fatalf("the write landed elsewhere: %s", raw)
	}
	if _, err := os.Stat(filepath.Join(home, ".track", "notes", "200.yaml")); !os.IsNotExist(err) {
		t.Fatalf("nothing may be written into the active vault (stat err=%v)", err)
	}
}

// An explicit --vault is a decision; a derived one is an inference. The decision wins.
func TestExplicitVaultFlagBeatsAPathDerivedOne(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	if _, code := runIn(t, other, "new", "--title", "Theirs", "--id", "200", "--body", "# Theirs\n"); code != 0 {
		t.Fatal("new in the other vault failed")
	}
	configPath := filepath.Join(t.TempDir(), "config.yml")
	body := "cache_dir: " + t.TempDir() + "\nvaults:\n  home: " + home + "\n"
	if err := os.WriteFile(configPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRACK_CONFIG", configPath)
	t.Setenv("TRACK_VAULT", "")
	t.Setenv("TRACK_CACHE_DIR", "")

	out, code := capture(t, func() int {
		return Run([]string{"--vault", "home", "meta", "--path", filepath.Join(other, "note", "200.md")})
	})
	if !strings.Contains(out, "not a vault note") {
		t.Fatalf("--vault should have won and refused the foreign path, got %s (code %d)", out, code)
	}
}

// A path that is not in any vault stays the command's error to report, unchanged.
func TestPathInNoVaultIsLeftAlone(t *testing.T) {
	home := t.TempDir()
	loose := filepath.Join(t.TempDir(), "note", "300.md")
	if err := os.MkdirAll(filepath.Dir(loose), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loose, []byte("# Loose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := runIn(t, home, "meta", "--path", loose)
	if code != 1 || !strings.Contains(out["error"].(string), "not a vault note") {
		t.Fatalf("a directory without .track/ is not a vault, got code=%d out=%v", code, out)
	}
}

// A vault is registered under its own name too, so a note there can write [[home:Target]] for a
// note sitting beside it. That is not a cross-vault reference: it resolves locally and its backlink
// is a plain one, not an external edge that the graph would never see.
func TestSelfQualifiedRefStaysLocal(t *testing.T) {
	home := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache") // stable across calls, like a real machine
	registry := map[string]string{"home": home, "work": t.TempDir()}

	decoded, code := runWithRegistryCache(t, cache, home, registry, "new", "--title", "Target note", "--body", "the target")
	if code != 0 {
		t.Fatalf("seed target: %v", decoded)
	}
	targetID := int64(decoded["id"].(float64))
	if _, code := runWithRegistryCache(t, cache, home, registry, "new", "--title", "Pointer", "--body", "see [[home:Target note]]"); code != 0 {
		t.Fatal("seed pointer")
	}

	decoded, code = runWithRegistryCache(t, cache, home, registry, "resolve", "--term", "home:Target note")
	if code != 0 || decoded["found"] != true {
		t.Fatalf("the vault's own name should resolve locally: %v", decoded)
	}
	if _, qualified := decoded["vault"]; qualified {
		t.Fatalf("a self-qualified term is a local hit, not a cross-vault one: %v", decoded)
	}
	if int64(decoded["note_id"].(float64)) != targetID {
		t.Fatalf("resolved wrong note: %v", decoded)
	}

	decoded, code = runWithRegistryCache(t, cache, home, registry, "backlinks", "--id", decodeID(t, targetID))
	if code != 0 {
		t.Fatalf("backlinks failed: %v", decoded)
	}
	backlinks := decoded["backlinks"].([]any)
	if len(backlinks) != 1 || backlinks[0].(map[string]any)["title"] != "Pointer" {
		t.Fatalf("want the pointer as a plain backlink, got %v", decoded)
	}
	if external := decoded["external"].([]any); len(external) != 0 {
		t.Fatalf("the vault's own name must not produce an external backlink, got %v", external)
	}
}
