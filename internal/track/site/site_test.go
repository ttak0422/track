package site

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

// fakeFrontend creates a minimal static-mode frontend build to copy into the site.
func fakeFrontend(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	index := `<!doctype html><head><title>track</title><link rel="icon" type="image/svg+xml" href="/track-icon.svg" data-track-favicon /><script>var t="__TRACK_DEFAULT_THEME__";window.__trackStartPage="__TRACK_START_PAGE__";window.__trackLock="__TRACK_LOCK_KEY__"</script>__TRACK_COLOR_OVERRIDES__</head><body><div id="root"></div></body>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func vaultStore(t *testing.T) (*config.Config, *store.Store) {
	t.Helper()
	vault := t.TempDir()
	cfg := &config.Config{
		VaultDir:          vault,
		DBPath:            filepath.Join(vault, ".track", "index.db"),
		Extensions:        []string{".md"},
		DateFormat:        "2006-01-02",
		JournalDateFormat: "20060102",
	}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return cfg, s
}

func writeVaultNote(t *testing.T, cfg *config.Config, id int64, title, body string) {
	t.Helper()
	path := cfg.NotePath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := note.WriteMetadata(cfg.MetadataPath(id), note.Metadata{Version: note.CurrentMetadataVersion, Title: title, Created: "2026-06-14"}); err != nil {
		t.Fatal(err)
	}
}

// readJSON reads one published data file, named by what it holds ("<out>/data/notes.json"). The bundle
// is locked (lock.go), so the test does what a reader does: take the key the site baked into its page,
// open the published "<name>.bin", and read the JSON that comes out.
func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(readLocked(t, path), &v); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return v
}

func readLocked(t *testing.T, path string) []byte {
	t.Helper()
	published := strings.TrimSuffix(path, ".json") + ".bin"
	// A file of the data bundle lives under the generation the build published (bundlePath finds it);
	// a published asset sits at its own name.
	if strings.Contains(published, string(filepath.Separator)+"data"+string(filepath.Separator)) {
		published = bundlePath(t, published)
	}
	raw, err := os.ReadFile(published)
	if err != nil {
		t.Fatalf("read %s: %v", published, err)
	}
	plain, err := Unlock(pageLockKey(t, siteDirOf(t, published)), raw)
	if err != nil {
		t.Fatalf("unlock %s: %v", published, err)
	}
	return plain
}

// bundlePath resolves "<out>/data/<rest>" — how a caller names a file it wants out of the bundle — to
// where that file is actually published: "<out>/data/<generation>/<rest>". Callers name the file, not the
// deploy, exactly as the frontend does (dataURL adds the generation for them).
func bundlePath(t *testing.T, path string) string {
	t.Helper()
	sep := string(filepath.Separator)
	outDir, rest, ok := strings.Cut(path, sep+"data"+sep)
	if !ok {
		t.Fatalf("%s is not inside a published data bundle", path)
	}
	dataDir := filepath.Join(outDir, "data")
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read %s: %v", dataDir, err)
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("a build publishes exactly one data generation, found %v", entries)
	}
	return filepath.Join(dataDir, entries[0].Name(), rest)
}

// siteDirOf walks up from a published file to the site root — the directory holding the page the key
// was baked into.
func siteDirOf(t *testing.T, path string) string {
	t.Helper()
	for dir := filepath.Dir(path); dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
		if fileExists(filepath.Join(dir, "index.html")) {
			return dir
		}
	}
	t.Fatalf("%s is not inside a published site", path)
	return ""
}

// pageLockKey takes the site's key out of the page it was baked into, the same place the frontend and
// the prerender read it from.
func pageLockKey(t *testing.T, outDir string) []byte {
	t.Helper()
	html, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read page: %v", err)
	}
	m := regexp.MustCompile(`__trackLock="([^"]*)"`).FindStringSubmatch(string(html))
	if m == nil {
		t.Fatalf("page carries no site key:\n%s", html)
	}
	key, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		t.Fatalf("decode key: %v", err)
	}
	return key
}

// TestBuildLocksTheDataBundle covers what the published files are: not readable data. The bundle holds
// binary files under their own names, no plain JSON is left beside them, and a note's title cannot be
// read out of the bytes — the site's key (baked into the page, and what every other test here uses to
// read the bundle) is what turns them back into data.
func TestBuildLocksTheDataBundle(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\ngo to [[Child]]\n")
	writeVaultNote(t, cfg, 200, "Child", "# Child\n\nsecret body text\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	for _, name := range []string{"notes", "graph", "search", "site"} {
		if fileExists(bundlePath(t, filepath.Join(out, "data", name+".json"))) {
			t.Fatalf("%s.json should not be published as readable JSON", name)
		}
		raw, err := os.ReadFile(bundlePath(t, filepath.Join(out, "data", name+".bin")))
		if err != nil {
			t.Fatalf("read %s.bin: %v", name, err)
		}
		for _, leak := range []string{"note_id", "Child", "secret body text"} {
			if strings.Contains(string(raw), leak) {
				t.Fatalf("%s.bin still reads as data (%q):\n%q", name, leak, raw)
			}
		}
	}

	// And the reader's side of the lock works: the key in the page opens the same files.
	search := readJSON[struct {
		Docs []jsonSearchDoc `json:"docs"`
	}](t, filepath.Join(out, "data", "search.json"))
	if len(search.Docs) != 2 {
		t.Fatalf("the unlocked corpus should carry both published notes, got %+v", search.Docs)
	}
}

func TestBuildStaticAppsUsesExplicitAllowlistAndStablePaths(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}
	alpha := []byte("<!doctype html>\x00alpha\n")
	for name, body := range map[string][]byte{"alpha": alpha, "beta": []byte("beta app")} {
		dir := filepath.Join(cfg.VaultDir, "apps", name)
		if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), body, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scripts", "app.js"), []byte("import './style.css';"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scripts", "style.css"), []byte("body { color: red; }"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out := t.TempDir()
	res, err := Build(cfg, s, Options{
		Root: 100, Apps: []string{"alpha"}, AppsBaseURL: "https://tools.example/base/",
	}, fakeFrontend(t), out)
	if err != nil {
		t.Fatalf("build selected app: %v", err)
	}
	if len(res.Apps) != 1 || res.Apps[0] != "alpha" {
		t.Fatalf("result app allowlist = %v", res.Apps)
	}
	got, err := os.ReadFile(filepath.Join(out, "apps", "alpha", "index.html"))
	if err != nil || string(got) != string(alpha) {
		t.Fatalf("selected app bytes = %q, err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(out, "apps", "alpha", "scripts", "style.css")); err != nil {
		t.Fatalf("relative app dependency not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "apps", "beta")); !os.IsNotExist(err) {
		t.Fatalf("unselected app was published: err=%v", err)
	}
	siteInfo := readJSON[struct {
		AppsBaseURL string `json:"apps_base_url"`
	}](t, filepath.Join(out, "data", "site.json"))
	if siteInfo.AppsBaseURL != "https://tools.example/base" {
		t.Fatalf("external apps base URL = %q", siteInfo.AppsBaseURL)
	}

	// Rebuilding the same output without an allowlist removes apps selected by the prior build.
	res, err = Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out)
	if err != nil {
		t.Fatalf("build with default empty allowlist: %v", err)
	}
	if len(res.Apps) != 0 {
		t.Fatalf("default app list should be empty, got %v", res.Apps)
	}
	if _, err := os.Stat(filepath.Join(out, "apps", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("previous app remained after empty allowlist: err=%v", err)
	}
}

func TestBuildStaticAppsRejectsInvalidNamesAndEscapingSymlinks(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}
	appDir := filepath.Join(cfg.VaultDir, "apps", "demo")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "index.html"), []byte("<h1>demo</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(cfg.VaultDir, "secret.txt")
	if err := os.WriteFile(secret, []byte("not an app"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(appDir, "leak.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(cfg, s, Options{Root: 100, Apps: []string{"../secret.txt"}}, fakeFrontend(t), t.TempDir()); err == nil {
		t.Fatal("invalid app name should fail")
	}
	if _, err := Build(cfg, s, Options{Root: 100, Apps: []string{"demo"}}, fakeFrontend(t), t.TempDir()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("escaping app symlink should fail, got %v", err)
	}
}

// TestDataGenerationTracksContent covers the other half of the CDN cache window (ADR 0070): the bundle's
// path is a fingerprint of what it holds, so an edit publishes to a new path — a page from the new deploy
// can never be served a cached copy of the old data — while an unchanged vault republishes to the same
// path, leaving readers' caches valid.
func TestDataGenerationTracksContent(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}
	build := func() string {
		t.Helper()
		out := t.TempDir()
		if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
			t.Fatalf("build: %v", err)
		}
		entries, err := os.ReadDir(filepath.Join(out, "data"))
		if err != nil || len(entries) != 1 {
			t.Fatalf("a build publishes exactly one data generation, got %v (%v)", entries, err)
		}
		return entries[0].Name()
	}

	first := build()
	// Same content, built again: the nonce differs per file, so only fingerprinting the data (not the
	// published bytes) keeps the path — and the reader's cache — stable.
	if again := build(); again != first {
		t.Fatalf("an unchanged vault should republish to the same path, got %s then %s", first, again)
	}

	writeVaultNote(t, cfg, 100, "Home", "# Home\n\nnow with a second line\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("reindex: %v", err)
	}
	if edited := build(); edited == first {
		t.Fatalf("an edit must publish to a new path, still %s", edited)
	}
}

// TestAssetNameTracksContent is the same rule for attachments: a published asset is addressed by its
// contents, so replacing the file publishes it at a new URL — the reader is never served the old image
// from cache under a name that now means something else — and the body reference follows.
func TestAssetNameTracksContent(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\n![pic](assets/pic.png)\n")
	if err := os.MkdirAll(filepath.Join(cfg.VaultDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	picture := filepath.Join(cfg.VaultDir, "assets", "pic.png")

	publishedName := func(png string) string {
		t.Helper()
		if err := os.WriteFile(picture, []byte(png), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := index.New(cfg, s).Full(); err != nil {
			t.Fatalf("index: %v", err)
		}
		out := t.TempDir()
		if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
			t.Fatalf("build: %v", err)
		}
		// The frontend build stub copies an app.js in beside it; the picture is the .png.
		entries, err := os.ReadDir(filepath.Join(out, "assets"))
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".png") {
				name = e.Name()
			}
		}
		if name == "" {
			t.Fatalf("the picture was not published, got %v", entries)
		}
		// The name is opaque, and the note body points at exactly the file that was published.
		if strings.Contains(name, "pic") {
			t.Fatalf("published asset name leaks the source file name: %q", name)
		}
		note := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
		if !strings.Contains(note.Note.Body, "assets/"+name) {
			t.Fatalf("body should reference the published asset %q: %s", name, note.Note.Body)
		}
		return name
	}

	first := publishedName("PNG-BYTES")
	if again := publishedName("PNG-BYTES"); again != first {
		t.Fatalf("an unchanged asset should keep its address, got %s then %s", first, again)
	}
	if edited := publishedName("PNG-BYTES-EDITED"); edited == first {
		t.Fatalf("a replaced asset must publish at a new address, still %s", edited)
	}
}

// TestLockKeySurvivesAnEdit covers the CDN cache window: GitHub Pages serves a page for up to ten
// minutes after the deploy that produced it, so a page in a reader's hands must keep opening freshly
// published data. The key is derived from the site's address alone, so editing the content — here the
// root note's title, which the key used to depend on — leaves it untouched.
func TestLockKeySurvivesAnEdit(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}
	before := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), before); err != nil {
		t.Fatalf("build: %v", err)
	}

	writeVaultNote(t, cfg, 100, "Home, renamed", "# Home\n\nand an edit\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("reindex: %v", err)
	}
	after := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), after); err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	if !bytes.Equal(pageLockKey(t, before), pageLockKey(t, after)) {
		t.Fatalf("editing a note must not change the site key: a page from the earlier deploy could no longer read the data")
	}
	// And the earlier page really can open the later deploy's bundle.
	raw, err := os.ReadFile(bundlePath(t, filepath.Join(after, "data", "notes.bin")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unlock(pageLockKey(t, before), raw); err != nil {
		t.Fatalf("a page from the earlier deploy should still open the current data: %v", err)
	}
}

func TestBuildVaultBundle(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\ngo to [[Child]] and [[Outsider]]\n")
	writeVaultNote(t, cfg, 200, "Child", "# Child\n\nback [[Home]]\n")
	writeVaultNote(t, cfg, 300, "Outsider", "# Outsider\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	res, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(res.Notes) != 2 {
		t.Fatalf("expected 2 published notes, got %v", res.Notes)
	}

	// Frontend copied in, with server-only placeholders substituted.
	if !fileExists(filepath.Join(out, "index.html")) || !fileExists(filepath.Join(out, "assets", "app.js")) {
		t.Fatalf("frontend not copied into site")
	}
	indexHTML, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if strings.Contains(string(indexHTML), "__TRACK_") {
		t.Fatalf("index.html still has unsubstituted placeholders:\n%s", indexHTML)
	}
	// The root's published id is baked in so the static site redirects to the start page on launch.
	if !strings.Contains(string(indexHTML), `window.__trackStartPage="`+PublishID(100)+`"`) {
		t.Fatalf("index.html should inject the root start page id:\n%s", indexHTML)
	}

	// notes.json holds the published set only.
	notes := readJSON[struct {
		Notes []jsonSearchResult `json:"notes"`
	}](t, filepath.Join(out, "data", "notes.json"))
	if len(notes.Notes) != 2 {
		t.Fatalf("notes.json should list 2 notes, got %d", len(notes.Notes))
	}

	// Root note: body keeps wiki links for the frontend; out-of-set note not in graph.
	root := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	if !strings.Contains(root.Note.Body, "[[Child]]") {
		t.Fatalf("root body should keep wiki links: %q", root.Note.Body)
	}
	// The published note carries the opaque slug, never the timestamp id or source path.
	if root.Note.NoteID != PublishID(100) || root.Note.Path != "" || root.Note.CopyPath != "" {
		t.Fatalf("note should publish the slug and drop the path: %+v", root.Note)
	}
	// Its dates are published like the live server's: the sidecar string verbatim and the file mtime.
	if root.Note.Created != "2026-06-14" || root.Note.Updated == 0 {
		t.Fatalf("note should publish its dates: %+v", root.Note)
	}

	// Child note has a backlink from Home.
	child := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(200)+".json"))
	if len(child.Backlinks) != 1 || child.Backlinks[0].NoteID != PublishID(100) {
		t.Fatalf("child should have a backlink from 100, got %v", child.Backlinks)
	}

	// graph.json: edge 100->200 present; nothing references 300 (out of set).
	graph := readJSON[struct {
		Graph jsonGraph `json:"graph"`
	}](t, filepath.Join(out, "data", "graph.json"))
	if !hasEdge(graph.Graph.Edges, 100, 200) {
		t.Fatalf("graph missing edge 100->200: %+v", graph.Graph.Edges)
	}
	// Public nodes each have one in-set outgoing link. Neither score includes Outsider.
	for _, n := range graph.Graph.Nodes {
		if n.NoteID == PublishID(300) {
			t.Fatal("out-of-set node published")
		}
		if n.Size != 2 || n.AreaScore != 1.8 {
			t.Fatalf("public-only grade/area = %d/%g, want 2/1.8", n.Size, n.AreaScore)
		}
	}

	// resolve.json maps titles to published notes only.
	resolve := readJSON[map[string]jsonRef](t, filepath.Join(out, "data", "resolve.json"))
	if resolve["Child"].NoteID != PublishID(200) {
		t.Fatalf("resolve[Child] should be 200, got %v", resolve["Child"])
	}
	if _, ok := resolve["Outsider"]; ok {
		t.Fatalf("out-of-set note should not be resolvable")
	}

	// site.json names the entry note; the calendar stays opt-in and defaults off.
	site := readJSON[jsonSite](t, filepath.Join(out, "data", "site.json"))
	if site.Root != PublishID(100) || site.Title != "Home" || site.Calendar {
		t.Fatalf("unexpected site.json: %+v", site)
	}
}

// TestBuildPublishesJournals covers the calendar's SSG source: journal notes live under journal/, not
// note/, so Build must resolve each selected id's path by its indexed file kind.
func TestBuildPublishesJournals(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\nsee [[20260701]]\n")
	if err := os.MkdirAll(cfg.JournalDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.JournalPath("20260701"), []byte("# day\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Journal sidecars written before the indexer skipped them may carry Days; the bundle must still
	// publish the journal without activity days, matching the live index.
	if err := note.WriteMetadata(
		cfg.MetadataPath(20260701),
		note.Metadata{
			Version: note.CurrentMetadataVersion,
			Title:   "20260701",
			Tags:    []string{"journal"},
			Days:    []string{"2026-07-01"},
		},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{20260701}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build with a journal in the set: %v", err)
	}

	notes := readJSON[struct {
		Notes []jsonSearchResult `json:"notes"`
	}](t, filepath.Join(out, "data", "notes.json"))
	var journal *jsonSearchResult
	for i := range notes.Notes {
		if notes.Notes[i].Title == "20260701" {
			journal = &notes.Notes[i]
		}
	}
	if journal == nil || journal.FileKind != "journal" {
		t.Fatalf("published journal should keep its kind and title, got %+v", notes.Notes)
	}
	if len(journal.Days) != 0 {
		t.Fatalf("a journal must publish no activity days, got %v", journal.Days)
	}
}

// TestBuildPublishesActivityDays covers the calendar's static data: notes.json carries each note's
// sidecar activity days so the published calendar can derive its per-day note lists.
func TestBuildPublishesActivityDays(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	if err := note.WriteMetadata(
		cfg.MetadataPath(100),
		note.Metadata{Version: note.CurrentMetadataVersion, Title: "Home", Days: []string{"2026-07-03", "2026-07-05"}},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, Calendar: true}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	notes := readJSON[struct {
		Notes []jsonSearchResult `json:"notes"`
	}](t, filepath.Join(out, "data", "notes.json"))
	if len(notes.Notes) != 1 || len(notes.Notes[0].Days) != 2 || notes.Notes[0].Days[0] != "2026-07-03" {
		t.Fatalf("notes.json should carry activity days, got %+v", notes.Notes)
	}
	site := readJSON[jsonSite](t, filepath.Join(out, "data", "site.json"))
	if !site.Calendar {
		t.Fatalf("Options.Calendar should surface in site.json, got %+v", site)
	}
}

// TestBuildPublishesFlags pins the note-flags half of the static export: flags are author metadata
// (unlike the reading milestones, which stay per-visitor and are deliberately stripped), so a flagged
// note's stamp and badges must draw on the published site. The note JSON carries them through
// jsonSearchResult (embedded by jsonNoteDetail), notes.json carries them on the listing, and every
// reference — backlinks, trail, children, resolve — carries them through jsonRef.
func TestBuildPublishesFlags(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Deprecated", "# Deprecated\n\nsee [[Fresh]]\n")
	if err := note.WriteMetadata(
		cfg.MetadataPath(100),
		note.Metadata{Version: note.CurrentMetadataVersion, Title: "Deprecated", Created: "2026-06-14", Flags: []string{"DEPRECATED"}},
	); err != nil {
		t.Fatal(err)
	}
	writeVaultNote(t, cfg, 200, "Fresh", "# Fresh\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	// notes.json: the flagged note lists with its flags, the unflagged note omits the field.
	notes := readJSON[struct {
		Notes []jsonSearchResult `json:"notes"`
	}](t, filepath.Join(out, "data", "notes.json"))
	byID := map[string]jsonSearchResult{}
	for _, n := range notes.Notes {
		byID[n.NoteID] = n
	}
	if got := byID[PublishID(100)].Flags; !reflect.DeepEqual(got, []string{"DEPRECATED"}) {
		t.Fatalf("notes.json should carry flags on the flagged note, got %v", got)
	}
	if got := byID[PublishID(200)].Flags; len(got) != 0 {
		t.Fatalf("notes.json should omit flags on an unflagged note, got %v", got)
	}

	// Note detail: the flagged note's own JSON carries flags; the unflagged note's does not.
	flagged := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	if got := flagged.Note.Flags; !reflect.DeepEqual(got, []string{"DEPRECATED"}) {
		t.Fatalf("note detail should carry flags, got %v", got)
	}
	// Smoke check at the wire level: the unlocked bundle byte for the flagged note really has the
	// field, so a frontend reading raw JSON sees it.
	if raw := string(readLocked(t, filepath.Join(out, "data", "note", PublishID(100)+".json"))); !strings.Contains(raw, `"flags":["DEPRECATED"]`) {
		t.Fatalf("published note JSON should contain %q, got:\n%s", `"flags":["DEPRECATED"]`, raw)
	}
	unflagged := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(200)+".json"))
	if got := unflagged.Note.Flags; len(got) != 0 {
		t.Fatalf("unflagged note detail should omit flags, got %v", got)
	}

	// Backlinks: Deprecated links to Fresh, so Fresh's backlinks carry a ref to the flagged note that
	// itself carries the flag — the badge draws on the published backlinks list.
	if len(unflagged.Backlinks) != 1 || unflagged.Backlinks[0].NoteID != PublishID(100) {
		t.Fatalf("Fresh should have one backlink from Deprecated, got %v", unflagged.Backlinks)
	}
	if got := unflagged.Backlinks[0].Flags; !reflect.DeepEqual(got, []string{"DEPRECATED"}) {
		t.Fatalf("backlink ref should carry the flagged note's flags, got %v", got)
	}

	// resolve.json maps keys through jsonRef too, so a title resolution badged the same way.
	resolve := readJSON[map[string]jsonRef](t, filepath.Join(out, "data", "resolve.json"))
	if got := resolve["Deprecated"].Flags; !reflect.DeepEqual(got, []string{"DEPRECATED"}) {
		t.Fatalf("resolve ref should carry flags, got %v", got)
	}
	if got := resolve["Fresh"].Flags; len(got) != 0 {
		t.Fatalf("resolve ref should omit flags on an unflagged note, got %v", got)
	}
}

// TestBuildListsByRecency pins the shared note-list order in the bundle: notes.json and each note's
// backlinks list most recently updated first, matching the live server, so the published calendar,
// day pages, and backlinks read in the same order as the workspace.
func TestBuildListsByRecency(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Old", "# Old\n\n[[Target]]\n")
	writeVaultNote(t, cfg, 200, "New", "# New\n\n[[Target]]\n")
	writeVaultNote(t, cfg, 300, "Target", "# Target\n")
	base := time.Now().Add(-time.Hour)
	for id, offset := range map[int64]time.Duration{100: 0, 200: 2 * time.Minute, 300: time.Minute} {
		if err := os.Chtimes(cfg.NotePath(id), base.Add(offset), base.Add(offset)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 300, IDs: []int64{100, 200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	notes := readJSON[struct {
		Notes []jsonSearchResult `json:"notes"`
	}](t, filepath.Join(out, "data", "notes.json"))
	titles := make([]string, 0, len(notes.Notes))
	for _, n := range notes.Notes {
		titles = append(titles, n.Title)
	}
	if len(titles) != 3 || titles[0] != "New" || titles[1] != "Target" || titles[2] != "Old" {
		t.Fatalf("notes.json should list most recently updated first, got %v", titles)
	}

	target := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(300)+".json"))
	if len(target.Backlinks) != 2 || target.Backlinks[0].Title != "New" || target.Backlinks[1].Title != "Old" {
		t.Fatalf("backlinks should list most recently updated first, got %+v", target.Backlinks)
	}
}

// TestBuildPublishesSearchCorpus pins the full-text half of the published search. The property that
// matters is exposure: the corpus must be byte-identical to the body already published in
// note/<slug>.json, so it can never become the one file in the built site that hands out what the
// rest of it hides — an original asset file name, an internal note id, or an unpublished note.
func TestBuildPublishesSearchCorpus(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\nthe quick brown fox ![](assets/private-name.png)\n")
	writeVaultNote(t, cfg, 200, "Secret", "# Secret\n\nunpublished text\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	corpus := readJSON[struct {
		Docs []jsonSearchDoc `json:"docs"`
	}](t, filepath.Join(out, "data", "search.json"))
	bodies := map[string]string{}
	for _, d := range corpus.Docs {
		bodies[d.NoteID] = d.Body
	}
	if len(bodies) != 1 {
		t.Fatalf("search.json should hold the published set only, got %v", bodies)
	}
	// The corpus body is the published body, not the source: same text as note/<slug>.json.
	published := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	if bodies[PublishID(100)] != published.Note.Body {
		t.Fatalf("corpus body should equal the published body:\n corpus: %q\n note:   %q", bodies[PublishID(100)], published.Note.Body)
	}
	if !strings.Contains(bodies[PublishID(100)], "quick brown fox") {
		t.Fatalf("search.json should carry the note's text, got %q", bodies[PublishID(100)])
	}
	// Which means it cannot leak what the rest of the bundle hides.
	if strings.Contains(bodies[PublishID(100)], "private-name") {
		t.Fatalf("search.json leaked the source asset name: %q", bodies[PublishID(100)])
	}
	if _, ok := bodies["100"]; ok {
		t.Fatalf("search.json should key by publish slug, got %v", bodies)
	}
}

// TestBuildOrdersSearchCorpusLikeTheEngine pins the corpus order: a body search returns hits most
// recently updated first and breaks a tie by *highest* id (search.Sort), which is the opposite of
// the note listing's tie-break. The client keeps the file's order, so the file has to carry it.
func TestBuildOrdersSearchCorpusLikeTheEngine(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Root", "# Root\n\n[[Tie A]] [[Tie B]] [[Newer]]\n")
	writeVaultNote(t, cfg, 200, "Tie A", "# Tie A\n")
	writeVaultNote(t, cfg, 300, "Tie B", "# Tie B\n")
	writeVaultNote(t, cfg, 400, "Newer", "# Newer\n")
	base := time.Now().Add(-time.Hour)
	// 200 and 300 share an mtime, so only the id tie-break can order them.
	for id, offset := range map[int64]time.Duration{100: 0, 200: time.Minute, 300: time.Minute, 400: 2 * time.Minute} {
		if err := os.Chtimes(cfg.NotePath(id), base.Add(offset), base.Add(offset)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200, 300, 400}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	corpus := readJSON[struct {
		Docs []jsonSearchDoc `json:"docs"`
	}](t, filepath.Join(out, "data", "search.json"))
	got := make([]string, 0, len(corpus.Docs))
	for _, d := range corpus.Docs {
		got = append(got, d.NoteID)
	}
	want := []string{PublishID(400), PublishID(300), PublishID(200), PublishID(100)}
	if len(got) != len(want) {
		t.Fatalf("search.json should carry every published note, got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			// 300 before 200 is the point: the notes.json listing puts them the other way round.
			t.Fatalf("search.json order should be the engine's (mtime desc, id desc), got %v want %v", got, want)
		}
	}
}

// TestBuildRewritesChartNoteRefs pins the published-chart provenance contract: a chart datum's "note"
// reference (a vault note id) becomes the note's opaque publish slug, and a reference to a note
// outside the published set is dropped — the static site never navigates to a hidden internal id.
func TestBuildRewritesChartNoteRefs(t *testing.T) {
	cfg, s := vaultStore(t)
	body := "# Chart\n\n```viewspec\n" +
		`{"version":2,"mark":"line","title":"T",` +
		`"data":{"kind":"metric","records":[{"name":"m","time":"d1","value":1},{"name":"m","time":"d2","value":2}]},` +
		`"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]},` +
		`"overlays":[{"kind":"event","records":[` +
		`{"time":"d1","title":"linked","note":"200"},` +
		`{"time":"d2","title":"hidden","note":"999"}]}]}` +
		"\n```\n"
	writeVaultNote(t, cfg, 100, "Chart", body)
	writeVaultNote(t, cfg, 200, "Cited", "# Cited\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	page := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	if !strings.Contains(page.Note.Body, "```echarts") {
		t.Fatalf("viewspec fence should resolve: %s", page.Note.Body)
	}
	if !strings.Contains(page.Note.Body, `"note":"`+PublishID(200)+`"`) {
		t.Fatalf("published note ref should become its slug: %s", page.Note.Body)
	}
	if strings.Contains(page.Note.Body, "200") && strings.Contains(page.Note.Body, `"note":"200"`) {
		t.Fatalf("internal id must not leak: %s", page.Note.Body)
	}
	if strings.Contains(page.Note.Body, "999") {
		t.Fatalf("unpublished note ref should be dropped: %s", page.Note.Body)
	}
}

// TestBuildRewritesSpecAssetNoteRefs pins the same provenance contract for the isolated
// .viewspec.json asset path: the published .echarts.json carries publish slugs, never internal ids.
func TestBuildRewritesSpecAssetNoteRefs(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Chart", "# Chart\n\n![chart](assets/c.viewspec.json)\n")
	writeVaultNote(t, cfg, 200, "Cited", "# Cited\n")
	spec := `{"version":2,"mark":"line","title":"T",` +
		`"data":{"kind":"metric","records":[{"name":"m","time":"d1","value":1},{"name":"m","time":"d2","value":2}]},` +
		`"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]},` +
		`"overlays":[{"kind":"event","records":[` +
		`{"time":"d1","title":"linked","note":"200"},` +
		`{"time":"d2","title":"hidden","note":"999"}]}]}`
	if err := os.MkdirAll(filepath.Join(cfg.VaultDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.VaultDir, "assets", "c.viewspec.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	// The published name addresses the source spec's contents, and the option is locked like the data
	// bundle, so reading it takes the site's key.
	specName := newAssetNamer().name(filepath.Join(cfg.VaultDir, "assets"), "c.viewspec.json")
	opt := string(readLocked(t, filepath.Join(out, "assets", specName)))
	if !strings.Contains(opt, `"note":"`+PublishID(200)+`"`) {
		t.Fatalf("published note ref should become its slug: %s", opt)
	}
	if strings.Contains(opt, `"note":"200"`) || strings.Contains(opt, "999") {
		t.Fatalf("internal id must not leak from a spec asset: %s", opt)
	}
}

// TestBuildWritesPerNoteOGP pins the SSG's per-page OGP: every published note gets a real
// notes/<slug>/index.html carrying its own og:title/og:description, absolute og:url/og:image are gated
// on --base-url, and the root index.html previews the start note.
func TestBuildWritesPerNoteOGP(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home Page", "# Home Page\n\nlanding\n")
	if err := note.WriteMetadata(
		cfg.MetadataPath(200),
		note.Metadata{Version: note.CurrentMetadataVersion, Title: "Child Page", Description: "a child summary", Image: "assets/cover.png"},
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.NotePath(200), []byte("# Child Page\n\nchild body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	// Without --base-url: relative-safe tags only, no absolute og:url/og:image.
	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}
	childPath := filepath.Join(out, "notes", PublishID(200), "index.html")
	child, err := os.ReadFile(childPath)
	if err != nil {
		t.Fatalf("per-note page not written: %v", err)
	}
	page := string(child)
	if !strings.Contains(page, `<meta property="og:title" content="Child Page">`) {
		t.Fatalf("child page missing og:title: %s", page)
	}
	if !strings.Contains(page, `<meta property="og:description" content="a child summary">`) {
		t.Fatalf("child page missing og:description: %s", page)
	}
	if !strings.Contains(page, `<meta property="og:type" content="article">`) {
		t.Fatalf("child page missing og:type=article: %s", page)
	}
	if !strings.Contains(page, `<meta property="og:site_name" content="Home Page">`) {
		t.Fatalf("child page missing og:site_name (root title): %s", page)
	}
	if !strings.Contains(page, `content="summary_large_image"`) {
		t.Fatalf("a note with an image should use twitter summary_large_image: %s", page)
	}
	if strings.Contains(page, "og:url") || strings.Contains(page, "og:image") {
		t.Fatalf("absolute tags must be omitted without --base-url: %s", page)
	}
	// The root index.html previews the start note.
	rootHTML, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if !strings.Contains(string(rootHTML), `<meta property="og:title" content="Home Page">`) {
		t.Fatalf("root index.html should carry the start note's og:title: %s", rootHTML)
	}

	// With --base-url: absolute og:url and og:image are emitted.
	out2 := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}, BaseURL: "https://example.com/site/"}, fakeFrontend(t), out2); err != nil {
		t.Fatalf("build with base url: %v", err)
	}
	child2, _ := os.ReadFile(filepath.Join(out2, "notes", PublishID(200), "index.html"))
	page2 := string(child2)
	if !strings.Contains(page2, `<meta property="og:url" content="https://example.com/site/notes/`+PublishID(200)+`/">`) {
		t.Fatalf("with base url, child page should carry an absolute og:url: %s", page2)
	}
	coverName := newAssetNamer().name(filepath.Join(cfg.VaultDir, "assets"), "cover.png")
	if !strings.Contains(page2, `<meta property="og:image" content="https://example.com/site/assets/`+coverName+`">`) {
		t.Fatalf("with base url, child page should carry an absolute og:image: %s", page2)
	}
}

func TestBuildWritesSitemapForPublishedPages(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNoteMeta(t, cfg, 100, "# Home\n", note.Metadata{Title: "Home", Tags: []string{"docs"}, Days: []string{"2026-07-01"}})
	writeVaultNoteMeta(t, cfg, 200, "# Child\n\n- [ ] planned [due:2026-07-08]\n", note.Metadata{
		Title: "Child", Tags: []string{"docs/guide"}, Slug: "legacy-child", Days: []string{"2026-07-02"},
	})
	writeVaultNoteMeta(t, cfg, 300, "# Other\n", note.Metadata{Title: "Other"})
	for id, stamp := range map[int64]time.Time{
		100: time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC),
		200: time.Date(2026, 7, 2, 11, 0, 0, 0, time.UTC),
		300: time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC),
	} {
		if err := os.Chtimes(cfg.NotePath(id), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{
		Root: 100, IDs: []int64{200, 300}, Calendar: true, BaseURL: "https://example.com/track/",
	}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	var sitemap struct {
		URLs []struct {
			Loc     string `xml:"loc"`
			Lastmod string `xml:"lastmod"`
		} `xml:"url"`
	}
	raw, err := os.ReadFile(filepath.Join(out, "sitemap.xml"))
	if err != nil {
		t.Fatalf("read sitemap: %v", err)
	}
	if err := xml.Unmarshal(raw, &sitemap); err != nil {
		t.Fatalf("parse sitemap: %v\n%s", err, raw)
	}

	base := "https://example.com/track"
	want := map[string]string{
		base + "/":                              "2026-07-01T10:00:00Z",
		base + "/notes/" + PublishID(100) + "/": "2026-07-01T10:00:00Z",
		base + "/notes/legacy-child/":           "2026-07-02T11:00:00Z",
		base + "/notes/" + PublishID(300) + "/": "2026-07-03T12:00:00Z",
		base + "/graph/":                        "",
		base + "/empty/":                        "",
		base + "/calendar/":                     "",
		base + "/day/2026-07-01/":               "",
		base + "/day/2026-07-02/":               "",
		base + "/day/2026-07-08/":               "",
		base + "/tags/docs/":                    "",
		base + "/tags/docs/guide/":              "",
	}
	got := make(map[string]string, len(sitemap.URLs))
	for _, entry := range sitemap.URLs {
		got[entry.Loc] = entry.Lastmod
	}
	if len(got) != len(want) {
		t.Fatalf("sitemap URL count = %d, want %d: %v", len(got), len(want), got)
	}
	for loc, lastmod := range want {
		if got[loc] != lastmod {
			t.Errorf("sitemap %s lastmod = %q, want %q", loc, got[loc], lastmod)
		}
	}
	for _, forbidden := range []string{"/tasks/", "/assets/", "/data/", ".bin"} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("sitemap must not list %q: %s", forbidden, raw)
		}
	}
	if !fileExists(filepath.Join(out, "notes", "legacy-child", "index.html")) {
		t.Fatal("pinned slug page was not written")
	}

	robots, err := os.ReadFile(filepath.Join(out, "robots.txt"))
	if err != nil {
		t.Fatalf("read robots.txt: %v", err)
	}
	if string(robots) != "User-agent: *\nSitemap: https://example.com/track/sitemap.xml\n" {
		t.Fatalf("robots.txt = %q", robots)
	}
}

func TestBuildSkipsSitemapWithoutBaseURL(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNoteMeta(t, cfg, 100, "# Home\n", note.Metadata{Title: "Home"})
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}
	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}
	for _, name := range []string{"sitemap.xml", "robots.txt"} {
		if fileExists(filepath.Join(out, name)) {
			t.Fatalf("%s should be omitted when no absolute base URL is configured", name)
		}
	}
}

func TestBuildRejectsInvalidBaseURL(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNoteMeta(t, cfg, 100, "# Home\n", note.Metadata{Title: "Home"})
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}
	for _, baseURL := range []string{"example.com/site", "https://example.com/site?preview=1", "ftp://example.com/site"} {
		_, err := Build(cfg, s, Options{Root: 100, BaseURL: baseURL}, fakeFrontend(t), t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "base-url") {
			t.Errorf("Build(%q) error = %v, want a base-url validation error", baseURL, err)
		}
	}
}

func TestBuildRequiresRoot(t *testing.T) {
	cfg, s := vaultStore(t)
	if _, err := Build(cfg, s, Options{}, fakeFrontend(t), t.TempDir()); err == nil {
		t.Fatalf("expected error when root is missing")
	}
}

// A whole-line inline field is data that belongs in the prose (ADR 0032): a journal's "weight:: 68.2" is
// a line of the journal. It is indexed as a property AND published as the line the author wrote — the
// body is never edited on its way to a reader.
func TestBuildKeepsInlineFieldLinesInProse(t *testing.T) {
	cfg, s := vaultStore(t)
	body := "# Weight log\n\nMorning check-in.\n\nweight:: 68.2\n\nMet with [owner:: [[Ada]]] later.\n"
	writeVaultNote(t, cfg, 100, "Weight log", body)
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	root := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	if !strings.Contains(root.Note.Body, "weight:: 68.2") {
		t.Errorf("the field line must render as the prose it is:\n%s", root.Note.Body)
	}
	if props := root.Note.Props; len(props) != 2 || props[0].Key != "weight" || props[1].Key != "owner" {
		t.Errorf("and still be indexed as properties: %+v", props)
	}
}

func hasEdge(edges []jsonGraphEdge, src, dst int64) bool {
	return hasSlugEdge(edges, PublishID(src), PublishID(dst))
}

func hasSlugEdge(edges []jsonGraphEdge, src, dst string) bool {
	for _, e := range edges {
		if e.SourceID == src && e.TargetID == dst {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestBuildRendersViewSpecFences verifies the note-embedded chart path: a valid ```viewspec block is
// replaced by a fenced ```echarts block carrying its resolved option (data.source read from the
// vault's data/), and a broken block publishes an inline error plus its source instead of failing the
// build.
func TestBuildRendersViewSpecFences(t *testing.T) {
	cfg, s := vaultStore(t)
	if err := os.MkdirAll(cfg.DataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	jsonl := "{\"version\":1,\"name\":\"pi\",\"time\":\"01\",\"value\":3}\n{\"version\":1,\"name\":\"pi\",\"time\":\"02\",\"value\":7}\n"
	if err := os.WriteFile(filepath.Join(cfg.DataDir(), "metrics.jsonl"), []byte(jsonl), 0o644); err != nil {
		t.Fatal(err)
	}
	body := "# Charts\n\n```viewspec\n" +
		`{"version":2,"mark":"line","title":"PI","data":{"kind":"metric","source":"metrics.jsonl"},"encoding":{"x":{"field":"time"},"y":[{"field":"value"}]}}` +
		"\n```\n\n```viewspec\n{\"version\":2,\"mark\":\"pie\"}\n```\n\nafter\n"
	writeVaultNote(t, cfg, 100, "Charts", body)
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	note := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	if strings.Contains(note.Note.Body, "```viewspec") {
		t.Fatalf("viewspec fences should be replaced:\n%s", note.Note.Body)
	}
	// The valid block became a fenced echarts block carrying the resolved option inline.
	if !strings.Contains(note.Note.Body, "```echarts\n") {
		t.Fatalf("body should carry a resolved echarts block:\n%s", note.Note.Body)
	}
	if !strings.Contains(note.Note.Body, `"text":"PI"`) || !strings.Contains(note.Note.Body, `"data":["01","02"]`) {
		t.Fatalf("resolved option should inline the chart data:\n%s", note.Note.Body)
	}
	// The broken block shows an error at its position and keeps the source, and the page still built.
	if !strings.Contains(note.Note.Body, "> View Spec error:") || !strings.Contains(note.Note.Body, "```json") {
		t.Fatalf("broken spec should publish an inline error with its source:\n%s", note.Note.Body)
	}
	if !strings.Contains(note.Note.Body, "after") {
		t.Fatalf("content after the fences should survive:\n%s", note.Note.Body)
	}
}

// TestBuildPublishesProps covers the vault front-end's property flattening: sidecar props (via the
// metadata) and inline body fields both land in the published note JSON.
func TestBuildPublishesProps(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\nstatus:: draft\n")
	if err := note.WriteMetadata(cfg.MetadataPath(100), note.Metadata{
		Title: "Home",
		Props: map[string]any{"rating": 8},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}
	root := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	props := root.Note.Props
	if len(props) != 2 || props[0].Key != "rating" || props[0].Type != "number" ||
		props[1].Key != "status" || props[1].Value != "draft" {
		t.Fatalf("props = %+v", props)
	}
}

func TestPinnedSlugKeepsAPublishedURL(t *testing.T) {
	// A note imported from an already-published directory keeps whatever address it is reachable at;
	// without pinning, its new note id would derive a different slug and every existing link to it
	// would 404.
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\nsee [[Guide]]\n")
	writeVaultNote(t, cfg, 200, "Guide", "# Guide\n")
	const pinned = "LegacyGuideSlug0000000"
	meta, _, err := note.ReadMetadata(cfg.MetadataPath(200))
	if err != nil {
		t.Fatal(err)
	}
	meta.Slug = pinned
	if err := note.WriteMetadata(cfg.MetadataPath(200), meta); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, fakeFrontend(t), out); err != nil {
		t.Fatalf("build: %v", err)
	}

	// The page, its data file, and the link pointing at it all use the pinned address.
	if !fileExists(bundlePath(t, filepath.Join(out, "data", "note", pinned+".bin"))) {
		t.Fatalf("pinned slug should name the note's data file")
	}
	if fileExists(bundlePath(t, filepath.Join(out, "data", "note", PublishID(200)+".bin"))) {
		t.Fatalf("the id-derived slug must not be published alongside the pinned one")
	}
	// The listing and the link-resolution map — the two places a reader reaches the note through —
	// both address it by the pinned slug.
	for _, name := range []string{"notes.json", "resolve.json"} {
		raw := readLocked(t, filepath.Join(out, "data", name))
		if !strings.Contains(string(raw), pinned) {
			t.Fatalf("%s should address the pinned note by its pinned slug:\n%s", name, raw)
		}
		if strings.Contains(string(raw), PublishID(200)) {
			t.Fatalf("%s still carries the id-derived slug:\n%s", name, raw)
		}
	}
}

// TestBuildPublishesSiteIcon covers the site icon (config web.icon): the vault file publishes under
// the fixed name icon.<ext> at the site root, site.json names it for the frontend's brand mark, and
// every emitted page's favicon link points at it instead of the built-in mark.
func TestBuildPublishesSiteIcon(t *testing.T) {
	cfg, s := vaultStore(t)
	cfg.WebIcon = "assets/logo.png"
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	writeVaultNote(t, cfg, 200, "Child", "# Child\n")
	if err := os.MkdirAll(filepath.Join(cfg.VaultDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.VaultDir, "assets", "logo.png"), []byte("png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	// A stray icon.png in the frontend build must not clobber the vault icon (it is copied after
	// copyTree).
	frontend := fakeFrontend(t)
	if err := os.WriteFile(filepath.Join(frontend, "icon.png"), []byte("stray"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	if _, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, frontend, out); err != nil {
		t.Fatalf("build: %v", err)
	}

	if raw, err := os.ReadFile(filepath.Join(out, "icon.png")); err != nil || string(raw) != "png-bytes" {
		t.Fatalf("icon.png should be the vault icon file, got %q, %v", raw, err)
	}
	site := readJSON[jsonSite](t, filepath.Join(out, "data", "site.json"))
	if site.Icon != "icon.png" {
		t.Fatalf("site.json should name the published icon, got %+v", site)
	}
	for _, rel := range []string{"index.html", filepath.Join("notes", PublishID(200), "index.html")} {
		raw, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `href="/icon.png"`) {
			t.Fatalf("%s favicon should point at the site icon:\n%s", rel, raw)
		}
		if strings.Contains(string(raw), `href="/track-icon.svg"`) || strings.Contains(string(raw), `href="/track-icon-dark.svg"`) {
			t.Fatalf("%s still carries the built-in favicon:\n%s", rel, raw)
		}
	}
}

// A configured icon that is missing fails the build rather than publishing a brand-less site.
func TestBuildMissingSiteIconFails(t *testing.T) {
	cfg, s := vaultStore(t)
	cfg.WebIcon = "assets/nope.png"
	writeVaultNote(t, cfg, 100, "Home", "# Home\n")
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatalf("index: %v", err)
	}

	_, err := Build(cfg, s, Options{Root: 100}, fakeFrontend(t), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "web.icon") {
		t.Fatalf("a missing web.icon must fail the build naming the key, got %v", err)
	}
}

// swapFavicon keeps the href's directory prefix — the Vite base the frontend was built with — and
// swaps only the file name; without an icon or a favicon link it leaves the shell alone.
func TestSwapFavicon(t *testing.T) {
	cases := []struct {
		name, tmpl, icon, want string
	}{
		{
			"root base",
			`<head><link rel="icon" type="image/svg+xml" href="/track-icon.svg" /></head>`,
			"icon.png",
			`<head><link rel="icon" href="/icon.png" /></head>`,
		},
		{
			"subpath base survives",
			`<head><link rel="icon" type="image/svg+xml" href="/track/track-icon.svg" /></head>`,
			"icon.svg",
			`<head><link rel="icon" href="/track/icon.svg" /></head>`,
		},
		{
			"no icon is a no-op",
			`<head><link rel="icon" href="/track-icon.svg" /></head>`,
			"",
			`<head><link rel="icon" href="/track-icon.svg" /></head>`,
		},
		{
			"no favicon link is a no-op",
			`<head><title>t</title></head>`,
			"icon.png",
			`<head><title>t</title></head>`,
		},
	}
	for _, c := range cases {
		if got := swapFavicon(c.tmpl, c.icon); got != c.want {
			t.Errorf("%s: swapFavicon = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMetricsDashboardSnapshot(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "m.jsonl"), []byte("{\"name\":\"m\",\"time\":\"2026-10-01\",\"value\":1}\n"), 0600)
	body := "```metrics-dashboard\n" + `{"title":"Saved","panels":[{"type":"timeseries","title":"Level","datasource":{"type":"track","uid":"m.jsonl"},"targets":[{"expr":"m"}]}]}` + "\n```\n"
	got := resolveMetricsDashboardBlocks(body, dir, func(s string) (string, bool) { return "", false })
	if !strings.Contains(got, "```metrics-snapshot") || !strings.Contains(got, `"points":1`) || strings.Contains(got, "```metrics-dashboard") {
		t.Fatalf("snapshot: %s", got)
	}
	bad := resolveMetricsDashboardBlocks("```metrics-dashboard\n{}\n```", dir, func(s string) (string, bool) { return "", false })
	if !strings.Contains(bad, "Metrics dashboard error:") {
		t.Fatalf("bad snapshot: %s", bad)
	}
}

// A private-only graph edit must not change any decoded public data or its generation.
func TestPublishedGraphIgnoresPrivateLinks(t *testing.T) {
	cfg, st := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Public Home", "[[Public Child]]")
	writeVaultNote(t, cfg, 200, "Public Child", "[[Public Home]]")
	writeVaultNote(t, cfg, 300, "PRIVATE_A", "PRIVATE_BODY_A [[PRIVATE_B]]")
	writeVaultNote(t, cfg, 400, "PRIVATE_B", "PRIVATE_BODY_B [[PRIVATE_A]] [[PRIVATE_C]] [[PRIVATE_D]]")
	writeVaultNote(t, cfg, 500, "PRIVATE_C", "PRIVATE_BODY_C")
	writeVaultNote(t, cfg, 600, "PRIVATE_D", "PRIVATE_BODY_D")
	frontend := fakeFrontend(t)
	build := func() (map[string]string, string, float64) {
		t.Helper()
		if _, err := index.New(cfg, st).Full(); err != nil {
			t.Fatal(err)
		}
		live, err := st.FullGraph()
		if err != nil {
			t.Fatal(err)
		}
		var liveArea float64
		for _, node := range live.Nodes {
			if node.NoteID == 100 {
				liveArea = node.AreaScore
			}
		}
		out := t.TempDir()
		if _, err := Build(cfg, st, Options{Root: 100, IDs: []int64{200}}, frontend, out); err != nil {
			t.Fatal(err)
		}
		graph := readJSON[struct {
			Graph jsonGraph `json:"graph"`
		}](t, filepath.Join(out, "data", "graph.json"))
		if len(graph.Graph.Nodes) != 2 || len(graph.Graph.Edges) != 2 {
			t.Fatal("wrong published set")
		}
		for _, node := range graph.Graph.Nodes {
			if node.Size != 2 || node.AreaScore != 1.8 {
				t.Fatalf("private statistics escaped: %+v", node)
			}
		}
		graphPath := bundlePath(t, filepath.Join(out, "data", "graph.bin"))
		generationDir := filepath.Dir(graphPath)
		decoded := map[string]string{}
		err = filepath.WalkDir(generationDir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(generationDir, path)
			if err != nil {
				return err
			}
			plain := readLocked(t, filepath.Join(out, "data", strings.TrimSuffix(rel, ".bin")+".json"))
			if bytes.Contains(plain, []byte("PRIVATE_")) {
				t.Fatalf("private marker in %s", rel)
			}
			decoded[rel] = string(plain)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return decoded, filepath.Base(generationDir), liveArea
	}
	before, generation, liveBefore := build()
	writeVaultNote(t, cfg, 300, "PRIVATE_A", "PRIVATE_BODY_A [[PRIVATE_B]] [[PRIVATE_C]] [[PRIVATE_D]]")
	after, afterGeneration, liveAfter := build()
	if liveBefore == liveAfter {
		t.Fatal("fixture did not move the live median")
	}
	if !reflect.DeepEqual(before, after) || generation != afterGeneration {
		t.Fatal("private-only links changed published data or generation")
	}
}

func TestStandaloneHTML(t *testing.T) {
	cfg, s := vaultStore(t)
	writeVaultNote(t, cfg, 100, "Home", "# Home\n\nSee [[Child#Example|next]]\n\n![image](../assets/photo.png)\n\n<script>alert(1)</script>\n")
	writeVaultNote(t, cfg, 200, "Child", "## Example\n\n[[Home]]\n")
	if err := os.MkdirAll(cfg.AssetsDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.AssetsDir(), "photo.png"), []byte("photo"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := index.New(cfg, s).Full(); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	result, err := Build(cfg, s, Options{Root: 100, IDs: []int64{200}}, "", out)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Assets) != 1 || fileExists(filepath.Join(out, "data")) {
		t.Fatalf("unexpected output: %+v", result)
	}
	for _, prefix := range []string{"", "../../"} {
		file := filepath.Join(out, "index.html")
		if prefix != "" {
			file = filepath.Join(out, "notes", PublishID(100), "index.html")
		}
		data, err := os.ReadFile(file)
		page := string(data)
		if err != nil || strings.Contains(page, "<script") || strings.Contains(page, "photo.png") ||
			!strings.Contains(page, `href="`+prefix+"notes/"+PublishID(200)+`/index.html#example">next</a>`) ||
			!strings.Contains(page, `src="`+prefix+"assets/") {
			t.Fatalf("bad HTML %s %v", data, err)
		}
	}
}
