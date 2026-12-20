package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linkFixture(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0640); err != nil {
		t.Fatal(err)
	}
	return path
}

func linkDocument(t *testing.T, root, kind, id, title, body string) string {
	t.Helper()
	linkFixture(t, root, ".track/notes/"+id+".yaml", "version: 10\ntitle: '"+title+"'\n")
	return linkFixture(t, root, kind+"/"+id+".md", body)
}

func assertLinkFile(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Fatalf("%s: %q (%v), want %q", path, b, err, want)
	}
}

func TestMigrationLinksReviewApply(t *testing.T) {
	root := t.TempDir()
	linkFixture(t, root, ".track/config.yml", "link_format: id-v1\n")
	linkDocument(t, root, "page", "11", "A", "")
	linkDocument(t, root, "record", "12", "123", "")
	linkDocument(t, root, "journal", "20261220", "Journal", "")
	suffix := "`[[A]]`\r\n~~~md\r\n[[A]]\r\n~~~\r\n[link](https://example.com) ![map](assets/map.png) [[id:11|A]]\r\n\r\n"
	raw := "before [[A]] [[123##Heading]] [[A#^item|  an explicit | label  ]]\r\n![[Journal]] :lines 2-3\r\n" + suffix
	want := "before [[id:11|A]] [[id:12##Heading|123##Heading]] [[id:11#^item|  an explicit | label  ]]\r\n![[id:20261220|Journal]] :lines 2-3\r\n" + suffix
	path := linkDocument(t, root, "record", "13", "Source", raw)
	preview, code := runIn(t, root, "migrate-links")
	if code != 0 || preview["applied"] != false || preview["rewritten_links"] != float64(4) || len(preview["diff"].([]any)) != 2 {
		t.Fatalf("preview: %#v", preview)
	}
	assertLinkFile(t, path, raw)
	token := preview["token"].(string)
	if _, err := os.Stat(filepath.Join(root, ".test-cache")); !os.IsNotExist(err) {
		t.Fatalf("preview created cache: %v", err)
	}
	// An unrelated line in a reviewed file changed without affecting any diff hunk.
	linkFixture(t, root, "record/13.md", raw+"edit\n")
	if got, code := runIn(t, root, "migrate-links", "--apply", token); code == 0 || !strings.Contains(got["error"].(string), "preview") {
		t.Fatalf("accepted changed source: %#v", got)
	}
	assertLinkFile(t, path, raw+"edit\n")
	linkFixture(t, root, "record/13.md", raw)
	applied, code := runIn(t, root, "migrate-links", "--apply", token)
	if code != 0 || applied["applied"] != true {
		t.Fatalf("apply: %#v", applied)
	}
	assertLinkFile(t, path, want)
	assertLinkFile(t, filepath.Join(applied["backup"].(string), "record/13.md"), raw)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("mode: %v %v", info, err)
	}
	if again, code := runIn(t, root, "migrate-links"); code != 0 || again["rewritten_links"] != float64(0) {
		t.Fatalf("second pass: %#v", again)
	}
	if got, code := runIn(t, root, "migrate-links", "--apply", token); code == 0 {
		t.Fatalf("replayed preview: %#v", got)
	}
}

func TestMigrationLinksResolvesRegisteredVaultsConservatively(t *testing.T) {
	root, work := t.TempDir(), t.TempDir()
	linkFixture(t, root, ".track/config.yml", "link_format: id-v1\n")
	linkDocument(t, root, "note", "1", "Local", "")
	linkDocument(t, root, "note", "2", "Dup", "")
	linkDocument(t, root, "note", "3", "Dup", "")
	linkDocument(t, root, "note", "4", "[unsafe]", "")
	remote := linkDocument(t, work, "note", "1", "Paper", "[[Other]]")
	linkDocument(t, work, "note", "2", "Other", "")
	linkDocument(t, work, "note", "3", "id:2", "")
	unchanged := "[[Dup]] [[Missing]] [[off:A]] [[work:Other]] [[id:bad]] [[[unsafe]]] [[Local| ]]"
	raw := "[[home:Local]] [[work:Paper#^item]]\n" + unchanged
	path := linkDocument(t, root, "note", "9", "Source", raw)
	registry := map[string]string{"home": root, "work": work, "off": filepath.Join(t.TempDir(), "missing")}
	preview, code := runWithRegistry(t, root, registry, "migrate-links")
	if code != 0 || preview["rewritten_links"] != float64(2) || len(preview["skipped"].([]any)) != 7 {
		t.Fatalf("preview: %#v", preview)
	}
	token := preview["token"].(string)
	collision := linkDocument(t, work, "note", "4", "Paper", "")
	if got, code := runWithRegistry(t, root, registry, "migrate-links", "--apply", token); code == 0 {
		t.Fatalf("accepted ambiguous remote: %#v", got)
	}
	assertLinkFile(t, path, raw)
	if err := os.Remove(collision); err != nil {
		t.Fatal(err)
	}
	if applied, code := runWithRegistry(t, root, registry, "migrate-links", "--apply", token); code != 0 {
		t.Fatalf("apply: %#v", applied)
	}
	assertLinkFile(t, path, "[[id:1|home:Local]] [[work:id:1#^item|work:Paper#^item]]\n"+unchanged)
	assertLinkFile(t, remote, "[[Other]]")
}

func TestMigrationLinksRequiresOptInAndCompleteSource(t *testing.T) {
	root := t.TempDir()
	linkDocument(t, root, "note", "1", "Old", "[[Old]]")
	for _, args := range [][]string{{"migrate-links"}, {"migrate-links", "--apply"}, {"migrate-links", "--apply="}, {"migrate-links", "extra"}} {
		if got, code := runIn(t, root, args...); code == 0 {
			t.Fatalf("accepted %v: %#v", args, got)
		}
	}
	linkFixture(t, root, ".track/config.yml", "link_format: id-v1\n")
	linkFixture(t, root, ".track/notes/1.yaml", "title: [broken")
	if got, code := runIn(t, root, "migrate-links"); code == 0 {
		t.Fatalf("accepted incomplete source: %#v", got)
	}
}
