package lsp

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/ttak0422/track/internal/track/babel"
	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
	protocol "typefox.dev/lsp"
)

func setupServer(t *testing.T) (*Server, string) {
	t.Helper()
	vault := t.TempDir()
	cfg := &config.Config{
		VaultDir:          vault,
		DBPath:            filepath.Join(vault, ".track", "index.db"),
		Extensions:        []string{".md"},
		DateFormat:        "2006-01-02",
		JournalDateFormat: "20060102",
		BabelLanguages: map[string]babel.Executor{
			"lua":  {},
			"viml": {},
		},
	}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.UpsertNote(&note.Note{
		ID:   100,
		Path: cfg.NotePath(100),
		Meta: note.Metadata{
			Title: "Go",
		},
	}); err != nil {
		t.Fatalf("upsert note: %v", err)
	}
	if err := note.WriteMetadata(cfg.MetadataPath(100), note.Metadata{Title: "Go"}); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	return NewServer(cfg, s), vault
}

func TestInitializeCompletionTriggerCharacters(t *testing.T) {
	srv, _ := setupServer(t)

	resp := srv.handleRequest(rpcMessage{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "initialize",
	})
	if resp.Error != nil {
		t.Fatalf("initialize response error: %+v", resp.Error)
	}
	result, ok := resp.Result.(protocol.InitializeResult)
	if !ok {
		t.Fatalf("expected initialize result, got %T", resp.Result)
	}
	triggers := result.Capabilities.CompletionProvider.TriggerCharacters
	for _, want := range []string{"[", "#", ":", " ", "<", "?", "&", "="} {
		if !stringSliceContains(triggers, want) {
			t.Fatalf("expected completion trigger %q in %+v", want, triggers)
		}
	}
	if result.Capabilities.HoverProvider == nil || result.Capabilities.HoverProvider.Value != true {
		t.Fatalf("expected hover provider, got %+v", result.Capabilities.HoverProvider)
	}
}

func TestDiagnosticsAllowBodyH1Headings(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "# Title\n\n# Later\n\n## Section\n\n# Another\n"

	diags, err := srv.diagnostics(uri)
	if err != nil {
		t.Fatalf("diagnostics: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("body H1 headings should not produce diagnostics, got %+v", diags)
	}
}

func TestDiagnosticsWarnOnUnresolvedLink(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go]] and [[Nope]]"

	diags, err := srv.diagnostics(uri)
	if err != nil {
		t.Fatalf("diagnostics: %v", err)
	}
	var unresolved []diagnostic
	for _, d := range diags {
		if d.Code == diagnosticCodeUnresolvedLink {
			unresolved = append(unresolved, d)
		}
	}
	if len(unresolved) != 1 {
		t.Fatalf("expected one unresolved-link diagnostic ([[Nope]]), got %+v", diags)
	}
	d := unresolved[0]
	if d.Severity != protocol.SeverityWarning {
		t.Fatalf("unresolved link should be a warning, got %+v", d)
	}
	if !strings.Contains(d.Message, "Nope") {
		t.Fatalf("message should name the unresolved key, got %q", d.Message)
	}
	// The resolved [[Go]] must not warn.
	if strings.Contains(d.Message, "Go") {
		t.Fatalf("resolved link should not warn, got %q", d.Message)
	}
}

func TestNotificationPublishesDiagnosticsAndClearsThem(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	openParams, err := jsonMarshalRaw(didOpenParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        documentURI(uri),
			LanguageID: protocol.LanguageKind("markdown"),
			Version:    1,
			Text:       "see [[Nope]]\n\n# Later\n",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	notifications := srv.handleNotification(rpcMessage{
		JSONRPC: "2.0",
		Method:  "textDocument/didOpen",
		Params:  openParams,
	})
	published := publishedDiagnostics(t, notifications)
	if string(published.URI) != uri || len(published.Diagnostics) != 1 {
		t.Fatalf("expected one unresolved-link diagnostic for %q, got %+v", uri, published)
	}

	changeParams, err := jsonMarshalRaw(didChangeParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{
			Version:                2,
			TextDocumentIdentifier: textDocumentIdentifier{URI: documentURI(uri)},
		},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{{Text: "see [[Go]]\n\n# Later\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	notifications = srv.handleNotification(rpcMessage{
		JSONRPC: "2.0",
		Method:  "textDocument/didChange",
		Params:  changeParams,
	})
	published = publishedDiagnostics(t, notifications)
	if len(published.Diagnostics) != 0 {
		t.Fatalf("expected diagnostics to be cleared after fixing h1s, got %+v", published.Diagnostics)
	}
	body, err := json.Marshal(notifications[0])
	if err != nil {
		t.Fatalf("marshal clear diagnostics notification: %v", err)
	}
	if !strings.Contains(string(body), `"diagnostics":[]`) {
		t.Fatalf("empty diagnostics must marshal as [] for LSP clients, got %s", body)
	}
}

func TestDocumentLinks(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "[[Go]] and [[Go]]"

	links, err := srv.documentLinks(uri)
	if err != nil {
		t.Fatalf("document links: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("expected 2 links, got %+v", links)
	}
	if links[0].Range.Start.Line != 0 || links[0].Range.Start.Character != 2 || links[0].Range.End.Character != 4 {
		t.Fatalf("unexpected first range: %+v", links[0].Range)
	}
	if targetString(links[0]) != uriFromPath(filepath.Join(vault, "note", "100.md")) {
		t.Fatalf("unexpected target: %q", targetString(links[0]))
	}
}

func TestHoverShowsLinkedNotePreview(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[targetURI] = "# Body Heading\n\nThis is the target note.\n\nIt links to [[Source]].\n"
	if err := note.WriteMetadata(srv.cfg.MetadataPath(100), note.Metadata{Title: "Go"}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.UpsertNote(&note.Note{
		ID:    100,
		Mtime: 100,
		Meta:  note.Metadata{Title: "Go", Tags: []string{"lang", "draft"}},
	}); err != nil {
		t.Fatalf("upsert target tags: %v", err)
	}

	sourceURI := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[sourceURI] = "See [[Go]] now."
	hov, err := srv.hover(sourceURI, newPosition(0, 7))
	if err != nil {
		t.Fatalf("hover: %v", err)
	}
	if hov == nil {
		t.Fatal("expected hover")
	}
	if hov.Contents.Kind != protocol.Markdown {
		t.Fatalf("hover kind = %q, want markdown", hov.Contents.Kind)
	}
	for _, want := range []string{"### Go", "#draft", "#lang", "# Body Heading", "This is the target note.", "[[Source]]"} {
		if !strings.Contains(hov.Contents.Value, want) {
			t.Fatalf("hover content missing %q:\n%s", want, hov.Contents.Value)
		}
	}
	if hov.Range.Start.Line != 0 || hov.Range.Start.Character != 4 || hov.Range.End.Character != 10 {
		t.Fatalf("unexpected hover range: %+v", hov.Range)
	}
}

func TestBacklinks(t *testing.T) {
	srv, vault := setupServer(t)
	sourcePath := filepath.Join(vault, "note", "200.md")
	sourceURI := uriFromPath(sourcePath)
	if err := srv.store.UpsertNote(&note.Note{
		ID:   200,
		Path: sourcePath,
		Meta: note.Metadata{Title: "Source"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.ReplaceLinks(200, []int64{100}); err != nil {
		t.Fatal(err)
	}
	srv.docs[sourceURI] = "first [[Go]]\nsecond [[Go]]"

	backlinks, err := srv.backlinks(uriFromPath(filepath.Join(vault, "note", "100.md")))
	if err != nil {
		t.Fatalf("backlinks: %v", err)
	}
	if len(backlinks) != 2 {
		t.Fatalf("expected two backlink occurrences, got %+v", backlinks)
	}
	if backlinks[0].NoteID != 200 || backlinks[0].Title != "Source" || backlinks[0].Range.Start.Line != 0 {
		t.Fatalf("unexpected first backlink: %+v", backlinks[0])
	}
	if backlinks[1].Range.Start.Line != 1 || backlinks[1].Preview != "second [[Go]]" {
		t.Fatalf("unexpected second backlink: %+v", backlinks[1])
	}
}

func TestOutgoingLinks(t *testing.T) {
	srv, vault := setupServer(t)
	otherPath := filepath.Join(vault, "note", "200.md")
	if err := srv.store.UpsertNote(&note.Note{
		ID:   200,
		Path: otherPath,
		Meta: note.Metadata{Title: "Other"},
	}); err != nil {
		t.Fatal(err)
	}
	uri := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[uri] = "first [[Other]] and [[Missing]]\nself [[Go]]\nsection [[Go##Intro]]"

	links, err := srv.outgoingLinks(uri)
	if err != nil {
		t.Fatalf("outgoing links: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("expected two outgoing link occurrences, got %+v", links)
	}
	if links[0].NoteID != 200 || links[0].Title != "Other" || links[0].Path != otherPath {
		t.Fatalf("unexpected first outgoing link: %+v", links[0])
	}
	if links[0].Range.Start.Line != 0 || links[0].Range.Start.Character != 6 || links[0].Preview != "first [[Other]] and [[Missing]]" {
		t.Fatalf("unexpected first outgoing range/preview: %+v", links[0])
	}
	if links[1].NoteID != 100 || links[1].Title != "Go" || links[1].Range.Start.Line != 2 {
		t.Fatalf("same-note heading links should be listed, got %+v", links[1])
	}
}

func TestReferences(t *testing.T) {
	srv, vault := setupServer(t)
	sourcePath := filepath.Join(vault, "note", "200.md")
	sourceURI := uriFromPath(sourcePath)
	if err := srv.store.UpsertNote(&note.Note{
		ID:   200,
		Path: sourcePath,
		Meta: note.Metadata{Title: "Source"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.ReplaceLinks(200, []int64{100}); err != nil {
		t.Fatal(err)
	}
	srv.docs[sourceURI] = "see [[Go]]"

	refs, err := srv.references(uriFromPath(filepath.Join(vault, "note", "100.md")), position{Line: 0, Character: 0})
	if err != nil {
		t.Fatalf("references: %v", err)
	}
	if len(refs) != 1 || string(refs[0].URI) != sourceURI || refs[0].Range.Start.Character != 4 {
		t.Fatalf("unexpected references to current note: %+v", refs)
	}

	refsFromLink, err := srv.references(sourceURI, position{Line: 0, Character: 6})
	if err != nil {
		t.Fatalf("references from link: %v", err)
	}
	if len(refsFromLink) != 1 || string(refsFromLink[0].URI) != sourceURI {
		t.Fatalf("link references should resolve to the target note's backlinks, got %+v", refsFromLink)
	}
}

func TestDefinition(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "mentions [[Go]]"

	for _, col := range []int{9, 10, 11, 13, 14} {
		loc, err := srv.definition(uri, newPosition(0, col))
		if err != nil {
			t.Fatalf("definition at col %d: %v", col, err)
		}
		if loc == nil {
			t.Fatalf("expected definition at col %d", col)
		}
		if string(loc.URI) != uriFromPath(filepath.Join(vault, "note", "100.md")) {
			t.Fatalf("unexpected definition uri at col %d: %q", col, loc.URI)
		}
	}
	loc, err := srv.definition(uri, position{Line: 0, Character: 15})
	if err != nil {
		t.Fatalf("definition after link: %v", err)
	}
	if loc != nil {
		t.Fatalf("did not expect definition after the link, got %+v", loc)
	}
}

func TestDefinitionJumpsToHeading(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[targetURI] = "# Go\n\n## foo\n\n### bar\n\n## bar\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go##bar]] and [[Go###bar]]"

	// [[Go##bar]] resolves to the first h2 "bar" (line 6), not the h3 with the same text.
	loc, err := srv.definition(uri, newPosition(0, 8))
	if err != nil || loc == nil {
		t.Fatalf("h2 anchor definition: loc=%+v err=%v", loc, err)
	}
	if string(loc.URI) != targetURI || loc.Range.Start.Line != 6 {
		t.Fatalf("expected jump to line 6, got %+v", loc)
	}
	// [[Go###bar]] resolves to the h3 "bar" (line 4): the level disambiguates.
	loc, err = srv.definition(uri, newPosition(0, 24))
	if err != nil || loc == nil {
		t.Fatalf("h3 anchor definition: loc=%+v err=%v", loc, err)
	}
	if loc.Range.Start.Line != 4 {
		t.Fatalf("expected jump to line 4, got %+v", loc)
	}
}

func TestDefinitionHeadingFallsBackToTop(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[targetURI] = "# Go\n\n## foo\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go#missing]]"

	loc, err := srv.definition(uri, newPosition(0, 8))
	if err != nil || loc == nil {
		t.Fatalf("definition: loc=%+v err=%v", loc, err)
	}
	if string(loc.URI) != targetURI || loc.Range.Start.Line != 0 {
		t.Fatalf("missing heading should fall back to the note top, got %+v", loc)
	}
}

func TestDefinitionFollowsSameNoteHeading(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[uri] = "# Go\n\n## foo\n\nsee [[Go##foo]]"

	// A plain self-link has nowhere to go, but a heading anchor navigates within the note.
	loc, err := srv.definition(uri, newPosition(4, 8))
	if err != nil || loc == nil {
		t.Fatalf("same-note heading definition: loc=%+v err=%v", loc, err)
	}
	if string(loc.URI) != uri || loc.Range.Start.Line != 2 {
		t.Fatalf("expected jump to line 2 within the same note, got %+v", loc)
	}
}

func TestDefinitionOnIncludeBang(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))

	// A block include: the cursor on the leading "!" must follow the include to its target.
	srv.docs[uri] = "![[Go]]"
	loc, err := srv.definition(uri, newPosition(0, 0))
	if err != nil {
		t.Fatalf("definition on include bang: %v", err)
	}
	if loc == nil || string(loc.URI) != uriFromPath(filepath.Join(vault, "note", "100.md")) {
		t.Fatalf("expected definition from the include bang to Go, got %+v", loc)
	}

	// An indented include: the "!" is still the first non-space byte.
	srv.docs[uri] = "  ![[Go]]"
	loc, err = srv.definition(uri, newPosition(0, 2))
	if err != nil || loc == nil {
		t.Fatalf("indented include bang definition: loc=%+v err=%v", loc, err)
	}
	if string(loc.URI) != uriFromPath(filepath.Join(vault, "note", "100.md")) {
		t.Fatalf("unexpected indented include uri: %+v", loc)
	}

	// A "!" that only precedes an inline [[...]] (not a block include) must NOT widen behavior.
	srv.docs[uri] = "see ![[Go]]"
	if loc, err := srv.definition(uri, newPosition(0, 4)); err != nil || loc != nil {
		t.Fatalf("inline non-block bang must not define, got loc=%+v err=%v", loc, err)
	}
}

func TestCompletionOffersHeadings(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[targetURI] = "# Go\n\n## foo\n\n## food\n\n### other\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go##fo"

	items, err := srv.completion(uri, position{Line: 0, Character: 12})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	// Only the two h2 headings prefixed "fo" qualify; the h3 is excluded by level.
	if len(items) != 2 {
		t.Fatalf("expected 2 heading candidates, got %+v", items)
	}
	edit := completionEdit(&items[0])
	if items[0].Label != "foo" || edit == nil || edit.NewText != "Go##foo]]" {
		t.Fatalf("heading completion should insert the full anchor, got %+v / %+v", items[0], edit)
	}
}

func TestCompletionHeadingLevelMatchesHashCount(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	// note "Go" holds an h1 "foobar" and an h2 "hoge".
	srv.docs[targetURI] = "# Go\n\n# foobar\n\n## hoge\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))

	// Typing a single "#" offers all h1 headings, not the h2.
	srv.docs[uri] = "see [[Go#"
	h1, err := srv.completion(uri, position{Line: 0, Character: 9})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(h1, "Go") || !completionLabelsContain(h1, "foobar") || completionLabelsContain(h1, "hoge") {
		t.Fatalf("single # should offer h1 headings only, got %+v", h1)
	}

	// Typing "##" offers the h2 heading "hoge".
	srv.docs[uri] = "see [[Go##"
	h2, err := srv.completion(uri, position{Line: 0, Character: 10})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(h2, "hoge") || completionLabelsContain(h2, "foobar") {
		t.Fatalf("double ## should offer h2 headings only, got %+v", h2)
	}
	if edit := completionEdit(&h2[0]); edit == nil || edit.NewText != "Go##hoge]]" {
		t.Fatalf("## completion should insert the full anchor, got %+v", edit)
	}
}

func TestCompletionOffersNoteAndHeadingsTogether(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[targetURI] = "# Go\n\n## foo\n\n## bar\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	// Typing just the note name (no "#") should already surface the headings as full anchors.
	srv.docs[uri] = "see [[Go"

	items, err := srv.completion(uri, position{Line: 0, Character: 8})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	// The bare note, the h1 anchor, and both h2 anchors are offered.
	if !completionLabelsContain(items, "Go") {
		t.Fatalf("expected the bare note candidate, got %+v", items)
	}
	if !completionLabelsContain(items, "Go##foo") || !completionLabelsContain(items, "Go##bar") {
		t.Fatalf("expected heading anchors alongside the note, got %+v", items)
	}
	if !completionLabelsContain(items, "Go#Go") {
		t.Fatalf("expected h1 heading anchor alongside the note, got %+v", items)
	}
	// The anchor inserts the whole [[note##heading]] target and closes the link.
	var anchor *completionItem
	for i := range items {
		if items[i].Label == "Go##foo" {
			anchor = &items[i]
			break
		}
	}
	if edit := completionEdit(anchor); edit == nil || edit.NewText != "Go##foo]]" {
		t.Fatalf("anchor should insert the full closed anchor, got %+v", edit)
	}
}

func TestCompletionDedupesDuplicateHeadings(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	// Two "## foo" sections: the link resolves to the first, so completion must not offer it twice.
	srv.docs[targetURI] = "# Go\n\n## foo\n\n## foo\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))

	// Pre-"#" stage: the bare note plus a single Go##foo anchor.
	srv.docs[uri] = "see [[Go"
	pre, err := srv.completion(uri, position{Line: 0, Character: 8})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if n := countLabel(pre, "Go##foo"); n != 1 {
		t.Fatalf("expected exactly one Go##foo anchor, got %d in %+v", n, pre)
	}

	// Post-"#" stage: a single "foo" heading candidate.
	srv.docs[uri] = "see [[Go##"
	post, err := srv.completion(uri, position{Line: 0, Character: 10})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if n := countLabel(post, "foo"); n != 1 {
		t.Fatalf("expected exactly one foo heading candidate, got %d in %+v", n, post)
	}
}

func TestCompletionIncludesBodyH1Headings(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	// Duplicate H1 headings are deduped by text, but no H1 is filtered as a title line.
	srv.docs[targetURI] = "# Go\n\n# intro\n\n# Go\n"
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go#"

	items, err := srv.completion(uri, position{Line: 0, Character: 9})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, "Go") || !completionLabelsContain(items, "intro") || countLabel(items, "Go") != 1 {
		t.Fatalf("expected deduped h1 heading candidates, got %+v", items)
	}
}

func TestSelfLinksAreNotLinked(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[uri] = "# Go\n\n[[Go]]"

	links, err := srv.documentLinks(uri)
	if err != nil {
		t.Fatalf("document links: %v", err)
	}
	if len(links) != 0 {
		t.Fatalf("expected no self-links, got %+v", links)
	}

	loc, err := srv.definition(uri, position{Line: 2, Character: 3})
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if loc != nil {
		t.Fatalf("self-link should not resolve, got %+v", loc)
	}
}

func TestTitleLineCanLinkToAnotherNote(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "# [[Go]]"

	links, err := srv.documentLinks(uri)
	if err != nil {
		t.Fatalf("document links: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("expected title link to another note, got %+v", links)
	}
}

func TestDisplayAliasResolves(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go|ゴー]]"

	links, err := srv.documentLinks(uri)
	if err != nil {
		t.Fatalf("document links: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("expected display-alias link to resolve, got %+v", links)
	}
	if targetString(links[0]) != uriFromPath(filepath.Join(vault, "note", "100.md")) {
		t.Fatalf("unexpected target: %q", targetString(links[0]))
	}
}

func TestCompletionInsideBrackets(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go"

	items, err := srv.completion(uri, position{Line: 0, Character: 8})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	// note 100 contributes its title (Go).
	if len(items) != 1 {
		t.Fatalf("expected 1 candidate, got %+v", items)
	}
	var goItem *completionItem
	for i := range items {
		if items[i].Label == "Go" {
			goItem = &items[i]
			break
		}
	}
	edit := completionEdit(goItem)
	if goItem == nil || edit == nil || edit.NewText != "Go]]" {
		t.Fatalf("existing note completion should close the link, got %+v", goItem)
	}
}

func TestCompletionExcludesSelfAndOutsideBrackets(t *testing.T) {
	srv, vault := setupServer(t)

	selfURI := uriFromPath(filepath.Join(vault, "note", "100.md"))
	srv.docs[selfURI] = "[[Go"
	items, err := srv.completion(selfURI, position{Line: 0, Character: 4})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("a note should not complete its own terms, got %+v", items)
	}

	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "plain text"
	outside, err := srv.completion(uri, position{Line: 0, Character: 5})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if len(outside) != 0 {
		t.Fatalf("expected no completion outside [[, got %+v", outside)
	}
}

func TestCompletionOffersCreateNoteWhenNoKeywordMatches(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Rust"

	items, err := srv.completion(uri, position{Line: 0, Character: 10})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	var create *completionItem
	for i := range items {
		if items[i].Command != nil && items[i].Command.Command == createNoteCommand {
			create = &items[i]
			break
		}
	}
	if create == nil {
		t.Fatalf("expected create-note completion item, got %+v", items)
	}
	edit := completionEdit(create)
	if create.Label != "Rust" || create.FilterText != "Rust" || create.InsertText != "Rust" || edit == nil || edit.NewText != "Rust]]" {
		t.Fatalf("unexpected create item: %+v", create)
	}

	srv.docs[uri] = "see [[Go"
	matched, err := srv.completion(uri, position{Line: 0, Character: 8})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	for _, item := range matched {
		if item.Command != nil && item.Command.Command == createNoteCommand {
			t.Fatalf("did not expect create-note item when a keyword matches, got %+v", matched)
		}
	}
}

func TestCompletionDoesNotDuplicateExistingClose(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go]]"

	items, err := srv.completion(uri, position{Line: 0, Character: 8})
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	var goItem *completionItem
	for i := range items {
		if items[i].Label == "Go" {
			goItem = &items[i]
			break
		}
	}
	edit := completionEdit(goItem)
	if goItem == nil || edit == nil {
		t.Fatalf("expected Go completion item, got %+v", items)
	}
	if edit.NewText != "Go" {
		t.Fatalf("completion should not duplicate existing close, got %+v", edit)
	}
}

func TestCompletionResponseIsIncomplete(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [["
	params, err := json.Marshal(textDocumentPositionParams{
		TextDocument: textDocumentIdentifier{URI: documentURI(uri)},
		Position:     position{Line: 0, Character: 6},
	})
	if err != nil {
		t.Fatal(err)
	}

	resp := srv.handleRequest(rpcMessage{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "textDocument/completion",
		Params:  params,
	})
	if resp.Error != nil {
		t.Fatalf("completion response error: %+v", resp.Error)
	}
	list, ok := resp.Result.(completionList)
	if !ok {
		t.Fatalf("expected completionList, got %T", resp.Result)
	}
	if !list.IsIncomplete {
		t.Fatalf("completion list should be incomplete so cmp re-queries after additional typing")
	}
}

func TestActionCompletion(t *testing.T) {
	srv, vault := setupServer(t)
	if err := os.MkdirAll(filepath.Join(vault, "template"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "template", "700.template.md"), []byte("<!-- track-template\nname: project-mtg\n-->\n# {{ title }}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))

	srv.docs[uri] = "[x](<"
	actions, err := srv.completion(uri, newPosition(0, len("[x](<")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	journal := completionItemByLabel(actions, "journal")
	if edit := completionEdit(journal); journal == nil || edit == nil || edit.NewText != "journal?offset=0>)" || journal.InsertTextFormat == nil || *journal.InsertTextFormat != protocol.SnippetTextFormat {
		t.Fatalf("expected journal action completion, got %+v edit=%+v", journal, edit)
	}
	note := completionItemByLabel(actions, "note")
	if edit := completionEdit(note); note == nil || edit == nil || edit.NewText != "note?title={{date}} $0>)" || note.InsertTextFormat == nil || *note.InsertTextFormat != protocol.SnippetTextFormat {
		t.Fatalf("expected note action completion, got %+v edit=%+v", note, edit)
	}

	srv.docs[uri] = "[x](<note?ti"
	params, err := srv.completion(uri, newPosition(0, len("[x](<note?ti")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	title := completionItemByLabel(params, "title")
	if edit := completionEdit(title); title == nil || edit == nil || edit.NewText != "title=" {
		t.Fatalf("expected title parameter completion, got %+v edit=%+v", title, edit)
	}

	srv.docs[uri] = "[x](<note?title="
	placeholders, err := srv.completion(uri, newPosition(0, len("[x](<note?title=")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(placeholders, "{{date}}") || !completionLabelsContain(placeholders, "{{journal}}") {
		t.Fatalf("expected title placeholders, got %+v", placeholders)
	}

	srv.docs[uri] = "[x](<note?template=proj"
	templates, err := srv.completion(uri, newPosition(0, len("[x](<note?template=proj")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	tmpl := completionItemByLabel(templates, "project-mtg")
	if edit := completionEdit(tmpl); tmpl == nil || edit == nil || edit.NewText != "project-mtg" {
		t.Fatalf("expected template name completion, got %+v edit=%+v", tmpl, edit)
	}

	srv.docs[uri] = "[x](note?ti"
	plain, err := srv.completion(uri, newPosition(0, len("[x](note?ti")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if len(plain) != 0 {
		t.Fatalf("plain markdown links should not get action completions, got %+v", plain)
	}

	srv.docs[uri] = "[x](<unknown?te"
	unknown, err := srv.completion(uri, newPosition(0, len("[x](<unknown?te")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown action should not get parameter completions, got %+v", unknown)
	}
}

func TestBabelCompletionLanguage(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```l"

	items, err := srv.completion(uri, newPosition(0, 4))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, "lua") {
		t.Fatalf("expected lua language completion, got %+v", items)
	}
	edit := completionEdit(&items[0])
	if edit == nil || edit.Range.Start.Character != 3 || edit.Range.End.Character != 4 {
		t.Fatalf("unexpected language text edit: %+v", edit)
	}
}

func TestBabelCompletionHeaderKeys(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :res"

	items, err := srv.completion(uri, newPosition(0, 11))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, ":results") {
		t.Fatalf("expected :results header completion, got %+v", items)
	}
	item := completionItemByLabel(items, ":results")
	edit := completionEdit(item)
	if edit == nil || edit.NewText != ":results " || edit.Range.Start.Character != 7 || edit.Range.End.Character != 11 {
		t.Fatalf("unexpected :results text edit: %+v", edit)
	}
}

func TestBabelCompletionVisibleLinesHeader(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```c :visible"

	items, err := srv.completion(uri, newPosition(0, len("```c :visible")))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	item := completionItemByLabel(items, ":visible-lines")
	if item == nil {
		t.Fatalf("expected :visible-lines header completion, got %+v", items)
	}
	edit := completionEdit(item)
	if edit == nil || edit.NewText != ":visible-lines " {
		t.Fatalf("unexpected :visible-lines text edit: %+v", edit)
	}
	doc := completionDocumentation(item)
	if !strings.Contains(doc, "execution still uses the full source block") {
		t.Fatalf("expected :visible-lines documentation, got %q", doc)
	}
}

func TestBabelCompletionHeaderKeysAtColon(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :"

	items, err := srv.completion(uri, newPosition(0, 8))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	item := completionItemByLabel(items, ":eval")
	if item == nil {
		t.Fatalf("expected :eval header completion at colon, got %+v", items)
	}
	edit := completionEdit(item)
	if edit == nil || edit.NewText != ":eval " || edit.Range.Start.Character != 7 || edit.Range.End.Character != 8 {
		t.Fatalf("unexpected :eval text edit: %+v", edit)
	}
	doc := completionDocumentation(item)
	if !strings.Contains(doc, "Controls whether the block may execute") {
		t.Fatalf("expected :eval documentation, got %q", doc)
	}
}

func TestBabelCompletionHeaderValueAfterKeySpace(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :eval "

	items, err := srv.completion(uri, newPosition(0, 13))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, "yes") || !completionLabelsContain(items, "no") {
		t.Fatalf("expected eval value completions, got %+v", items)
	}
	if completionLabelsContain(items, ":eval") || completionLabelsContain(items, ":results") {
		t.Fatalf("property completions should not appear before an eval value is chosen, got %+v", items)
	}
	item := completionItemByLabel(items, "no")
	doc := completionDocumentation(item)
	if !strings.Contains(doc, "Never execute this block") {
		t.Fatalf("expected eval value documentation, got %q", doc)
	}
}

func TestBabelCompletionHeaderValues(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :results o"

	items, err := srv.completion(uri, newPosition(0, 17))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, "output") {
		t.Fatalf("expected output result completion, got %+v", items)
	}
	if completionLabelsContain(items, "verbatim") {
		t.Fatalf("prefix should filter result completions, got %+v", items)
	}
}

func TestBabelCompletionResultsOffersMoreValuesAfterValue(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :results output "

	items, err := srv.completion(uri, newPosition(0, 23))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, "replace") || !completionLabelsContain(items, "verbatim") {
		t.Fatalf("expected more result value completions, got %+v", items)
	}
	if completionLabelsContain(items, "output") {
		t.Fatalf("used result value should not appear again, got %+v", items)
	}
	if !completionLabelsContain(items, ":eval") {
		t.Fatalf("expected header key completions alongside more result values, got %+v", items)
	}
}

func TestBabelCompletionResultsFiltersUsedValues(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :results output replace "

	items, err := srv.completion(uri, newPosition(0, 31))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if completionLabelsContain(items, "output") || completionLabelsContain(items, "replace") {
		t.Fatalf("used result values should not appear again, got %+v", items)
	}
	if !completionLabelsContain(items, "verbatim") || !completionLabelsContain(items, ":eval") {
		t.Fatalf("expected unused result values and header keys, got %+v", items)
	}
}

func TestBabelCompletionOffersOnlyHeaderKeysAfterValue(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :eval no "

	items, err := srv.completion(uri, newPosition(0, 16))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !completionLabelsContain(items, ":results") {
		t.Fatalf("expected header keys after eval value, got %+v", items)
	}
	if completionLabelsContain(items, ":eval") {
		t.Fatalf("used header key should not appear again, got %+v", items)
	}
	if completionLabelsContain(items, "yes") || completionLabelsContain(items, "no") {
		t.Fatalf("value completions should not appear after an eval value is chosen, got %+v", items)
	}
}

func TestBabelCompletionOmitsUsedHeaderKeys(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "```lua :name test :eval query "

	items, err := srv.completion(uri, newPosition(0, 30))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	if completionLabelsContain(items, ":name") || completionLabelsContain(items, ":eval") {
		t.Fatalf("used header keys should not appear again, got %+v", items)
	}
	if !completionLabelsContain(items, ":results") {
		t.Fatalf("expected unused header key completion, got %+v", items)
	}
}

func TestCompletionResponseMarshalsForLSP(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Go"
	params, err := json.Marshal(textDocumentPositionParams{
		TextDocument: textDocumentIdentifier{URI: documentURI(uri)},
		Position:     newPosition(0, 8),
	})
	if err != nil {
		t.Fatal(err)
	}

	resp := srv.handleRequest(rpcMessage{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "textDocument/completion",
		Params:  params,
	})
	body, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal completion response: %v", err)
	}
	if !strings.Contains(string(body), `"textEdit":{"range"`) || !strings.Contains(string(body), `"newText":"Go]]"`) {
		t.Fatalf("completion response should contain a plain LSP TextEdit, got %s", body)
	}
}

func TestCodeActionCreatesUnresolvedNote(t *testing.T) {
	srv, vault := setupServer(t)
	if err := os.MkdirAll(srv.cfg.NoteDir(), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srv.cfg.NotePath(100), []byte("Go"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(vault, "note"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "note", "200.md"), []byte("see [[Rust]]"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := note.WriteMetadata(srv.cfg.MetadataPath(200), note.Metadata{Title: "Source"}); err != nil {
		t.Fatal(err)
	}
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	if err := srv.store.UpsertNote(&note.Note{
		ID:   200,
		Path: filepath.Join(vault, "note", "200.md"),
		Meta: note.Metadata{Title: "Source"},
	}); err != nil {
		t.Fatal(err)
	}
	srv.docs[uri] = "see [[Rust]]"

	actions, err := srv.codeActions(uri, rangeValue{
		Start: position{Line: 0, Character: 6},
		End:   position{Line: 0, Character: 6},
	})
	if err != nil {
		t.Fatalf("code actions: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected one create-note action, got %+v", actions)
	}
	if actions[0].Command == nil || actions[0].Command.Command != createNoteCommand {
		t.Fatalf("unexpected action: %+v", actions[0])
	}

	arg, err := jsonMarshalRaw(actions[0].Command.Arguments[0])
	if err != nil {
		t.Fatalf("marshal action arg: %v", err)
	}
	rawResult, err := srv.executeCommand(executeCommandParams{
		Command:   createNoteCommand,
		Arguments: []json.RawMessage{arg},
	})
	if err != nil {
		t.Fatalf("execute create note: %v", err)
	}
	result, ok := rawResult.(map[string]any)
	if !ok {
		t.Fatalf("create result is not a map: %+v", rawResult)
	}
	if result["title"] != "Rust" {
		t.Fatalf("unexpected create result: %+v", result)
	}
	createdBody, err := os.ReadFile(result["path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if string(createdBody) != "" {
		t.Fatalf("created note body should be empty, got %q", createdBody)
	}

	links, err := srv.documentLinks(uri)
	if err != nil {
		t.Fatalf("document links: %v", err)
	}
	if len(links) != 1 || targetString(links[0]) != result["uri"] {
		t.Fatalf("expected newly created note to resolve, links=%+v result=%+v", links, result)
	}
	backlinks, err := srv.backlinks(result["uri"].(string))
	if err != nil {
		t.Fatalf("backlinks after create: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].NoteID != 200 {
		t.Fatalf("created note should be backlinked from note 200, got %+v", backlinks)
	}

	again, err := srv.codeActions(uri, rangeValue{
		Start: position{Line: 0, Character: 6},
		End:   position{Line: 0, Character: 6},
	})
	if err != nil {
		t.Fatalf("code actions after create: %v", err)
	}
	for _, action := range again {
		if action.Command != nil && action.Command.Command == createNoteCommand {
			t.Fatalf("resolved link should not offer create action, got %+v", again)
		}
	}
}

func TestCodeActionOffersRename(t *testing.T) {
	srv, vault := setupServer(t)

	notePath := filepath.Join(vault, "note", "400.md")
	noteURI := uriFromPath(notePath)
	if err := note.WriteMetadata(srv.cfg.MetadataPath(400), note.Metadata{Title: "Current"}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.UpsertNote(&note.Note{ID: 400, Path: notePath, Meta: note.Metadata{Title: "Current"}}); err != nil {
		t.Fatal(err)
	}
	srv.store.UpsertNote(&note.Note{ID: 401, Path: filepath.Join(vault, "note", "401.md"), Meta: note.Metadata{Title: "Target"}})

	// Cursor in the body, not on a link: rename targets the current note.
	srv.docs[noteURI] = "plain body line with [[Target]]"
	actions, err := srv.codeActions(noteURI, rangeValue{Start: position{Line: 0, Character: 2}, End: position{Line: 0, Character: 2}})
	if err != nil {
		t.Fatalf("code actions: %v", err)
	}
	rename := findRenameAction(actions)
	if rename == nil {
		t.Fatalf("expected rename action for current note, got %+v", actions)
	}
	if string(rename.Kind) != "refactor" {
		t.Fatalf("rename action kind = %q, want refactor", rename.Kind)
	}
	if rename.Title != `Rename note "Current"` {
		t.Fatalf("unexpected rename title: %q", rename.Title)
	}
	var arg struct {
		URI   string `json:"uri"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(rename.Command.Arguments[0], &arg); err != nil {
		t.Fatalf("unmarshal rename arg: %v", err)
	}
	if arg.Title != "Current" || arg.URI != noteURI {
		t.Fatalf("unexpected rename arg: %+v", arg)
	}

	// Cursor on a resolved link: rename targets the linked note instead.
	onLink, err := srv.codeActions(noteURI, rangeValue{Start: position{Line: 0, Character: 24}, End: position{Line: 0, Character: 24}})
	if err != nil {
		t.Fatalf("code actions on link: %v", err)
	}
	linkRename := findRenameAction(onLink)
	if linkRename == nil || linkRename.Title != `Rename note "Target"` {
		t.Fatalf("expected rename action targeting the linked note, got %+v", onLink)
	}
}

func findRenameAction(actions []codeAction) *codeAction {
	for i := range actions {
		if actions[i].Command != nil && actions[i].Command.Command == renameNoteCommand {
			return &actions[i]
		}
	}
	return nil
}

func renameFixture(t *testing.T, srv *Server, vault string) (targetURI, srcURI string) {
	t.Helper()
	targetPath := filepath.Join(vault, "note", "100.md")
	targetURI = uriFromPath(targetPath)
	targetBody := "body without a title heading\n"
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetPath, []byte(targetBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := note.WriteMetadata(srv.cfg.MetadataPath(100), note.Metadata{Title: "Go"}); err != nil {
		t.Fatal(err)
	}
	srv.docs[targetURI] = targetBody
	srcPath := filepath.Join(vault, "note", "200.md")
	srcURI = uriFromPath(srcPath)
	srcBody := "see [[Go]] here"
	if err := os.WriteFile(srcPath, []byte(srcBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := note.WriteMetadata(srv.cfg.MetadataPath(200), note.Metadata{Title: "Source"}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.UpsertNote(&note.Note{ID: 200, Path: srcPath, Meta: note.Metadata{Title: "Source"}}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.ReplaceLinks(200, []int64{100}); err != nil {
		t.Fatal(err)
	}
	srv.docs[srcURI] = srcBody
	return targetURI, srcURI
}

func TestRenameUpdatesMetadataAndBacklinks(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI, srcURI := renameFixture(t, srv, vault)

	// Cursor on the [[Go]] link in note 200.
	edit, err := srv.rename(srcURI, position{Line: 0, Character: 6}, "Golang")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if edit == nil {
		t.Fatalf("expected a rename edit")
	}
	tEdits := edit.Changes[documentURI(targetURI)]
	if len(tEdits) != 0 {
		t.Fatalf("rename should not edit the target body: %+v", tEdits)
	}
	sEdits := edit.Changes[documentURI(srcURI)]
	if len(sEdits) != 1 || sEdits[0].NewText != "Golang" {
		t.Fatalf("backlink edit: %+v", sEdits)
	}
	if sEdits[0].Range.Start.Character != 6 || sEdits[0].Range.End.Character != 8 {
		t.Fatalf("backlink should replace only the key, got %+v", sEdits[0].Range)
	}
	meta, found, err := note.ReadMetadata(srv.cfg.MetadataPath(100))
	if err != nil || !found || meta.Title != "Golang" {
		t.Fatalf("metadata title not updated: found=%v meta=%+v err=%v", found, meta, err)
	}
}

func TestCheckedRenameRefusesChangedTarget(t *testing.T) {
	srv, vault := setupServer(t)
	_, srcURI := renameFixture(t, srv, vault)
	// The prompt targeted Go, but the link under the original cursor now points to Source.
	srv.docs[srcURI] = "see [[Source]] here"
	result, err := srv.renameChecked(srcURI, position{Character: 6}, "Unexpected", 100, "Go")
	if err == nil || !strings.Contains(err.Error(), "target changed") || result.Edit != nil {
		t.Fatalf("stale rename returned %+v, %v", result, err)
	}
	for id, title := range map[int64]string{100: "Go", 200: "Source"} {
		meta, found, err := note.ReadMetadata(srv.cfg.MetadataPath(id))
		if err != nil || !found || meta.Title != title {
			t.Fatalf("note %d changed after a stale rename: %+v, %v", id, meta, err)
		}
	}
}

func TestRenameRewritesClosedBacklinkOnDisk(t *testing.T) {
	srv, vault := setupServer(t)
	_, srcURI := renameFixture(t, srv, vault)
	// The backlink note is not open in the editor, so a workspace edit could not reach it.
	delete(srv.docs, srcURI)

	edit, err := srv.rename(srcURI, position{Line: 0, Character: 6}, "Golang")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if edit != nil {
		t.Fatalf("closed backlink should be written to disk, not returned as an edit: %+v", edit)
	}
	srcPath := filepath.Join(vault, "note", "200.md")
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != "see [[Golang]] here" {
		t.Fatalf("closed backlink not rewritten on disk, got %q", got)
	}
	meta, found, err := note.ReadMetadata(srv.cfg.MetadataPath(100))
	if err != nil || !found || meta.Title != "Golang" {
		t.Fatalf("metadata title not updated: found=%v meta=%+v err=%v", found, meta, err)
	}
}

func TestRenameCurrentNoteWithoutH1(t *testing.T) {
	srv, vault := setupServer(t)
	targetURI, srcURI := renameFixture(t, srv, vault)

	// Cursor anywhere in the current note body renames its metadata title when not on a link.
	edit, err := srv.rename(targetURI, position{Line: 0, Character: 2}, "Golang")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if edit == nil {
		t.Fatalf("expected a rename edit from the current note")
	}
	if e := edit.Changes[documentURI(targetURI)]; len(e) != 0 {
		t.Fatalf("rename should not edit the target body: %+v", e)
	}
	if e := edit.Changes[documentURI(srcURI)]; len(e) != 1 || e[0].NewText != "Golang" {
		t.Fatalf("backlink edit: %+v", e)
	}
	meta, found, err := note.ReadMetadata(srv.cfg.MetadataPath(100))
	if err != nil || !found || meta.Title != "Golang" {
		t.Fatalf("metadata title not updated: found=%v meta=%+v err=%v", found, meta, err)
	}
}

func TestRenameUnresolvedLinkDoesNothing(t *testing.T) {
	srv, vault := setupServer(t)
	uri := uriFromPath(filepath.Join(vault, "note", "200.md"))
	srv.docs[uri] = "see [[Nope]]"

	edit, err := srv.rename(uri, position{Line: 0, Character: 6}, "X")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if edit != nil {
		t.Fatalf("unresolved link should not rename, got %+v", edit)
	}
}

func TestRenameToSameNameDoesNothing(t *testing.T) {
	srv, vault := setupServer(t)
	_, srcURI := renameFixture(t, srv, vault)

	edit, err := srv.rename(srcURI, position{Line: 0, Character: 6}, "Go")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if edit != nil {
		t.Fatalf("renaming to the same name should be a no-op, got %+v", edit)
	}
}

func TestServeEndsCleanlyOnPartialMessage(t *testing.T) {
	srv, _ := setupServer(t)
	// The header promises more bytes than the stream delivers, like Neovim closing stdin mid shutdown.
	err := srv.Serve(strings.NewReader("Content-Length: 100\r\n\r\n{}"), io.Discard)
	if err != nil {
		t.Fatalf("a partial message should end the session cleanly, got %v", err)
	}
}

func TestServeEndsCleanlyOnEOF(t *testing.T) {
	srv, _ := setupServer(t)
	if err := srv.Serve(strings.NewReader(""), io.Discard); err != nil {
		t.Fatalf("EOF should end cleanly, got %v", err)
	}
}

func TestShutdownResponseIncludesNullResult(t *testing.T) {
	srv, _ := setupServer(t)
	resp := srv.handleRequest(rpcMessage{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "shutdown",
	})
	body, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"result":null`) {
		t.Fatalf("shutdown response should include a null result, got %s", body)
	}
}

func TestIsDisconnect(t *testing.T) {
	for _, err := range []error{io.EOF, io.ErrUnexpectedEOF, os.ErrClosed, syscall.EPIPE} {
		if !isDisconnect(err) {
			t.Fatalf("%v should count as a disconnect", err)
		}
	}
	if isDisconnect(errors.New("boom")) {
		t.Fatalf("a generic error should not count as a disconnect")
	}
}

func jsonMarshalRaw(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	return json.RawMessage(b), err
}

func publishedDiagnostics(t *testing.T, notifications []rpcMessage) publishDiagnosticsParams {
	t.Helper()
	if len(notifications) != 1 {
		t.Fatalf("expected one notification, got %+v", notifications)
	}
	if notifications[0].Method != "textDocument/publishDiagnostics" {
		t.Fatalf("expected publishDiagnostics notification, got %+v", notifications[0])
	}
	var params publishDiagnosticsParams
	if err := json.Unmarshal(notifications[0].Params, &params); err != nil {
		t.Fatalf("unmarshal publish diagnostics params: %v", err)
	}
	return params
}

func targetString(link documentLink) string {
	if link.Target == nil {
		return ""
	}
	return string(*link.Target)
}

func completionEdit(item *completionItem) *textEdit {
	if item == nil || item.TextEdit == nil {
		return nil
	}
	edit, ok := item.TextEdit.Value.(textEdit)
	if !ok {
		return nil
	}
	return &edit
}

func completionLabelsContain(items []completionItem, label string) bool {
	return countLabel(items, label) > 0
}

func countLabel(items []completionItem, label string) int {
	n := 0
	for _, item := range items {
		if item.Label == label {
			n++
		}
	}
	return n
}

func completionItemByLabel(items []completionItem, label string) *completionItem {
	for i := range items {
		if items[i].Label == label {
			return &items[i]
		}
	}
	return nil
}

func completionDocumentation(item *completionItem) string {
	if item == nil || item.Documentation == nil {
		return ""
	}
	switch doc := item.Documentation.Value.(type) {
	case protocol.MarkupContent:
		return doc.Value
	case string:
		return doc
	default:
		return ""
	}
}

func stringSliceContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// TestFeaturesIgnoreFilesOutsideVault verifies the server treats markdown that is not a track note
// (outside the vault, or under .track) as inert: no links, definition, references, completion, or
// code actions. Editors commonly attach this server to all markdown, so this gate matters.
func TestFeaturesIgnoreVaultOutsiders(t *testing.T) {
	srv, vault := setupServer(t)

	outside := uriFromPath(filepath.Join(filepath.Dir(vault), "outside-readme.md"))
	dotTrack := uriFromPath(filepath.Join(vault, ".track", "notes-scratch.md"))
	nonMarkdown := uriFromPath(filepath.Join(vault, "note", "200.txt"))
	body := "[[Go]] and [[Golang]]"

	for _, uri := range []string{outside, dotTrack, nonMarkdown} {
		srv.docs[uri] = body

		links, err := srv.documentLinks(uri)
		if err != nil || len(links) != 0 {
			t.Fatalf("documentLinks(%q) = %+v, %v; want empty", uri, links, err)
		}
		loc, err := srv.definition(uri, position{Line: 0, Character: 3})
		if err != nil || loc != nil {
			t.Fatalf("definition(%q) = %+v, %v; want nil", uri, loc, err)
		}
		refs, err := srv.references(uri, position{Line: 0, Character: 3})
		if err != nil || len(refs) != 0 {
			t.Fatalf("references(%q) = %+v, %v; want empty", uri, refs, err)
		}
		items, err := srv.completion(uri, position{Line: 0, Character: 3})
		if err != nil || len(items) != 0 {
			t.Fatalf("completion(%q) = %+v, %v; want empty", uri, items, err)
		}
		actions, err := srv.codeActions(uri, rangeValue{Start: position{Line: 0, Character: 0}, End: position{Line: 0, Character: 3}})
		if err != nil || len(actions) != 0 {
			t.Fatalf("codeActions(%q) = %+v, %v; want empty", uri, actions, err)
		}
		backs, err := srv.backlinks(uri)
		if err != nil || len(backs) != 0 {
			t.Fatalf("backlinks(%q) = %+v, %v; want empty", uri, backs, err)
		}
	}
}

// TestInVaultClassification pins the boundary cases of the vault membership check.
func TestInVaultClassification(t *testing.T) {
	srv, vault := setupServer(t)
	cases := []struct {
		path string
		want bool
	}{
		{filepath.Join(vault, "note", "100.md"), true},
		{filepath.Join(vault, "journal", "20260531.md"), true},
		{filepath.Join(vault, "template", "100.template.md"), false},
		{filepath.Join(vault, "100.md"), false},
		{filepath.Join(vault, "note", "abc.md"), false},
		{filepath.Join(vault, ".track", "x.md"), false},
		{filepath.Join(vault, "note.txt"), false},
		{filepath.Join(filepath.Dir(vault), "elsewhere.md"), false},
	}
	for _, c := range cases {
		if got := srv.inVault(uriFromPath(c.path)); got != c.want {
			t.Fatalf("inVault(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestInVaultAllowsRealpathUnderSymlinkedVault(t *testing.T) {
	srv, vault := setupServer(t)
	parent := filepath.Dir(vault)
	link := filepath.Join(parent, "vault-link")
	if err := os.Symlink(vault, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	srv.cfg.VaultDir = link

	if !srv.inVault(uriFromPath(filepath.Join(vault, "note", "100.md"))) {
		t.Fatalf("realpath under symlinked vault should be in vault")
	}
}
