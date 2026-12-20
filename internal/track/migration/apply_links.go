package migration

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ttak0422/track/internal/track/config"
)

// Prepare and check every recovery copy before replacing any source file.
// Each rename is atomic. A later failure leaves the originals at the reported path.
func applyLinks(cfg *config.Config, edits []linkEdit) (backup string, err error) {
	root, err := os.OpenRoot(cfg.VaultDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if info, err := root.Lstat(".track"); err != nil || !info.IsDir() {
		return "", fmt.Errorf("expected a real .track directory in the vault")
	}
	modes := make([]os.FileMode, len(edits))
	for i, edit := range edits {
		modes[i], err = edit.check(root)
		if err != nil {
			return "", err
		}
	}
	dir := filepath.Join(".track", "link-backup-"+rand.Text())
	if err := root.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	backup = filepath.Join(cfg.VaultDir, dir)
	for _, edit := range edits {
		dst := filepath.Join(dir, edit.path)
		if err := root.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return "", err
		}
		if err := writeNew(root, dst, edit.before, 0600); err != nil {
			return "", err
		}
		if data, err := root.ReadFile(dst); err != nil || !bytes.Equal(data, edit.before) {
			return "", fmt.Errorf("could not verify backup of %s", edit.path)
		}
	}
	for i, edit := range edits {
		if err := edit.install(root, modes[i]); err != nil {
			return backup, fmt.Errorf("migration stopped at %s: %w; originals at %s", edit.path, err, backup)
		}
	}
	return backup, nil
}

// Refuse symlinked content directories and bodies. Check bytes even if
// synchronization preserved the old modification time and file length.
func (e linkEdit) check(root *os.Root) (os.FileMode, error) {
	if dir, err := root.Lstat(filepath.Dir(e.path)); err != nil || !dir.IsDir() {
		return 0, fmt.Errorf("unsafe content directory for %s", e.path)
	}
	info, err := root.Lstat(e.path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, fmt.Errorf("expected a regular file at %s", e.path)
	}
	current, err := root.ReadFile(e.path)
	if err != nil {
		return 0, err
	}
	if !bytes.Equal(current, e.before) {
		return 0, fmt.Errorf("%s changed during migration", e.path)
	}
	return info.Mode().Perm(), nil
}

func (e linkEdit) install(root *os.Root, mode os.FileMode) error {
	tmp := e.path + ".tmp-" + rand.Text()
	if err := writeNew(root, tmp, e.after, mode); err != nil {
		return err
	}
	defer root.Remove(tmp)
	if current, err := e.check(root); err != nil {
		return err
	} else if current != mode {
		return fmt.Errorf("permissions changed during migration")
	}
	return root.Rename(tmp, e.path)
}

func writeNew(root *os.Root, path string, data []byte, mode os.FileMode) error {
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = root.Remove(path)
	}
	return err
}
