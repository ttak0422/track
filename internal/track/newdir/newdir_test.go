//go:build darwin || linux

package newdir

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteVerifiesBeforePublishing(t *testing.T) {
	source := t.TempDir()
	files := map[string][]byte{"sub/1.md": []byte("body")}
	for name, change := range map[string]func(string) error{
		"edit": func(stage string) error {
			return os.WriteFile(filepath.Join(stage, "sub/1.md"), []byte("wrong"), 0o600)
		},
		"delete":              func(stage string) error { return os.Remove(filepath.Join(stage, "sub/1.md")) },
		"extra":               func(stage string) error { return os.Symlink(source, filepath.Join(stage, "other")) },
		"failed verification": func(string) error { return errors.New("source changed") },
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			if err := Write(filepath.Join(parent, "out"), source, files, change); err == nil {
				t.Fatal("published a changed output")
			}
			if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
				t.Fatalf("leaked stage or result: %v, %v", entries, err)
			}
		})
	}
}

func TestWriteNeverReplacesConcurrentDestination(t *testing.T) {
	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	err := Write(dest, t.TempDir(), map[string][]byte{"1.md": []byte("body")}, func(string) error {
		return os.Mkdir(dest, 0o700)
	})
	if err == nil {
		t.Fatal("replaced a concurrently created empty directory")
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Fatalf("other writer's directory changed: %v %v", entries, err)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
		t.Fatalf("leaked stage: %v %v", entries, err)
	}
}

func TestDestinationRejectsAliasesAndDanglingLinks(t *testing.T) {
	source, parent := t.TempDir(), t.TempDir()
	alias, dangling := filepath.Join(parent, "alias"), filepath.Join(parent, "dangling")
	if err := os.Symlink(source, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(parent, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{source, filepath.Join(source, "out"), filepath.Join(alias, "out"), dangling} {
		if _, err := Destination(path, source); err == nil {
			t.Errorf("accepted conflicting path %s", path)
		}
	}
}
