package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/note"
	protocol "typefox.dev/lsp"
)

func navRequest(t *testing.T, srv *Server, method string, params any) rpcMessage {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return srv.handleRequest(rpcMessage{Method: method, Params: raw})
}

func TestNavigationCapabilities(t *testing.T) {
	srv, _ := setupServer(t)
	resp := navRequest(t, srv, "initialize", map[string]any{})
	caps := resp.Result.(protocol.InitializeResult).Capabilities
	if caps.DocumentHighlightProvider == nil || caps.FoldingRangeProvider == nil ||
		caps.CodeActionProvider == nil || !caps.CodeActionProvider.ResolveProvider ||
		caps.DefinitionProvider == nil || caps.ReferencesProvider == nil || caps.RenameProvider == nil {
		t.Fatalf("incomplete capabilities: %+v", caps)
	}
	if sync := caps.TextDocumentSync; sync == nil || !sync.OpenClose || sync.Change != protocol.Full ||
		sync.Save == nil || sync.Save.IncludeText {
		t.Fatalf("missing full document sync or save notifications: %+v", sync)
	}
	ops := caps.Workspace.FileOperations
	for _, op := range []*protocol.FileOperationRegistrationOptions{ops.WillRename, ops.DidRename} {
		if op == nil || len(op.Filters) != 1 || op.Filters[0].Scheme != "file" || op.Filters[0].Pattern.Glob != "**/*.md" {
			t.Fatalf("missing Markdown rename filter: %+v", op)
		}
	}
}

func TestTagCompletionUsesIndexAndOpenDocuments(t *testing.T) {
	srv, _ := setupServer(t)
	if err := srv.store.UpsertNote(&note.Note{
		ID: 100, Body: "#project/go #project/c", Meta: note.Metadata{Title: "Go", Tags: []string{"project/rust", "not inline", "misc"}},
	}); err != nil {
		t.Fatal(err)
	}
	uri := uriFromPath(srv.cfg.NotePath(200))
	srv.docs[uriFromPath(srv.cfg.NotePath(300))] = "#project/js #project/go"
	srv.docs[uriFromPath(filepath.Join(t.TempDir(), "400.md"))] = "#project/private"
	for _, tc := range []struct {
		line   string
		cursor int
		want   []string
	}{
		{"#", 1, []string{"#misc", "#project/c", "#project/go", "#project/js", "#project/rust"}},
		{"#PrOjEcT/", 9, []string{"#project/c", "#project/go", "#project/js", "#project/rust"}},
		{"日本 #project/gxx", len("日本 #project/g"), []string{"#project/go"}},
		{"word#p", 6, nil},
		{"##", 2, nil},
		{"#2", 2, nil},
		{"`#p`", 3, nil},
		{"# Heading", 9, nil},
	} {
		srv.docs[uri] = tc.line
		items, err := srv.completion(uri, newPosition(0, tc.cursor))
		if err != nil {
			t.Fatal(err)
		}
		var labels []string
		for _, item := range items {
			labels = append(labels, item.Label)
			wantRange := newRange(0, strings.Index(tc.line, "#"), 0, len(tc.line))
			edit := completionEdit(&item)
			if edit == nil || edit.Range != wantRange || edit.NewText != item.Label || item.Command != nil {
				t.Fatalf("bad edit for %q: %+v", tc.line, item)
			}
		}
		if !slices.Equal(labels, tc.want) {
			t.Errorf("completion for %q: got %v, want %v", tc.line, labels, tc.want)
		}
	}
	srv.docs[uri] = "~~~~\n~~~\n#p\n~~~~"
	if items, err := srv.completion(uri, newPosition(2, 2)); err != nil || len(items) != 0 {
		t.Fatalf("inside long fence: %+v %v", items, err)
	}
}

func TestTagReferencesUseOpenAliasesAndExactSpans(t *testing.T) {
	srv, _, _, target, source := aliasFixture(t)
	srv.docs[source] = "日本 `#proj/go` #proj/go #proj/go/more\n#proj/go\n~~~\n#proj/go\n~~~"
	srv.docs[target] = "unsaved #proj/go"
	got, err := srv.references(source, newPosition(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	first := len("日本 `#proj/go` ")
	want := []location{
		{URI: documentURI(source), Range: newRange(0, first, 0, first+len("#proj/go"))},
		{URI: documentURI(source), Range: newRange(1, 0, 1, 8)},
		{URI: documentURI(target), Range: newRange(0, 8, 0, 16)},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, r := range want {
		if !slices.Contains(got, r) {
			t.Errorf("missing location %+v from %+v", r, got)
		}
	}
}

func TestTagReferencesFilterStaleDiskAndMetadata(t *testing.T) {
	srv, vault := setupServer(t)
	target, source := renameFixture(t, srv, vault)
	body := "#go #go/tools #Go"
	if err := os.WriteFile(srv.cfg.NotePath(100), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.UpsertNote(&note.Note{ID: 100, Body: body, Meta: note.Metadata{Title: "Go", Tags: []string{"meta"}}}); err != nil {
		t.Fatal(err)
	}
	delete(srv.docs, target)
	srv.docs[source] = "#go #meta"
	got, err := srv.references(source, newPosition(0, 2))
	if err != nil || len(got) != 2 || string(got[0].URI) != target || got[0].Range != newRange(0, 0, 0, 3) {
		t.Fatalf("disk and open refs: %+v %v", got, err)
	}
	srv.docs[target] = "removed"
	for _, col := range []int{0, 5} {
		got, err = srv.references(source, newPosition(0, col))
		if err != nil || len(got) != 1 || string(got[0].URI) != source {
			t.Fatalf("stale or metadata-only tag returned: %+v %v", got, err)
		}
	}
	if saved, err := srv.store.NotesWithTag("go"); err != nil || len(saved) != 1 || saved[0].NoteID != 100 {
		t.Fatalf("open buffers changed indexed tags: %+v %v", saved, err)
	}
}

func TestDocumentHighlightMatchesTargetsAndTags(t *testing.T) {
	srv, _, _, _, uri := aliasFixture(t)
	srv.cfg.LinkFormat = "id-v1"
	lines := []string{
		"[[Go|label]]", "[read](100.md#Top)", "[[id:100##Top|old title]]",
		"[[Missing]]", "[[Missing|other]]", "`[[Go]]`", "~~~", "[[Go]]", "~~~",
		"#go #go/tools #go", "plain", "[[Go|#go]]",
	}
	srv.docs[uri] = strings.Join(lines, "\n")
	for _, tc := range []struct {
		row, col int
		want     []int
	}{
		{0, 5, []int{0, 1, 2, 11}},
		{1, 1, []int{0, 1, 2, 11}},
		{2, 6, []int{0, 1, 2, 11}},
		{3, 2, []int{3, 4}},
		{5, 4, nil},
		{7, 2, nil},
		{10, 0, nil},
		{11, 6, []int{0, 1, 2, 11}},
	} {
		got, err := srv.documentHighlights(uri, newPosition(tc.row, tc.col))
		if err != nil || len(got) != len(tc.want) {
			t.Fatalf("row %d: got %+v %v, want rows %v", tc.row, got, err, tc.want)
		}
		for i, row := range tc.want {
			if got[i].Range != newRange(row, 0, row, len(lines[row])) {
				t.Errorf("row %d: wrong span %+v", tc.row, got[i].Range)
			}
		}
	}
	resp := navRequest(t, srv, "textDocument/documentHighlight", textDocumentPositionParams{
		TextDocument: textDocumentIdentifier{URI: documentURI(uri)}, Position: newPosition(9, 0),
	})
	if resp.Error != nil {
		t.Fatal(resp.Error)
	}
	highlights := resp.Result.([]protocol.DocumentHighlight)
	if len(highlights) != 2 || highlights[0].Range != newRange(9, 0, 9, 3) || highlights[1].Range != newRange(9, 14, 9, 17) {
		t.Fatalf("tag highlights: %+v", highlights)
	}
}

func TestDocumentHighlightSeparatesVaults(t *testing.T) {
	srv, _ := setupCrossVault(t)
	srv.cfg.LinkFormat = "id-v1"
	if err := srv.store.UpsertNote(&note.Note{ID: 200, Meta: note.Metadata{Title: "Local"}}); err != nil {
		t.Fatal(err)
	}
	uri := uriFromPath(srv.cfg.NotePath(100))
	srv.docs[uri] = "[[work:Remote note]]\n[[id:200|Local]]\n[[work:id:200|alias]]"
	got, err := srv.documentHighlights(uri, newPosition(0, 4))
	if err != nil || len(got) != 2 || got[1].Range.Start.Line != 2 {
		t.Fatalf("cross-vault highlights: %+v %v", got, err)
	}
}

func TestFoldingRangeUsesNestedHeadingsAndFences(t *testing.T) {
	srv, _ := setupServer(t)
	uri := uriFromPath(srv.cfg.NotePath(200))
	srv.docs[uri] = "# Root\nintro\n## Nested\n~~~~md\n# not a heading\n~~~\n~~~~\n\n## Empty\n# Last\n```\nunclosed\n"
	resp := navRequest(t, srv, "textDocument/foldingRange", documentLinkParams{TextDocument: textDocumentIdentifier{URI: documentURI(uri)}})
	if resp.Error != nil {
		t.Fatal(resp.Error)
	}
	got := resp.Result.([]protocol.FoldingRange)
	want := [][2]uint32{{0, 8}, {2, 6}, {3, 6}, {9, 11}, {10, 11}}
	if len(got) != len(want) {
		t.Fatalf("folds: %+v", got)
	}
	for i, span := range want {
		if *got[i].StartLine != span[0] || *got[i].EndLine != span[1] {
			t.Errorf("fold %d: %d..%d, want %v", i, *got[i].StartLine, *got[i].EndLine, span)
		}
	}
}

func TestCodeActionResolveRevalidatesChoice(t *testing.T) {
	srv, _, _, uri, _ := aliasFixture(t)
	uri = strings.ReplaceAll(uri, "%E", "%e")
	srv.docs[uri] = "日本 [[Rust|alias]] [[Rust]]"
	srv.versions[uri] = 7
	rng := newRange(0, 0, 0, len(srv.docs[uri]))
	params := map[string]any{"textDocument": map[string]string{"uri": uri}, "range": rng}
	actions := func() []codeAction {
		t.Helper()
		resp := navRequest(t, srv, "textDocument/codeAction", params)
		if resp.Error != nil {
			t.Fatal(resp.Error)
		}
		return resp.Result.([]codeAction)
	}
	if got := actions(); len(got) < 2 || got[0].Command == nil {
		t.Fatalf("legacy client requires commands: %+v", got)
	}
	navRequest(t, srv, "initialize", json.RawMessage(`{"capabilities":{"textDocument":{"codeAction":{"dataSupport":true,"resolveSupport":{"properties":["command"]}}}}}`))
	items := actions()
	if len(items) != 3 || items[0].Command != nil || items[0].Data == nil || items[2].Command == nil || items[2].Command.Command != renameNoteCommand {
		t.Fatalf("expected deferred quick fixes and eager rename: %+v", items)
	}
	items[1].Command = &command{Command: "ignored.command"}
	for i, item := range items {
		resp := navRequest(t, srv, "codeAction/resolve", item)
		if resp.Error != nil {
			t.Fatalf("resolve %d: %+v", i, resp.Error)
		}
		got := resp.Result.(codeAction)
		if i == 2 {
			if got.Command.Command != renameNoteCommand {
				t.Fatal("lost eager rename")
			}
			continue
		}
		var arg struct {
			URI         string     `json:"uri"`
			Replacement rangeValue `json:"replacement_range"`
		}
		if got.Command.Command != createNoteCommand || json.Unmarshal(got.Command.Arguments[0], &arg) != nil || arg.URI != uri {
			t.Fatalf("resolved command %d: %+v", i, got.Command)
		}
		if want := []int{strings.Index(srv.docs[uri], "Rust"), strings.LastIndex(srv.docs[uri], "Rust")}[i]; int(arg.Replacement.Start.Character) != want {
			t.Fatalf("wrong Rust occurrence: %+v", arg)
		}
	}
	if _, found, err := srv.store.ResolveTerm("Rust"); found || err != nil {
		t.Fatalf("resolve created a note, %v", err)
	}
	srv.docs[uri] = "日本 [[Changed]]"
	if resp := navRequest(t, srv, "codeAction/resolve", items[0]); resp.Error == nil || resp.Error.Code != -32801 {
		t.Fatalf("stale target accepted: %+v", resp)
	}
	srv.versions[uri]++
	if resp := navRequest(t, srv, "codeAction/resolve", items[2]); resp.Error == nil || resp.Error.Code != -32801 {
		t.Fatalf("stale version accepted: %+v", resp)
	}
	if resp := navRequest(t, srv, "codeAction/resolve", codeAction{}); resp.Error == nil || resp.Error.Code != -32602 {
		t.Fatalf("missing data accepted: %+v", resp)
	}
}
