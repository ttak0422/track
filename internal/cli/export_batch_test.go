//go:build darwin || linux

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func batchFixture(t *testing.T, vault, name, content string) {
	t.Helper()
	path := filepath.Join(vault, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func batchRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestExportBatchSelections(t *testing.T) {
	vault := t.TempDir()
	batchFixture(t, vault, "page/101.md", "searchable page\n")
	batchFixture(t, vault, ".track/notes/101.yaml", "version: 3\ntitle: Introduction\ntags: [guides]\n")
	batchFixture(t, vault, "record/102.md", "searchable record #guides\n")
	batchFixture(t, vault, ".track/notes/102.yaml", "version: 3\ntitle: Results\n")
	batchFixture(t, vault, "page/103.md", "other #guides/local\n")
	batchFixture(t, vault, "journal/20261010.md", "searchable journal #guides\n")
	batchFixture(t, vault, "assets/104.md", "do not copy this\n")
	batchFixture(t, vault, "template/105.template.md", "do not copy this either\n")
	for _, tc := range []struct {
		args []string
		ids  []int
	}{
		{[]string{"--all"}, []int{101, 102, 103}},
		{[]string{"--all", "--include-journals"}, []int{101, 102, 103, 20261010}},
		{[]string{"--id", "102,101", "--id", "20261010"}, []int{101, 102, 20261010}},
		{[]string{"--tag", "guides"}, []int{101, 102}},
		{[]string{"--tag", "#guides", "--include-journals"}, []int{101, 102, 20261010}},
		{[]string{"--query", "searchable", "--scope", "body"}, []int{101, 102}},
		{[]string{"--query", "searchable", "--include-journals"}, []int{101, 102, 20261010}},
		{[]string{"--query", "results", "--scope", "title"}, []int{102}},
		{[]string{"--query", "page/103.md", "--scope", "path"}, []int{103}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			res, code := runIn(t, vault, append([]string{"export", "--out", out}, tc.args...)...)
			if code != 0 || res["path"] != out {
				t.Fatalf("export: %v", res)
			}
			files := res["files"].([]any)
			entries, err := os.ReadDir(out)
			if err != nil || len(entries) != len(tc.ids) || len(files) != len(tc.ids) {
				t.Fatalf("got %v, %v, %v; want %v", files, entries, err, tc.ids)
			}
			for i, id := range tc.ids {
				name := fmt.Sprintf("%d.md", id)
				if !reflect.DeepEqual(files[i], map[string]any{"id": float64(id), "path": name}) {
					t.Fatalf("unexpected mapping: %v", files)
				}
				batchRead(t, filepath.Join(out, name))
			}
		})
	}
}

func TestExportBatchLinksStayInSelection(t *testing.T) {
	vault := t.TempDir()
	writeVaultConfig(t, vault, "link_format: id-v1\n")
	body := strings.Join([]string{
		"[[Topic]] [[id:102##Section|label [v2]]] [[Duplicate]] [[other:id:102|external]] [[id:999|unknown]]",
		"[chosen](<../record/%31%30%32.md?q#part> \"title\") [excluded](103.md) [outside](../../secret.md) [web](<https://example.org/102.md>)",
		"[today](<journal?offset=0>) <note?template=demo> ![[Topic]]",
		"`[[Topic]] [x](102.md) [do](<note?x>)` ![diagram](../assets/example.png)",
		"~~~~markdown", "~~~", "[[Topic]] [x](102.md) <note?x>", "~~~", "~~~~", "",
	}, "\n")
	batchFixture(t, vault, "page/101.md", body)
	batchFixture(t, vault, ".track/notes/101.yaml", "version: 3\ntitle: Duplicate\n")
	batchFixture(t, vault, "record/102.md", "## Section\n[[id:101|back]]\n")
	batchFixture(t, vault, ".track/notes/102.yaml", "version: 3\ntitle: Topic\n")
	batchFixture(t, vault, "page/103.md", "sensitive\n")
	batchFixture(t, vault, ".track/notes/103.yaml", "version: 3\ntitle: Duplicate\n")
	out := filepath.Join(t.TempDir(), "out")
	res, code := runWithRegistry(t, vault, map[string]string{"home": vault, "other": filepath.Join(t.TempDir(), "offline")}, "export", "--id", "101", "--id", "102", "--frontmatter", "--out", out)
	if code != 0 {
		t.Fatal(res)
	}
	got := batchRead(t, filepath.Join(out, "101.md"))
	for _, want := range []string{
		"---\ntitle: Duplicate\n---\n",
		"[Topic](102.md) [label \\[v2\\]](102.md#section) Duplicate external unknown",
		"[chosen](<102.md?q#part> \"title\") excluded outside [web](<https://example.org/102.md>)",
		"today  \\![Topic](102.md)",
		body[strings.Index(body, "`"):],
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, vault) || strings.Contains(got, "sensitive") || strings.Contains(got, "103.md") {
		t.Fatalf("unselected target leaked: %q", got)
	}
	if !strings.Contains(batchRead(t, filepath.Join(out, "102.md")), "[back](101.md)") {
		t.Fatal("missing backlink")
	}
	if batchRead(t, filepath.Join(vault, "page/101.md")) != body {
		t.Fatal("source changed")
	}
}

func TestExportBatchRefusesPartialOrAmbiguousInput(t *testing.T) {
	for name, setup := range map[string]func(*testing.T, string){
		"invalid metadata": func(t *testing.T, v string) { batchFixture(t, v, ".track/notes/102.yaml", "version: 3\ntitle: [") },
		"missing cached note": func(t *testing.T, v string) {
			if err := os.Remove(filepath.Join(v, "note/102.md")); err != nil {
				t.Fatal(err)
			}
		},
		"missing cached sidecar": func(t *testing.T, v string) {
			if err := os.Remove(filepath.Join(v, ".track/notes/102.yaml")); err != nil {
				t.Fatal(err)
			}
		},
		"duplicate ID": func(t *testing.T, v string) { batchFixture(t, v, "journal/102.md", "other") },
		"symlink": func(t *testing.T, v string) {
			if err := os.Symlink(filepath.Join(v, "note/101.md"), filepath.Join(v, "note/103.md")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			vault := t.TempDir()
			batchFixture(t, vault, "note/101.md", "first\n")
			batchFixture(t, vault, "note/102.md", "second\n")
			batchFixture(t, vault, ".track/notes/102.yaml", "version: 3\ntitle: Second\n")
			if res, code := runIn(t, vault, "reindex"); code != 0 {
				t.Fatal(res)
			}
			setup(t, vault)
			out := filepath.Join(t.TempDir(), "out")
			if res, code := runIn(t, vault, "export", "--query", "first", "--out", out); code == 0 || res["error"] == nil {
				t.Fatal(res)
			}
			if _, err := os.Lstat(out); !os.IsNotExist(err) {
				t.Fatalf("unexpected destination: %v", err)
			}
		})
	}
}

func TestExportBatchRejectsConflictsAndEmptySelections(t *testing.T) {
	vault := t.TempDir()
	batchFixture(t, vault, "note/101.md", "first\n")
	for _, args := range [][]string{
		{"--all", "--id", "101"}, {"--all", "--title", "first"}, {"--tag", "x", "--query", "first"},
		{"--tag", ""}, {"--query", " "}, {"--query", "missing"}, {"--query", "test", "--scope", "bogus"},
		{"--all", "--scope", "all"}, {"--id", "101", "--include-journals"}, {"--id", "101,101"}, {"--id", "101,102"},
	} {
		out := filepath.Join(t.TempDir(), "out")
		if res, code := runIn(t, vault, append([]string{"export", "--out", out}, args...)...); code == 0 || res["error"] == nil {
			t.Fatalf("%v: %v", args, res)
		}
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatalf("%v created an output", args)
		}
	}
	for _, args := range [][]string{{"--all"}, {"--all", "--out", vault}, {"--all", "--out", filepath.Join(vault, "copy")}, {"--all", "--out", t.TempDir()}} {
		if res, code := runIn(t, vault, append([]string{"export"}, args...)...); code == 0 || res["error"] == nil {
			t.Fatalf("%v: %v", args, res)
		}
	}
}

func TestExportBatchSearchIsNotCappedAtFifty(t *testing.T) {
	vault := t.TempDir()
	for i := 1; i <= 52; i++ {
		batchFixture(t, vault, fmt.Sprintf("note/%d.md", i), "common phrase\n")
	}
	res, code := runIn(t, vault, "export", "--query", "common phrase", "--out", filepath.Join(t.TempDir(), "out"))
	if code != 0 || len(res["files"].([]any)) != 52 {
		t.Fatal(res)
	}
}

func TestExportBatchEmptyIDCannotBecomeAFileOverwrite(t *testing.T) {
	vault, parent := t.TempDir(), t.TempDir()
	batchFixture(t, vault, "note/101.md", "first\n")
	batchFixture(t, parent, "existing", "original\n")
	out := filepath.Join(parent, "existing")
	for _, args := range [][]string{{"--id", "101,"}, {"--id", "101", "--id", ""}} {
		if res, code := runIn(t, vault, append([]string{"export", "--out", out}, args...)...); code == 0 || res["error"] == nil {
			t.Fatal(res)
		}
		if got := batchRead(t, out); got != "original\n" {
			t.Fatalf("existing output changed to %q", got)
		}
	}
}
