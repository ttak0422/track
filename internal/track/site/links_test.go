package site

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
)

func TestGraphEdgesUsePublishedSourceLines(t *testing.T) {
	cfg, s := vaultStore(t)
	cfg.LinkFormat = link.IDFormat
	const source = "# Source\n\n[earlier](200.md#Section)\n" +
		"[[id:200#Section|label]] [[Target]] [again](./200.md)\n" +
		"`[[Target]]` ![image](200.md) [[Outside]]\n" +
		"~~~md\n[[Target]] [example](200.md)\n~~~\n" +
		"![[id:200#Section]]\n"
	writeVaultNote(t, cfg, 100, "Source", source)
	writeVaultNoteMeta(t, cfg, 200, "# Section\n\n[[Source]]\n", note.Metadata{Title: "Target", Slug: "target-page"})
	writeVaultNote(t, cfg, 300, "Outside", "[[Source]]\n")
	out := buildAll(t, cfg, s, 100, 200)
	graph := readJSON[struct{ Graph jsonGraph }](t, filepath.Join(out, "data", "graph.json")).Graph
	if len(graph.Edges) != 2 {
		t.Fatalf("edges outside the selected graph: %+v", graph.Edges)
	}
	for _, e := range graph.Edges {
		switch {
		case e.SourceID == PublishID(100) && e.TargetID == "target-page":
			if !slices.Equal(e.SourceLines, []int{3, 4, 9}) {
				t.Errorf("forward links: %+v", e)
			}
		case e.SourceID == "target-page" && e.TargetID == PublishID(100):
			if !slices.Equal(e.SourceLines, []int{3}) {
				t.Errorf("reverse link: %+v", e)
			}
		default:
			t.Errorf("unexpected edge: %+v", e)
		}
	}
}

func TestGraphEdgesFollowExpandedBodyWithoutAddingGeneratedEdges(t *testing.T) {
	cfg, s := vaultStore(t)
	const source = "```dashboard\ntitle: Shortcut\npinned: [Extra]\n```\n\nExplicit [[Target]].\n"
	writeVaultNote(t, cfg, 100, "Source", source)
	writeVaultNote(t, cfg, 200, "Target", "Target.\n")
	writeVaultNote(t, cfg, 300, "Extra", "Extra.\n")
	out := buildAll(t, cfg, s, 100, 200, 300)
	body := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json")).Note.Body
	line := slices.Index(strings.Split(body, "\n"), "Explicit [[Target]].") + 1
	if line == 0 || line == 6 || !strings.Contains(body, "[[Extra]]") {
		t.Fatalf("expected dashboard expansion to move the reference: %q", body)
	}
	graph := readJSON[struct{ Graph jsonGraph }](t, filepath.Join(out, "data", "graph.json")).Graph
	if len(graph.Edges) != 1 || graph.Edges[0].TargetID != PublishID(200) ||
		!slices.Equal(graph.Edges[0].SourceLines, []int{line}) {
		t.Fatalf("expected only the existing edge on line %d: %+v", line, graph.Edges)
	}
}

func TestBuildStableLinksPublishOpaqueIdentity(t *testing.T) {
	cfg, s := vaultStore(t)
	cfg.LinkFormat = link.IDFormat
	cfg.VaultName = "main"
	body := "[[id:200#Section|Old title]] [[200]] [[id:404|Missing]]\n![[id:200#^part|Excerpt]]\n\n[External](https://example.com/id:200)\n"
	body += "\n[[id:" + PublishID(200) + "|Invalid numeric ID]]\n"
	writeVaultNote(t, cfg, 100, "Home", body)
	writeVaultNoteMeta(t, cfg, 200, "# Section\n\nIncluded ^part\n", note.Metadata{Title: "Current title", Slug: "existing-page", Props: map[string]any{"up": "[[id:100]]"}})
	writeVaultNote(t, cfg, 300, "200", "numeric title\n")
	out := buildAll(t, cfg, s, 100, 200, 300)
	root := readJSON[jsonNoteResponse](t, filepath.Join(out, "data", "note", PublishID(100)+".json"))
	key := "id:" + PublishID(200)
	if !strings.Contains(root.Note.Body, "[["+key+"#Section|Old title]]") || !strings.Contains(root.Note.Body, "[[200]]") {
		t.Fatalf("body: %s", root.Note.Body)
	}
	if !strings.Contains(root.Note.Body, "https://example.com/id:200") {
		t.Fatal("external URL changed")
	}
	if len(root.Note.Includes) != 1 || root.Note.Includes[0].Error != "" || strings.Join(root.Note.Includes[0].Lines, "\n") != "Included" {
		t.Fatalf("includes: %+v", root.Note.Includes)
	}
	dict := readJSON[map[string]jsonRef](t, filepath.Join(out, "data", "resolve.json"))
	if dict[key].NoteID != "existing-page" || dict["200"].NoteID != PublishID(300) {
		t.Fatalf("dictionary: %+v", dict)
	}
	invalid := publishedLinkKey("id:"+PublishID(200), cfg.LinkFormat, cfg.VaultName)
	if invalid == key || dict[invalid].NoteID != "" {
		t.Fatal("invalid source ID acquired a published target")
	}
	if _, ok := dict["id:200"]; ok {
		t.Fatal("raw ID leaked into dictionary")
	}
	if _, ok := dict["id:"+PublishID(404)]; ok {
		t.Fatal("unpublished ID resolved")
	}
	if len(root.Children) != 1 || root.Children[0].NoteID != "existing-page" {
		t.Fatalf("ID hierarchy: %+v", root.Children)
	}
}

func TestPublishBodyLinksKeepsLegacyAndCodeLiteral(t *testing.T) {
	const code = "````markdown\n```text\n[[id:200]]\n```\n````\n~~~track-query\nTABLE [[id:200]]\n~~~\n"
	body := "[[id:200|Legacy]]\n" + code
	if got := publishBodyLinks(body, "", ""); got != body {
		t.Fatalf("legacy changed: %q", got)
	}
	got := publishBodyLinks(body, link.IDFormat, "")
	if !strings.Contains(got, code) {
		t.Fatalf("code changed: %q", got)
	}
	if !strings.Contains(got, "[[id:"+PublishID(200)+"|Legacy]]") {
		t.Fatalf("ID not published: %q", got)
	}
}
