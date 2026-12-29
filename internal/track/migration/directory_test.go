package migration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDirectoryTitlesAndPublishedAddresses(t *testing.T) {
	bodies := map[string]string{
		"babel.md":          "# Babel\n",
		"blocks.md":         "~~~md\n# Not the title\n~~~\n# Blocks\n# Later\n",
		"charts.md":         "---\ntitle: Charts\n---\n\nText\n",
		"cli.md":            "---\ntitle: Old title\n---\n# CLI\n",
		"child/fallback.MD": "## Heading\n",
		"sub/other.md":      "---\n# Other\n---\n",
	}
	var r DirectoryReport
	when := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	_, err := r.prepare(bodies, when)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ title, origin string }{
		{"Babel", "h1"}, {"Blocks", "h1"}, {"Charts", "frontmatter"}, {"fallback", "filename"}, {"CLI", "h1"}, {"Other", "h1"},
	} {
		page := r.Files[i]
		if page.ID != when.UnixMilli()+int64(i) || page.Title != want.title || page.TitleSource != want.origin {
			t.Errorf("%+v, want %+v", page, want)
		}
	}
	// cli.md was the fourth top-level file before the help vault migration.
	// Nested files and the newly assigned document IDs must not move its URL.
	if r.Files[4].Slug != "5bsKWpzrLcdY0SkLtwsCr9" || r.Files[3].Slug != "" {
		t.Fatal(r.Files)
	}
	if got, err := importTime(r.Token); err != nil || !got.Equal(when) {
		t.Fatalf("preview time %v, %v", got, err)
	}
}

func TestDirectoryRewritesOnlyDocumentLinks(t *testing.T) {
	targets := newDirectoryTargets()
	for _, page := range []ImportedPage{
		{Source: "main.md", ID: 1, Title: "Main", Path: "page/1.md"},
		{Source: "sub/guide book.md", ID: 2, Title: "Guide", Path: "page/2.md"},
	} {
		if err := targets.add(page); err != nil {
			t.Fatal(err)
		}
	}
	header := "---\r\ntitle: '[[Guide]]'\r\n---\r\n"
	line := "[[Guide#^step|first]] [[guide book]] [[sub/guide book.md|alias]] [link](<sub/guide%20book.md?lang=en#intro> \"title\")"
	want := "[[id:2#^step|first]] [[id:2|guide book]] [[id:2|alias]] [link](<2.md?lang=en#intro> \"title\")"
	unchanged := strings.Join([]string{
		"", "`[[Guide]] [inline](main.md)`", "![image](main.md) [remote](https://example.com/main.md)",
		"[missing](missing.md) [outside](../main.md) [[unknown]] [[remote:Guide|outside]]",
		"````md", "```", "[[Guide]] [code](main.md)", "```", "````",
		"~~~", "[[Guide]]", "~~~", "",
	}, "\r\n")
	var report DirectoryReport
	got, err := targets.rewrite(&report, "main.md", header+line+unchanged)
	if err != nil || got != header+want+unchanged {
		t.Fatalf("got %q, %v", got, err)
	}
	if report.Rewritten != 4 || len(report.Diff) != 1 || report.Diff[0].Line != 4 || len(report.Skipped) != 4 {
		t.Fatal(report)
	}
}

func TestDirectoryRejectsAmbiguousTitlesAndLinks(t *testing.T) {
	when := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"a.md": "# Same", "b.md": "# Same"}, "duplicate title"},
		{map[string]string{"a.md": "# id:8"}, "reserves id:"},
		{map[string]string{"a.md": "# My file\n[[a]]", "b.md": "# a"}, "ambiguous wiki link"},
		{map[string]string{"a.md": "# One\n[[name]]", "nested/name.md": "# Two", "name.md": "# Three"}, "ambiguous wiki link"},
		{map[string]string{"a.md": "# One\n[[sub/file]]", "sub/file.md": "# Two", "other.md": "# sub/file"}, "ambiguous wiki link"},
		{map[string]string{"a.md": "# One", "a.MD": "# Two"}, "duplicate top-level filename stem"},
	} {
		var r DirectoryReport
		if _, err := r.prepare(tc.files, when); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("got %v, want %q", err, tc.want)
		}
	}
	var r DirectoryReport
	files, err := r.prepare(map[string]string{"a.md": "# My file\n[[./a.md]]", "b.md": "# a"}, when)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("[[id:%d|./a.md]]", r.Files[0].ID)
	if !strings.Contains(string(files[r.Files[0].Path]), want) {
		t.Fatal(r.Diff)
	}
}

func TestDirectoryRejectsPartialAndIndirectInputs(t *testing.T) {
	for name, data := range map[string]string{
		"binary.md": "\x00", "invalid.md": "\xff", "legacy.md": "text\n<!--track\ntitle: Test\n-->\n",
		".track": "marker", "empty.txt": "other",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := readDirectory(dir); err == nil {
				t.Fatal("input accepted")
			}
		})
	}
	for _, name := range []string{"outside.md", "folder"} {
		t.Run(name, func(t *testing.T) {
			dir, target := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "valid.md"), []byte("# valid"), 0600); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(target, "outside.md")
			if err := os.WriteFile(file, []byte("private"), 0600); err != nil {
				t.Fatal(err)
			}
			if name == "outside.md" {
				target = file
			}
			if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			if _, err := readDirectory(dir); err == nil || !strings.Contains(err.Error(), "symbolic link") {
				t.Fatalf("symlink accepted: %v", err)
			}
		})
	}
}
