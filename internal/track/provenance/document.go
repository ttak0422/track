package provenance

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/notedata"
	"github.com/ttak0422/track/internal/track/vaultfile"
	"gopkg.in/yaml.v3"
)

// Document binds an exact body to its working note. The owner must exist even
// for a pinned version. All reads stay inside the already selected vault.
type Document struct {
	Reference
	Title, Body, ContentHash string
	Flags                    []string
	root                     *os.Root
}

func ReadDocument(root *os.Root, cfg *config.Config, ref Reference) (*Document, error) {
	if ref.NoteID <= 0 {
		return nil, errors.New("a positive note id is required")
	}
	path, err := documentPath(root, cfg, ref.NoteID)
	if err != nil {
		return nil, err
	}
	metaPath, err := filepath.Rel(cfg.VaultDir, cfg.MetadataPath(ref.NoteID))
	if err != nil {
		return nil, err
	}
	n, err := vaultfile.ReadEvidence(root, path, metaPath)
	if err != nil {
		return nil, err
	}
	var meta notedata.Metadata
	if err := yaml.Unmarshal(n.Metadata, &meta); err != nil {
		return nil, err
	}
	d := &Document{Reference: ref, Title: meta.Title, Flags: meta.Flags, root: root}
	if ref.Version == "" {
		d.Body, d.ContentHash = n.Body, digest([]byte(n.Body))
	} else {
		record, err := d.record(ref)
		if err != nil {
			return nil, err
		}
		d.Body, d.ContentHash = record.Body, record.ContentHash
	}
	return d, nil
}

// The index accepts every configured extension. Require one unambiguous
// owner even while a file is moving between page/ and record/.
func documentPath(root *os.Root, cfg *config.Config, id int64) (string, error) {
	extensions := cfg.Extensions
	if len(extensions) == 0 {
		extensions = []string{cfg.PrimaryExt()}
	}
	var path string
	for _, dir := range cfg.ContentDirs() {
		for _, ext := range extensions {
			candidate := filepath.Join(filepath.Base(dir), strconv.FormatInt(id, 10)+ext)
			if _, err := root.Lstat(candidate); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return "", err
			}
			if path != "" && path != candidate {
				return "", errors.New("ambiguous note id")
			}
			path = candidate
		}
	}
	if path == "" {
		return "", fs.ErrNotExist
	}
	return path, nil
}

func (d *Document) record(ref Reference) (Record, error) {
	dir, err := recordPath(ref)
	if err != nil {
		return Record{}, err
	}
	return readRecord(dir, ref, func(path string) (*os.File, error) {
		f, err := d.root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return nil, fmt.Errorf("invalid source file %q", path)
		}
		return f, nil
	})
}

type VersionSummary struct {
	Version     string `json:"version"`
	RecordedAt  string `json:"recorded_at"`
	ContentHash string `json:"content_hash"`
}

// Versions pages by version ID, so each request only has to read and verify
// the selected records. Never retain the bodies or original attachments.
func (d *Document) Versions(ctx context.Context, offset, limit int) ([]VersionSummary, bool, error) {
	if offset < 0 || limit < 1 {
		return nil, false, errors.New("invalid version range")
	}
	dir, err := d.root.OpenRoot(filepath.Join(".track", "sources", strconv.FormatInt(d.NoteID, 10)))
	if errors.Is(err, fs.ErrNotExist) {
		return []VersionSummary{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, false, err
	}
	refs, err := versionRefs(d.NoteID, entries)
	if err != nil {
		return nil, false, err
	}
	refs = refs[min(offset, len(refs)):]
	versions := make([]VersionSummary, min(limit, len(refs)))
	for i, ref := range refs[:len(versions)] {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		r, err := d.record(ref)
		if err != nil {
			return nil, false, err
		}
		versions[i] = VersionSummary{Version: r.Version, RecordedAt: r.RecordedAt, ContentHash: r.ContentHash}
	}
	return versions, len(refs) > limit, nil
}
