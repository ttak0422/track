package lsp

import (
	"fmt"
	"os"

	"github.com/ttak0422/track/internal/track/editorview"
	"github.com/ttak0422/track/internal/track/store"
)

// visitSources validates each open URI once and publishes the closed sources
// in one batch. A long Quickfix list should not parse the manifest per result.
// Locations use readable names, while disk reads use only canonical paths.
func (s *Server) visitSources(sources []store.NoteRef, visit func(store.NoteRef, string, string, string) error) error {
	opened := map[string]string{}
	for uri := range s.docs {
		path, err := s.canonicalDocumentPath(uri)
		if pinned, ok := s.docPaths[uri]; ok && (err != nil || path != pinned) {
			return fmt.Errorf("open document changed identity: %s", uri)
		}
		if err != nil {
			continue
		}
		if owner := opened[path]; owner != "" && owner != uri {
			return fmt.Errorf("note is open under multiple URIs: %s and %s", owner, uri)
		}
		opened[path] = uri
	}
	aliases := map[int64]string{}
	paths := make([]string, len(sources))
	var requests []editorview.Entry
	for i, src := range sources {
		path := s.cfg.PathForKind(src.FileKind, src.NoteID)
		canonical, err := s.canonicalDocumentPath(uriFromPath(path))
		if err != nil {
			return err
		}
		paths[i] = canonical
		if editorview.Enabled() && opened[canonical] == "" {
			requests = append(requests, editorview.Entry{ID: src.NoteID, FileKind: src.FileKind, Title: src.Title})
		}
	}
	if len(requests) > 0 {
		entries, err := editorview.EnsureAll(s.cfg, requests)
		if err != nil {
			// One damaged alias must not hide every other valid result.
			for _, e := range requests {
				aliases[e.ID] = s.editorPath(s.cfg, e.ID, e.FileKind, e.Title)
			}
		} else {
			for _, e := range entries {
				aliases[e.ID] = e.EditorPath
			}
		}
	}
	for i, src := range sources {
		canonical := paths[i]
		uri := opened[canonical]
		var display, body string
		if uri != "" {
			display, _ = pathFromURI(uri)
			body = s.docs[uri]
		} else {
			display = aliases[src.NoteID]
			if display == "" {
				display = s.cfg.PathForKind(src.FileKind, src.NoteID)
			}
			uri = uriFromPath(display)
			raw, err := os.ReadFile(canonical)
			if err != nil {
				return err
			}
			body = string(raw)
		}
		if err := visit(src, display, uri, body); err != nil {
			return err
		}
	}
	return nil
}
