package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

// setupCrossVault registers a second "work" vault holding one indexed note titled "Remote note"
// and returns the running server plus the expected target path.
func setupCrossVault(t *testing.T) (*Server, string) {
	t.Helper()
	srv, _ := setupServer(t)
	t.Setenv("TRACK_CONFIG", filepath.Join(t.TempDir(), "missing.yml"))
	t.Setenv("TRACK_VAULT", "")
	t.Setenv("TRACK_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	work := t.TempDir()
	srv.cfg.Vaults = map[string]string{
		"work": work,
		"off":  filepath.Join(t.TempDir(), "unmounted"),
	}

	workCfg, err := config.LoadAt(work)
	if err != nil {
		t.Fatalf("load work cfg: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(workCfg.NotePath(200)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workCfg.NotePath(200), []byte("# Top\n\n## Section\n\ndetails\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := note.WriteMetadata(workCfg.MetadataPath(200), note.Metadata{Title: "Remote note"}); err != nil {
		t.Fatal(err)
	}
	ws, err := store.Open(workCfg.DBPath)
	if err != nil {
		t.Fatalf("open work store: %v", err)
	}
	defer ws.Close()
	if err := ws.UpsertNote(&note.Note{ID: 200, Path: workCfg.NotePath(200), Meta: note.Metadata{Title: "Remote note"}}); err != nil {
		t.Fatal(err)
	}
	return srv, workCfg.NotePath(200)
}

func TestCrossVaultDefinitionAndDiagnostics(t *testing.T) {
	srv, targetPath := setupCrossVault(t)
	uri := uriFromPath(srv.cfg.NotePath(100))
	srv.docs[uri] = "see [[work:Remote note##Section]]\nand [[work:Nope]]\nand [[off:Anything]]\nand [[stranger:Thing]]\n"

	loc, err := srv.definition(uri, position{Line: 0, Character: 8})
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if loc == nil || string(loc.URI) != uriFromPath(targetPath) {
		t.Fatalf("definition should jump into the work vault, got %+v", loc)
	}
	if loc.Range.Start.Line != 2 {
		t.Fatalf("anchor should land on the Section heading (line 2), got %+v", loc.Range)
	}

	diags, err := srv.diagnostics(uri)
	if err != nil {
		t.Fatalf("diagnostics: %v", err)
	}
	byLine := map[int]diagnostic{}
	for _, d := range diags {
		byLine[int(d.Range.Start.Line)] = d
	}
	if _, ok := byLine[0]; ok {
		t.Fatalf("resolved cross-vault ref must not be diagnosed, got %+v", diags)
	}
	if d := byLine[1]; diagnosticString(d.Code.String) != diagnosticCodeUnresolvedLink || !strings.Contains(diagnosticString(d.Message.String), `in vault "work"`) {
		t.Fatalf("missing title in a reachable vault should warn with the vault named, got %+v", d)
	}
	if d := byLine[2]; diagnosticString(d.Code.String) != diagnosticCodeVaultUnavailable {
		t.Fatalf("unavailable vault must be reported explicitly, got %+v", d)
	}
	if d := byLine[3]; diagnosticString(d.Code.String) != diagnosticCodeUnresolvedLink || strings.Contains(diagnosticString(d.Message.String), "in vault") {
		t.Fatalf("unregistered prefix stays a plain unresolved local title, got %+v", d)
	}
}

func TestCrossVaultCompletionOptIn(t *testing.T) {
	srv, _ := setupCrossVault(t)
	uri := uriFromPath(srv.cfg.NotePath(100))

	// Without a vault prefix the other vault's titles must not appear.
	srv.docs[uri] = "[[Rem"
	items, err := srv.completion(uri, position{Line: 0, Character: 5})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	for _, item := range items {
		if strings.Contains(item.Label, "Remote note") && strings.Contains(item.Label, "work:") {
			t.Fatalf("cross-vault titles must be opt-in, got %+v", items)
		}
	}

	// Typing the registered prefix opts into the work vault's dictionary.
	srv.docs[uri] = "[[work:"
	items, err = srv.completion(uri, position{Line: 0, Character: 7})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	found := false
	for _, item := range items {
		if item.Label == "work:Remote note" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected work:Remote note completion, got %+v", items)
	}
}

// The launch vault is reachable by its own registered name (ADR 0051), so a note may write
// [[me:Local]] for a note sitting next to it. That is an ordinary local link everywhere — an ext
// edge there would be invisible to backlinks and the graph.
func TestSelfQualifiedRefIsAnOrdinaryLocalLink(t *testing.T) {
	srv, _ := setupServer(t)
	srv.cfg.Vaults = map[string]string{"me": srv.cfg.VaultDir}
	srv.cfg.VaultName = "me"
	if err := srv.store.UpsertNote(&note.Note{
		ID:   101,
		Path: srv.cfg.NotePath(101),
		Meta: note.Metadata{Title: "Local"},
	}); err != nil {
		t.Fatalf("upsert note: %v", err)
	}
	uri := uriFromPath(srv.cfg.NotePath(100))
	srv.docs[uri] = "see [[me:Local]]\n"

	links, err := srv.documentLinks(uri)
	if err != nil {
		t.Fatalf("document links: %v", err)
	}
	if len(links) != 1 || links[0].Target == nil || string(*links[0].Target) != uriFromPath(srv.cfg.NotePath(101)) {
		t.Fatalf("self-qualified ref should link to the local note, got %+v", links)
	}
	diags, err := srv.diagnostics(uri)
	if err != nil {
		t.Fatalf("diagnostics: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("a resolvable self-qualified ref must not be diagnosed, got %+v", diags)
	}

	if err := srv.refreshDocumentLinks(uri); err != nil {
		t.Fatalf("refresh document links: %v", err)
	}
	backs, err := srv.store.Backlinks(101)
	if err != nil {
		t.Fatalf("backlinks: %v", err)
	}
	if len(backs) != 1 || backs[0].NoteID != 100 {
		t.Fatalf("the refresh should write a plain links row, got %+v", backs)
	}
	if ext, _ := srv.store.ExtBacklinks([]string{"me"}, "Local"); len(ext) != 0 {
		t.Fatalf("the vault's own name must not produce ext edges, got %+v", ext)
	}
}
