// Package migration builds a checked v1 vault copy without rewriting originals.
package migration

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

type Report struct {
	Moves          map[string]string `json:"moves"`
	RewrittenLinks int               `json:"rewritten_links"`
	Source         string            `json:"source"`
	Destination    string            `json:"destination,omitempty"`
	SHA256         map[string]string `json:"sha256"`
	Kind           map[int64]string  `json:"documents"`
	Issues         []string          `json:"issues"`
}

func inventory(dir string) (map[string]string, error) {
	files := map[string]string{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported file %s", name)
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		hash := sha256.New()
		if _, err := io.Copy(hash, f); err != nil {
			return err
		}
		files[name] = fmt.Sprintf("%x", hash.Sum(nil))
		return nil
	})
	return files, err
}

func Run(source, dest string, records ...int64) (Report, error) {
	source, err := filepath.Abs(source)
	if err != nil {
		return Report{}, err
	}
	source, err = filepath.EvalSymlinks(source)
	if err != nil {
		return Report{}, err
	}
	r := Report{Moves: map[string]string{}, Source: source, Kind: map[int64]string{}, Issues: []string{}}
	r.SHA256, err = inventory(source)
	if err != nil {
		return r, err
	}
	titles := map[string]int64{}
	for name := range r.SHA256 {
		dir := path.Dir(name)
		if strings.HasPrefix(name, "note/") && (dir != "note" || !document.MatchString(path.Base(name))) {
			r.Issues = append(r.Issues, "unexpected file in legacy layout: "+name)
			continue
		}
		if !(dir == "note" || dir == "page" || dir == "record" || dir == "journal") || !strings.HasSuffix(name, ".md") {
			continue
		}
		id, err := note.IDFromPath(name)
		if err != nil {
			r.Issues = append(r.Issues, "invalid ID: "+name)
			continue
		}
		if _, ok := r.Kind[id]; ok {
			r.Issues = append(r.Issues, "duplicate ID: "+name)
		}
		r.Kind[id] = "page"
		if strings.HasPrefix(name, "journal/") {
			r.Kind[id] = "journal"
		}
		meta, ok, err := note.ReadMetadata(filepath.Join(source, ".track", "notes", fmt.Sprintf("%d.yaml", id)))
		if err != nil || !ok {
			r.Issues = append(r.Issues, "missing or invalid metadata: "+name)
			continue
		}
		if r.Kind[id] == "journal" {
			continue
		}
		if dir == "record" || (dir == "note" && meta.Props["track_kind"] == "record") {
			r.Kind[id] = "record"
		}
		if other, ok := titles[meta.Title]; ok {
			r.Issues = append(r.Issues, fmt.Sprintf("duplicate title %q: %d and %d", meta.Title, other, id))
		}
		titles[meta.Title] = id
	}
	for _, id := range records {
		if _, ok := r.SHA256[fmt.Sprintf("note/%d.md", id)]; !ok {
			r.Issues = append(r.Issues, fmt.Sprintf("no legacy note for record %d", id))
			continue
		}
		r.Kind[id] = "record"
	}
	for name := range r.SHA256 {
		if path.Dir(name) == "note" && strings.HasSuffix(name, ".md") {
			id, err := note.IDFromPath(name)
			if err == nil {
				r.Moves[name] = path.Join(r.Kind[id], path.Base(name))
			}
		}
	}
	if dest == "" {
		if len(r.Issues) == 0 {
			err = inspectLayout(source, &r, nil)
		}
		return r, err
	}
	if len(r.Issues) > 0 {
		return r, fmt.Errorf("resolve migration issues first: %v", r.Issues)
	}
	dest, err = filepath.Abs(dest)
	if err != nil {
		return r, err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(dest))
	if err != nil {
		return r, err
	}
	dest = filepath.Join(parent, filepath.Base(dest))
	rel, err := filepath.Rel(source, dest)
	if err != nil || filepath.IsLocal(rel) {
		return r, errors.New("destination must be outside the vault")
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return r, errors.New("destination already exists")
	}
	stage, err := os.MkdirTemp(parent, ".track-migrate-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(stage)
	if err = os.CopyFS(stage, os.DirFS(source)); err != nil {
		return r, err
	}
	copied, err := inventory(stage)
	if err != nil {
		return r, err
	}
	if !maps.Equal(copied, r.SHA256) {
		return r, errors.New("copy differs from original inventory")
	}
	if err := convert(stage, &r, copied); err != nil {
		return r, err
	}
	cfg, err := config.LoadAt(stage)
	if err != nil {
		return r, err
	}
	tmp, err := os.MkdirTemp("", "track-verify-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(tmp)
	cfg.DBPath = filepath.Join(tmp, "index.db")
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		return r, err
	}
	defer db.Close()
	if _, err = index.New(cfg, db).FullStrict(); err != nil {
		return r, err
	}
	for dir, want := range map[string]map[string]string{stage: copied, source: r.SHA256} {
		got, err := inventory(dir)
		if err != nil {
			return r, err
		}
		if !maps.Equal(got, want) {
			return r, errors.New("vault changed during migration or copy differs")
		}
	}
	r.Destination = dest
	raw, err := json.Marshal(r)
	if err != nil {
		return r, err
	}
	if err = os.MkdirAll(filepath.Join(stage, ".track"), 0700); err != nil {
		return r, err
	}
	manifest := filepath.Join(stage, ".track", "migration-v1.json")
	f, err := os.OpenFile(manifest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return r, err
	}
	_, err = f.Write(raw)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return r, err
	}
	if err = os.Rename(stage, dest); err != nil {
		return r, err
	}
	return r, nil
}
