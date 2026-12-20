package lsp

import (
	"path/filepath"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/store"
)

func (s *Server) markdownTarget(uri string, ref link.MarkdownLink) (store.NoteRef, bool) {
	source, err := s.canonicalDocumentPath(uri)
	if err != nil {
		return store.NoteRef{}, false
	}
	// canonicalDocumentPath already verified membership, including vault symlinks.
	source = filepath.Join(s.cfg.VaultDir, filepath.Base(filepath.Dir(source)), filepath.Base(source))
	n, found, err := s.store.MarkdownTarget(s.cfg, source, ref)
	return n, found && err == nil
}

func (s *Server) markdownID(uri string, ref link.MarkdownLink) (int64, bool) {
	n, ok := s.markdownTarget(uri, ref)
	return n.NoteID, ok
}
