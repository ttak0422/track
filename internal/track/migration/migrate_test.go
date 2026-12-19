package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyPreservesDocumentsAndRefusesUnsafeOutput(t *testing.T) {
	root := t.TempDir()
	vault := filepath.Join(root, "vault")
	for name, body := range map[string]string{"note/100.md": "[[Source]]\n", "note/101.md": "![example](assets/image.png)\n", ".track/notes/100.yaml": "version: 1\ntitle: Page\n", ".track/notes/101.yaml": "version: 5\ntitle: Source\nprops:\n  track_kind: record\n", ".track/timelines/old.json": "{}", "assets/image.png": "bytes"} {
		p := filepath.Join(vault, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Run(vault, filepath.Join(vault, "inside")); err == nil {
		t.Fatal("recursive copy")
	}
	dest := filepath.Join(root, "new")
	report, err := Run(vault, dest)
	if err != nil {
		t.Fatal(err)
	}
	if report.Kind[100] != "page" || report.Kind[101] != "record" {
		t.Fatal(report.Kind)
	}
	for name, want := range map[string]string{
		"vault/note/101.md":    "![example](assets/image.png)\n",
		"new/record/101.md":    "![example](../assets/image.png)\n",
		"new/assets/image.png": "bytes",
	} {
		if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(vault, ".track/migration-v1.json")); !os.IsNotExist(err) {
		t.Fatal("source changed")
	}
	if _, err := Run(vault, dest); err == nil {
		t.Fatal("overwrite")
	}
}

func TestSplitAndRewriteLegacyGenerations(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "old")
	dest := filepath.Join(root, "v1")
	original := "[[Source|label]] [test](101.md#sample) \x60[docs](101.md)\x60\n~~~md\n[code](101.md)\n~~~\n"
	for file, body := range map[string]string{
		"note/100.md": original, "note/101.md": "[back](../note/100.md?x=1#slug)\n",
		".track/notes/100.yaml": "version: 1\ntitle: Page\n", ".track/notes/101.yaml": "version: 1\ntitle: Source\n",
		".track/gen/1/note/100.md": "[link]: <../note/101.md#abc>\n", ".track/gen/1/note/101.md": "![old](./assets/pic.png)",
		"template/4.template.md": "[src](../note/101.md)\n",
	} {
		p := filepath.Join(source, file)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := Run(source, "", 101)
	if err != nil || plan.RewrittenLinks != 5 || plan.Moves["note/101.md"] != "record/101.md" {
		t.Fatal(plan, err)
	}
	if _, err := os.Stat(filepath.Join(source, "page")); !os.IsNotExist(err) {
		t.Fatal("preview wrote the page directory")
	}
	if _, err := Run(source, dest, 999); err == nil {
		t.Fatal("missing record")
	}
	r, err := Run(source, dest, 101)
	if err != nil || r.RewrittenLinks != plan.RewrittenLinks {
		t.Fatal(r, err)
	}
	for file, want := range map[string]string{
		"old/note/100.md":               original,
		"v1/page/100.md":                "[[Source|label]] [test](../record/101.md#sample) \x60[docs](101.md)\x60\n~~~md\n[code](101.md)\n~~~\n",
		"v1/record/101.md":              "[back](../page/100.md?x=1#slug)\n",
		"v1/.track/gen/1/page/100.md":   "[link]: <../record/101.md#abc>\n",
		"v1/.track/gen/1/record/101.md": "![old](../assets/pic.png)",
		"v1/template/4.template.md":     "[src](../record/101.md)\n",
	} {
		got, err := os.ReadFile(filepath.Join(root, file))
		if err != nil || string(got) != want {
			t.Errorf("%s got %q %v", file, got, err)
		}
	}
}

func TestRewriteAttachmentDestinations(t *testing.T) {
	body := "| ![a](assets/a.png \"title\") | ![b](./assets/b.png#fragment) |\n" +
		"[ref]: <assets/diagram 1.svg>\n" +
		"![ok](../assets/a.png) [remote](https://example.org/assets/a.png) assets/a.png\n" +
		"`![code](assets/b.png)`\n~~~\n![demo](assets/c.png)\n~~~\n"
	want := "| ![a](../assets/a.png \"title\") | ![b](../assets/b.png#fragment) |\n" +
		"[ref]: <../assets/diagram 1.svg>\n" +
		"![ok](../assets/a.png) [remote](https://example.org/assets/a.png) assets/a.png\n" +
		"`![code](assets/b.png)`\n~~~\n![demo](assets/c.png)\n~~~\n"
	got, n := rewrite(body, "journal", nil)
	if n != 3 || got != want {
		t.Fatalf("%d: %q", n, got)
	}
	if again, n := rewrite(got, "journal", nil); again != want || n != 0 {
		t.Fatal(again, n)
	}
}

func TestVaultPrefixedMarkdownTargetsBecomeRelative(t *testing.T) {
	moves := map[string]string{"note/10.md": "page/10.md", "note/20.md": "record/20.md"}
	got, n := rewrite("[same](note/10.md) [other](note/20.md#details)", "page", moves)
	if n != 2 || got != "[same](10.md) [other](../record/20.md#details)" {
		t.Fatalf("rewrote %d destinations: %s", n, got)
	}
}
