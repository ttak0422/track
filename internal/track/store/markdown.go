package store

import (
	"path/filepath"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
)

// MarkdownTarget always resolves from the physical document, never from a
// title alias. A matching basename in assets or a different vault is inert.
func (s *Store) MarkdownTarget(cfg *config.Config, source string, dest link.MarkdownLink) (NoteRef, bool, error) {
	path := filepath.Join(filepath.Dir(source), dest.Target)
	id, err := note.IDFromPath(path)
	if err != nil || id <= 0 || filepath.Dir(filepath.Dir(path)) != cfg.VaultDir {
		return NoteRef{}, false, nil
	}
	ref, ok, err := s.NoteByID(id)
	if err != nil || !ok || cfg.PathForKind(ref.FileKind, id) != path {
		return NoteRef{}, false, err
	}
	return ref, true, nil
}
