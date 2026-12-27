package export

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/newdir"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/search"
	"github.com/ttak0422/track/internal/track/store"
	"github.com/ttak0422/track/internal/track/vaultfile"
)

// Selection names one set in the active vault. Only explicit IDs opt into
// individual journals without IncludeJournals.
type Selection struct {
	All, IncludeJournals bool
	IDs                  []int64
	Tag, Query           string
	Scope                store.SearchScope
}

type BatchFile struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

type BatchResult struct {
	Path      string      `json:"path"`
	Files     []BatchFile `json:"files"`
	Linked    int         `json:"linked"`
	Flattened int         `json:"flattened"`
}

func (sel Selection) selectFiles(cfg *config.Config, s *store.Store, refs []store.NoteRef) ([]BatchFile, error) {
	selected := map[int64]bool{}
	switch {
	case len(sel.IDs) > 0:
		for _, id := range sel.IDs {
			if id <= 0 || selected[id] {
				return nil, fmt.Errorf("invalid or duplicate document ID %d", id)
			}
			selected[id] = true
		}
	case sel.Tag != "":
		matches, err := s.NotesWithTag(sel.Tag)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			selected[match.NoteID] = true
		}
	case sel.Query != "":
		if sel.Scope == "" {
			sel.Scope = store.SearchAll
		}
		// The interactive default limit would silently omit matching documents.
		page, err := search.Scoped(cfg, s, store.SearchQuery{Text: sel.Query}, len(refs)+1, sel.Scope)
		if err != nil {
			return nil, err
		}
		if page.Truncated {
			return nil, errors.New("search result was truncated")
		}
		for _, match := range page.Results {
			selected[match.NoteID] = true
		}
	}
	var files []BatchFile
	for _, ref := range refs {
		if ref.FileKind == config.KindJournal && len(sel.IDs) == 0 && !sel.IncludeJournals {
			continue
		}
		if sel.All || selected[ref.NoteID] {
			files = append(files, BatchFile{ID: ref.NoteID, Path: strconv.FormatInt(ref.NoteID, 10) + ".md"})
		}
	}
	if len(sel.IDs) > 0 && len(files) != len(sel.IDs) {
		return nil, errors.New("one or more requested IDs do not exist")
	}
	if len(files) == 0 {
		return nil, errors.New("no documents selected")
	}
	return files, nil
}

type sourceFile struct {
	path     string
	versions note.FileVersions
}

// Inspect the same body and sidecar paths the index will read. Refuse indirect
// inputs even for unselected notes, which participate in search and resolution.
func sources(cfg *config.Config) (map[int64]sourceFile, error) {
	files := map[int64]sourceFile{}
	for _, dir := range append([]string{cfg.TrackDir(), cfg.MetadataDir()}, cfg.ContentDirs()...) {
		info, err := vaultfile.Lstat(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("expected a real vault directory: %s", dir)
		}
		if dir == cfg.TrackDir() || dir == cfg.MetadataDir() {
			continue
		}
		entries, err := vaultfile.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !slices.Contains(cfg.Extensions, filepath.Ext(entry.Name())) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			id, err := note.IDFromPath(path)
			if err != nil || id <= 0 || files[id].path != "" {
				return nil, fmt.Errorf("invalid or duplicate document ID at %s", path)
			}
			info, err := vaultfile.Lstat(path)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("expected a regular document: %s", path)
			}
			v := note.FileVersions{Body: vaultfile.Version(path, info)}
			meta := cfg.MetadataPath(id)
			if info, err := vaultfile.Lstat(meta); err == nil {
				if !info.Mode().IsRegular() {
					return nil, fmt.Errorf("expected a regular sidecar: %s", meta)
				}
				v.Metadata = vaultfile.Version(meta, info)
			} else if !os.IsNotExist(err) {
				return nil, err
			}
			files[id] = sourceFile{path, v}
		}
	}
	return files, nil
}

// Batch renders selected notes from a complete, pinned index into a new
// directory. Neither the output names nor the report contain source paths.
func Batch(cfg *config.Config, sel Selection, out string, opts Options) (BatchResult, error) {
	result := BatchResult{Path: out}
	choices := 0
	for _, set := range []bool{sel.All, len(sel.IDs) > 0, sel.Query != "", sel.Tag != ""} {
		if set {
			choices++
		}
	}
	if choices != 1 || len(sel.IDs) > 0 && sel.IncludeJournals {
		return result, errors.New("choose exactly one of --all, --tag, --query or multiple --id values; explicit IDs already include journals")
	}
	if _, err := newdir.Destination(out, cfg.VaultDir); err != nil {
		return result, err
	}
	inputs, err := sources(cfg)
	if err != nil {
		return result, err
	}
	cache, err := store.Open(cfg.DBPath)
	if err != nil {
		return result, err
	}
	defer cache.Close()
	if _, err := index.New(cfg, cache).FullStrict(); err != nil {
		return result, fmt.Errorf("reindex: %w", err)
	}
	s, err := store.OpenSearchSnapshot(cfg.DBPath, cfg.LinkFormat)
	if err != nil {
		return result, err
	}
	if s == nil {
		return result, errors.New("index unavailable after refresh")
	}
	defer s.Close()
	state, err := s.ReadState()
	if err != nil {
		return result, err
	}
	versions, err := s.NoteVersions()
	if err != nil {
		return result, err
	}
	if state.Partial || len(versions) != len(inputs) {
		return result, errors.New("incomplete or changed index")
	}
	for id, file := range inputs {
		if versions[id] != file.versions {
			return result, fmt.Errorf("document %d changed during indexing", id)
		}
	}
	refs, err := s.AllNotes()
	if err != nil {
		return result, err
	}
	result.Files, err = sel.selectFiles(cfg, s, refs)
	if err != nil {
		return result, err
	}
	keywords, err := s.LinkKeywords(cfg.LinkFormat)
	if err != nil {
		return result, err
	}
	r := newBatchRenderer(cfg, keywords, inputs, &result)
	outputs := make(map[string][]byte, len(result.Files))
	for _, file := range result.Files {
		source := inputs[file.ID]
		n, err := note.ReadFile(source.path, cfg)
		if err != nil {
			return result, err
		}
		if n.Versions != source.versions {
			return result, fmt.Errorf("document %d changed during export", file.ID)
		}
		r.source = source.path
		rendered, err := Export(n, r, opts)
		if err != nil {
			return result, err
		}
		outputs[file.Path] = []byte(rendered.Markdown)
	}
	err = newdir.Write(out, cfg.VaultDir, outputs, func(string) error {
		current, err := sources(cfg)
		if err != nil {
			return err
		}
		if !maps.Equal(inputs, current) {
			return errors.New("source documents changed during export; retry after sync finishes")
		}
		return nil
	})
	return result, err
}
