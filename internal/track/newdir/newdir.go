// Package newdir publishes a checked tree of generated files under a fresh name.
package newdir

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Destination resolves the existing parent, including symlinks, without following
// the final component. An existing file, directory or dangling symlink is a conflict.
func Destination(out, source string) (string, error) {
	if out == "" {
		return "", errors.New("a new output directory is required")
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("output parent: %w", err)
	}
	dest := filepath.Join(parent, filepath.Base(abs))
	input, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	// Compare directory identities so aliases on case-insensitive volumes cannot
	// bypass the source boundary.
	for dir := parent; ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil {
			return "", err
		}
		if os.SameFile(info, input) {
			return "", errors.New("output directory must be outside the source directory")
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("output already exists: %s", dest)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return dest, nil
}

// Write creates a private sibling and publishes it with one no-replace rename.
// File names are slash-separated relative paths. The caller may verify the staged
// layout and recheck the source before publication.
func Write(out, source string, files map[string][]byte, verify func(string) error) (err error) {
	dest, err := Destination(out, source)
	if err != nil {
		return err
	}
	parent, err := os.OpenRoot(filepath.Dir(dest))
	if err != nil {
		return err
	}
	defer parent.Close()
	stage := ".track-" + rand.Text() + ".partial"
	if err := parent.Mkdir(stage, 0o700); err != nil {
		return err
	}
	root, err := parent.OpenRoot(stage)
	if err != nil {
		return errors.Join(err, parent.Remove(stage))
	}
	defer root.Close()
	original, err := root.Stat(".")
	if err != nil {
		return errors.Join(err, parent.Remove(stage))
	}
	same := func() bool {
		info, err := parent.Lstat(stage)
		return err == nil && os.SameFile(original, info)
	}
	defer func() {
		if err != nil && same() {
			err = errors.Join(err, parent.RemoveAll(stage))
		}
	}()
	for name, data := range files {
		if !fs.ValidPath(name) {
			return fmt.Errorf("invalid output name %q", name)
		}
		path := filepath.FromSlash(name)
		if err := root.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(data)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return err
		}
	}
	if verify != nil {
		if err := verify(root.Name()); err != nil {
			return err
		}
	}
	count := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want, ok := files[name]
		if !ok || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected staged file %q", name)
		}
		data, err := root.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		if !bytes.Equal(data, want) {
			return fmt.Errorf("staged file changed: %s", name)
		}
		count++
		return nil
	})
	if err != nil {
		return err
	}
	info, err := os.Lstat(root.Name())
	if count != len(files) || !same() || err != nil || !os.SameFile(original, info) {
		return errors.New("output changed before publication")
	}
	if _, err := Destination(dest, source); err != nil {
		return err
	}
	dir, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := renameExclusive(dir, stage, filepath.Base(dest)); err != nil {
		return fmt.Errorf("publish output directory: %w", err)
	}
	return nil
}
