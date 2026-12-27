//go:build darwin || linux

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestImportDirPreviewApplyAndOpen(t *testing.T) {
	ambient, src := t.TempDir(), t.TempDir()
	dest := filepath.Join(t.TempDir(), "copy")
	original := "# Home\n\n[[Guide##Steps|start]] [also](<sub/How%20To.md?x=1#steps> \"tooltip\")\n[missing](../other.md) [[outside:Topic]]\n"
	batchFixture(t, src, "index.md", original)
	batchFixture(t, src, "sub/How To.md", "# Guide\n\n## Steps\n\n[[../index]]\n")
	batchFixture(t, src, ".hidden/private.md", "# Private\n")
	batchFixture(t, src, "other.txt", "do not copy\n")
	args := []string{"import-dir", "--src", src, "--out", dest}
	preview, code := runIn(t, ambient, args...)
	if code != 0 || preview["applied"] != false || preview["rewritten_links"] != float64(3) ||
		len(preview["skipped"].([]any)) != 2 || len(preview["diff"].([]any)) != 2 {
		t.Fatalf("unexpected preview %v", preview)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatalf("preview wrote output: %v", err)
	}
	files := preview["files"].([]any)
	if len(files) != 2 {
		t.Fatal(files)
	}
	home, guide := files[0].(map[string]any), files[1].(map[string]any)
	if home["title"] != "Home" || guide["source"] != "sub/How To.md" || guide["title"] != "Guide" || home["slug"] == nil || guide["slug"] != nil {
		t.Fatalf("unexpected file mapping: %v", files)
	}
	apply := append(args, "--apply", preview["token"].(string))
	result, code := runIn(t, ambient, apply...)
	if code != 0 || result["applied"] != true || !reflect.DeepEqual(result["files"], files) || !reflect.DeepEqual(result["diff"], preview["diff"]) {
		t.Fatalf("applied a different plan: %v", result)
	}
	if entries, err := os.ReadDir(ambient); err != nil || len(entries) != 0 {
		t.Fatalf("active vault touched: %v, %v", entries, err)
	}
	if batchRead(t, filepath.Join(src, "index.md")) != original {
		t.Fatal("source changed")
	}
	got := batchRead(t, filepath.Join(dest, home["path"].(string)))
	want := fmt.Sprintf("[[id:%.0f##Steps|start]] [also](<%.0f.md?x=1#steps> \"tooltip\")", guide["id"], guide["id"])
	if !strings.Contains(got, want) || !strings.Contains(got, "[missing](../other.md) [[outside:Topic]]") {
		t.Fatal(got)
	}
	manifest := batchRead(t, filepath.Join(dest, ".track/import-dir.json"))
	var saved []any
	if err := json.Unmarshal([]byte(manifest), &saved); err != nil || !reflect.DeepEqual(saved, files) || strings.Contains(manifest, src) {
		t.Fatal(manifest)
	}
	for _, name := range []string{"other.txt", ".hidden/private.md"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	for _, name := range []string{"page", "record", "journal", "template", "assets", "data", ".track/notes"} {
		if info, err := os.Stat(filepath.Join(dest, name)); err != nil || !info.IsDir() {
			t.Fatal(name, err)
		}
	}
	if res, code := runIn(t, dest, "resolve", "--term", "Guide"); code != 0 || res["note_id"] != guide["id"] {
		t.Fatal(res)
	}
	for _, page := range []map[string]any{home, guide} {
		if res, code := runIn(t, dest, "backlinks", "--id", fmt.Sprintf("%.0f", page["id"])); code != 0 || len(res["backlinks"].([]any)) != 1 {
			t.Fatal(res)
		}
	}
	if res, code := runIn(t, ambient, apply...); code == 0 || res["error"] == nil {
		t.Fatal("existing output accepted", res)
	}
	if batchRead(t, filepath.Join(dest, home["path"].(string))) != got {
		t.Fatal("retry changed output")
	}
}

func TestImportDirRejectsStalePreview(t *testing.T) {
	for _, change := range []string{"content", "addition", "removal", "other destination", "other source", "existing output", "token"} {
		t.Run(change, func(t *testing.T) {
			ambient, src, parent := t.TempDir(), t.TempDir(), t.TempDir()
			dest := filepath.Join(parent, "vault")
			batchFixture(t, src, "a.md", "# A\n")
			batchFixture(t, src, "b.md", "# B\n")
			preview, code := runIn(t, ambient, "import-dir", "--src", src, "--out", dest)
			if code != 0 {
				t.Fatal(preview)
			}
			token := preview["token"].(string)
			switch change {
			case "content":
				batchFixture(t, src, "a.md", "# A\nnew unreviewed prose\n")
			case "addition":
				batchFixture(t, src, "more.md", "other")
			case "removal":
				if err := os.Remove(filepath.Join(src, "b.md")); err != nil {
					t.Fatal(err)
				}
			case "other destination":
				dest = filepath.Join(parent, "new")
			case "other source":
				src = t.TempDir()
				batchFixture(t, src, "a.md", "# A\n")
				batchFixture(t, src, "b.md", "# B\n")
			case "existing output":
				batchFixture(t, dest, "unrelated", "keep")
			case "token":
				token = "invalid"
			}
			res, code := runIn(t, ambient, "import-dir", "--src", src, "--out", dest, "--apply", token)
			if code == 0 || res["error"] == nil {
				t.Fatal("unsafe apply accepted", res)
			}
			if change == "existing output" {
				if batchRead(t, filepath.Join(dest, "unrelated")) != "keep" {
					t.Fatal("unrelated file changed")
				}
			} else if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
				t.Fatal("leaked stage or destination", entries, err)
			}
		})
	}
}

func TestImportDirVerificationFailureLeavesSourceAndDestinationAlone(t *testing.T) {
	src, parent := t.TempDir(), t.TempDir()
	dest := filepath.Join(parent, "new")
	batchFixture(t, src, "page.md", "body\n")
	args := []string{"import-dir", "--src", src, "--out", dest}
	preview, code := runIn(t, t.TempDir(), args...)
	if code != 0 {
		t.Fatal(preview)
	}
	// A conflicting machine registry makes the staged id-v1 vault unusable.
	machine := t.TempDir()
	batchFixture(t, machine, "machine.yml", "vaults:\n  id: "+t.TempDir()+"\n")
	t.Setenv("TRACK_CONFIG", filepath.Join(machine, "machine.yml"))
	out, code := capture(t, func() int { return Run(append(args, "--apply", preview["token"].(string))) })
	if code == 0 || !strings.Contains(out, "reserves vault name") {
		t.Fatal(out)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
		t.Fatal("staged files remain", entries, err)
	}
	if batchRead(t, filepath.Join(src, "page.md")) != "body\n" {
		t.Fatal("source changed")
	}
}

func TestImportDirRejectsInvalidArguments(t *testing.T) {
	src := t.TempDir()
	batchFixture(t, src, "a.md", "body")
	for _, args := range [][]string{
		{}, {"--src", src}, {"--out", src}, {"--src", src, "--out", filepath.Join(src, "child")},
		{"--src", src, "--out", t.TempDir()}, {"--src", src, "--out", filepath.Join(t.TempDir(), "new"), "--apply", ""},
	} {
		if res, code := runIn(t, t.TempDir(), append([]string{"import-dir"}, args...)...); code != 1 || res["error"] == nil {
			t.Fatal(args, res)
		}
	}
}
