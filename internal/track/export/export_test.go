package export

import (
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
)

func exportMarkdown(t *testing.T, n *note.Note, opts Options) Result {
	t.Helper()
	res, err := Export(n, NewMarkdownRenderer(), opts)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	return res
}

func TestExportFlattensWikiLinks(t *testing.T) {
	n := &note.Note{ID: 1, Body: "see [[Go]] and [[Go|ゴー]] and [[note#heading]] and [[C#]]\n"}
	got := exportMarkdown(t, n, Options{}).Markdown
	want := "see Go and ゴー and note and C#\n"
	if got != want {
		t.Fatalf("wiki flatten mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportRemovesActionLinks(t *testing.T) {
	n := &note.Note{ID: 1, Body: "[今日](<journal?offset=0>) と [会議](<note?template=mtg&title=x>) と <journal?offset=-1> ここ\n"}
	got := exportMarkdown(t, n, Options{}).Markdown
	want := "今日 と 会議 と  ここ\n"
	if got != want {
		t.Fatalf("action link mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportKeepsPlainMarkdownLink(t *testing.T) {
	n := &note.Note{ID: 1, Body: "see [docs](http://example.com) here\n"}
	got := exportMarkdown(t, n, Options{}).Markdown
	want := "see [docs](http://example.com) here\n"
	if got != want {
		t.Fatalf("plain link should be preserved:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportKeepsHeadings(t *testing.T) {
	n := &note.Note{ID: 1, Body: "# Title\n\n## Section\n\ntext\n"}
	got := exportMarkdown(t, n, Options{}).Markdown
	want := "# Title\n\n## Section\n\ntext\n"
	if got != want {
		t.Fatalf("headings should pass through:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportKeepsOldCodeAndQueryFencesVerbatim(t *testing.T) {
	for _, body := range []string{
		"```lua :name hi :results output :exports none\nprint('[[Literal]]')\n```\n",
		"~~~track-query :layout table\nTABLE title FROM [[Source]]\n~~~\n",
		"```sh :exports results\necho '<journal?offset=-1>'\n",
	} {
		n := &note.Note{ID: 1, Body: body}
		if got := exportMarkdown(t, n, Options{}).Markdown; got != body {
			t.Fatalf("export changed code: got %q want %q", got, body)
		}
	}
}

func TestExportMarkdownRoundTripsFourBacktickFence(t *testing.T) {
	// A 4-backtick block must round-trip as 4 backticks (not collapse to 3), keeping its inner ```go.
	body := "````markdown\n```go\nfunc F() {}\n```\n````\n"
	got := exportMarkdown(t, &note.Note{ID: 1, Body: body}, Options{}).Markdown
	if got != body {
		t.Fatalf("4-backtick fence should round-trip:\n got: %q\nwant: %q", got, body)
	}
}

func TestExportPlainFencePassesThrough(t *testing.T) {
	n := &note.Note{ID: 1, Body: "```\n[[Go]] stays literal\n```\n"}
	got := exportMarkdown(t, n, Options{}).Markdown
	want := "```\n[[Go]] stays literal\n```\n"
	if got != want {
		t.Fatalf("plain fence should be verbatim:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportFrontmatterDisabledByDefault(t *testing.T) {
	n := &note.Note{ID: 1, Body: "# Title\n", Meta: note.Metadata{Title: "Title", Created: "2026-06-07"}}
	got := exportMarkdown(t, n, Options{}).Markdown
	if strings.Contains(got, "---") {
		t.Fatalf("frontmatter should be off by default, got %q", got)
	}
}

func TestExportFrontmatterEnabled(t *testing.T) {
	n := &note.Note{
		ID:   1,
		Body: "# Title\n",
		Meta: note.Metadata{Title: "Title", Created: "2026-06-07", Tags: []string{"a", "b"}},
	}
	got := exportMarkdown(t, n, Options{Frontmatter: true}).Markdown
	if !strings.HasPrefix(got, "---\n") {
		t.Fatalf("frontmatter should lead the output, got %q", got)
	}
	if !strings.Contains(got, "title: Title") || !strings.Contains(got, "created: \"2026-06-07\"") {
		t.Fatalf("frontmatter fields missing, got %q", got)
	}
	if !strings.Contains(got, "# Title") {
		t.Fatalf("body should follow frontmatter, got %q", got)
	}
}

func TestExportBracketedWikiTitles(t *testing.T) {
	n := &note.Note{ID: 1, Body: "see [[[test]]] and [[outer [inner [nested]]|label [draft]]] and `[[[code]]]`\n"}
	got := exportMarkdown(t, n, Options{}).Markdown
	want := "see [test] and label [draft] and `[[[code]]]`\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExportStableIDsUseDisplayOnlyAndKeepExternalURLs(t *testing.T) {
	body := "[[id:200#Heading|Readable]] [[work:id:200#^block|External note]] [[200]] [web](https://example.com/id:200)\n"
	got := exportMarkdown(t, &note.Note{ID: 1, Body: body}, Options{}).Markdown
	want := "Readable External note 200 [web](https://example.com/id:200)\n"
	if got != want {
		t.Fatalf("got %q; want %q", got, want)
	}
	if got := renderWeb(t, body); got != body {
		t.Fatalf("web changed stable targets: %q", got)
	}
}

func TestBatchRendererResolvesRelativeLinksPerDocument(t *testing.T) {
	report := BatchResult{Files: []BatchFile{{ID: 1, Path: "one.md"}, {ID: 2, Path: "two.md"}}}
	inputs := map[int64]sourceFile{1: {path: "a/next.md"}, 2: {path: "b/next.md"}}
	r := newBatchRenderer(&config.Config{}, nil, inputs, &report)
	for _, tc := range []struct{ path, want string }{
		{"a/current.md", "[next](one.md)\n"},
		{"b/current.md", "[next](two.md)\n"},
		{"a/current.md", "[next](one.md)\n"},
	} {
		got, err := Export(&note.Note{Path: tc.path, Body: "[next](next.md)"}, r, Options{})
		if err != nil || got.Markdown != tc.want {
			t.Fatalf("export %s = %q, %v, want %q", tc.path, got.Markdown, err, tc.want)
		}
	}
	if report.Linked != 3 || report.Flattened != 0 {
		t.Fatalf("unexpected batch totals: %+v", report)
	}
}
