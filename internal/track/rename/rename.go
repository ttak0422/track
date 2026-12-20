package rename

import (
	"fmt"
	"os"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/editorview"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

// Result reports what a rename did. BacklinksUpdated counts rewritten [[link]] occurrences, not files.
type Result struct {
	OldTitle         string
	NewTitle         string
	BacklinksUpdated int
}

// Do renames a note's title through the engine's single rename path: uniqueness check against the
// index, backlink rewrite in referencing note files, sidecar title write, and a full reindex. It is shared by `track rename` and the metadata-document apply path (`track meta
// --edit`, the web meta editor). Renaming to the current title is a no-op.
func Do(cfg *config.Config, s *store.Store, noteID int64, to string) (Result, error) {
	if err := config.ValidateLinkTitle(cfg.LinkFormat, to); err != nil {
		return Result{}, err
	}
	if _, err := index.New(cfg, s).FullStrict(); err != nil {
		return Result{}, err
	}
	meta, found, err := note.ReadMetadata(cfg.MetadataPath(noteID))
	if err != nil {
		return Result{}, fmt.Errorf("read metadata: %w", err)
	}
	if !found {
		return Result{}, fmt.Errorf("no metadata for note %d", noteID)
	}
	oldTitle := meta.Title
	res := Result{OldTitle: oldTitle, NewTitle: to}
	if oldTitle == to {
		return res, nil
	}
	if err := ValidateTarget(cfg, s, noteID, to); err != nil {
		return Result{}, err
	}

	backlinks, err := s.Backlinks(noteID)
	if err != nil {
		return Result{}, fmt.Errorf("backlinks: %w", err)
	}
	for _, src := range backlinks {
		srcPath := cfg.PathForKind(src.FileKind, src.NoteID)
		raw, err := os.ReadFile(srcPath)
		if err != nil {
			return Result{}, fmt.Errorf("read backlink %d: %w", src.NoteID, err)
		}
		// Explicit ID references keep their target and display alias unchanged on a title rename.
		if _, explicit := link.ExplicitID(oldTitle, cfg.LinkFormat); explicit {
			continue
		}
		rewritten, n := link.ReplaceRefKey(string(raw), oldTitle, to)
		if n == 0 {
			continue
		}
		if err := os.WriteFile(srcPath, []byte(rewritten), 0o644); err != nil {
			return Result{}, fmt.Errorf("write backlink %d: %w", src.NoteID, err)
		}
		res.BacklinksUpdated += n
	}

	meta.Title = to
	if err := note.WriteMetadata(cfg.MetadataPath(noteID), meta); err != nil {
		return Result{}, fmt.Errorf("write metadata: %w", err)
	}
	if _, err := index.New(cfg, s).FullStrict(); err != nil {
		return Result{}, fmt.Errorf("reindex: %w", err)
	}
	if editorview.Enabled() {
		if _, err := RefreshEditorPath(cfg, s, noteID, to); err != nil {
			fmt.Fprintf(os.Stderr, "track: title saved, but editor alias refresh failed: %v\n", err)
		}
	}
	return res, nil
}

// RefreshEditorPath runs after the canonical rename commits. A cache error
// must not tell the user to repeat an already successful rename.
func RefreshEditorPath(cfg *config.Config, s *store.Store, id int64, title string) (editorview.Entry, error) {
	n, found, err := s.NoteByID(id)
	if err != nil {
		return editorview.Entry{}, err
	}
	if !found {
		return editorview.Entry{}, fmt.Errorf("note %d missing after rename", id)
	}
	return editorview.Ensure(cfg, n.FileKind, id, title)
}

type TitleConflict struct {
	Title   string
	OwnerID int64
}

func (c *TitleConflict) Error() string {
	return fmt.Sprintf("title %q already in use by note %d", c.Title, c.OwnerID)
}

// ValidateTarget checks a proposed rename against the current vault index.
func ValidateTarget(cfg *config.Config, s *store.Store, noteID int64, to string) error {
	// A journal's title is its date, derived mechanically — that constraint is the point of
	// journals, so the shared rename path refuses them for CLI and web alike. (The web meta form
	// already disables the field; this is the enforcement behind it.)
	if _, err := os.Stat(cfg.PathForKind(config.KindJournal, noteID)); err == nil {
		return fmt.Errorf("note %d is a journal; its title is its date and cannot be renamed", noteID)
	}
	if ref, ok, err := s.ResolveTerm(to); err != nil {
		return fmt.Errorf("resolve: %w", err)
	} else if ok && ref.NoteID != noteID {
		return &TitleConflict{Title: to, OwnerID: ref.NoteID}
	}
	return nil
}
