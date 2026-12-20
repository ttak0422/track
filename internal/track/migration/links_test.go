package migration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
)

func TestMigrationLinksProseOnly(t *testing.T) {
	resolver := linkResolver{local: &linkVault{cfg: &config.Config{}, titles: map[string][]int64{"A": {11}, "図": {33}}}}
	code := "`a span\n[[A]]`\n\n    [[A]]\n\n> `[[A]]`\n\n" +
		"[[A]](https://example.com)\n![map](assets/[[A]].png)\n[link](https://example.com/[[A]])\n\n"
	raw := code + "前 [[図]] [[A|name]]\n![[A##Heading]] :lines 1-2"
	want := code + "前 [[id:33|図]] [[id:11|name]]\n![[id:11##Heading|A##Heading]] :lines 1-2"
	report := LinkReport{}
	if got := resolver.rewrite(&report, "page/2.md", raw); got != want || report.Rewritten != 3 {
		t.Fatalf("got %q, report %+v", got, report)
	}
}

func TestMigrationLinksRejectsChangedFileBeforeFirstWrite(t *testing.T) {
	vault := t.TempDir()
	cfg := &config.Config{VaultDir: vault}
	for _, dir := range []string{"page", ".track"} {
		if err := os.Mkdir(filepath.Join(vault, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	first, second := filepath.Join(vault, "page/1.md"), filepath.Join(vault, "page/2.md")
	if err := os.WriteFile(first, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	edits := []linkEdit{{"page/1.md", []byte("original"), []byte("new")}, {"page/2.md", []byte("original"), []byte("new")}}
	if _, err := applyLinks(cfg, edits); err == nil {
		t.Fatal("overwrote changed source")
	}
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("1.md", second); err != nil {
		t.Fatal(err)
	}
	if _, err := applyLinks(cfg, edits); err == nil {
		t.Fatal("overwrote symlink")
	}
	if got, err := os.ReadFile(first); err != nil || string(got) != "original" {
		t.Fatalf("unexpected partial write: %s %v", got, err)
	}
}
