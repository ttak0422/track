package lsp

import (
	"fmt"
	"os"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/editorview"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	trackrename "github.com/ttak0422/track/internal/track/rename"
)

// rename renames the metadata title of the note targeted at pos and returns a workspace edit for
// backlinks that spell the old title. It returns nil when pos does not target a renamable note
// (e.g. an unresolved link).
func (s *Server) rename(uri string, pos position, newName string) (*workspaceEdit, error) {
	result, err := s.renameChecked(uri, pos, newName, 0, "")
	return result.Edit, err
}

type renameResult struct {
	TargetURI string         `json:"targetUri,omitempty"`
	Edit      *workspaceEdit `json:"edit,omitempty"`
	Updated   int            `json:"updated"`
}

func (s *Server) renameChecked(uri string, pos position, newName string, expectedID int64, expectedTitle string) (result renameResult, err error) {
	if !s.inVault(uri) {
		if expectedID != 0 {
			return result, fmt.Errorf("rename source is outside the vault")
		}
		return result, nil
	}
	for opened := range s.docs {
		if _, err := s.documentOwner(opened); err != nil {
			return result, err
		}
	}
	newName = strings.TrimSpace(newName)
	if err := config.ValidateLinkTitle(s.cfg.LinkFormat, newName); err != nil {
		return result, err
	}
	if newName == "" {
		return result, nil
	}
	// An unresolved standard LSP rename is a no-op, even in a partial vault.
	if expectedID == 0 {
		id, title, ok, err := s.renameTarget(uri, pos)
		if err != nil || !ok || title == newName {
			return result, err
		}
		expectedID, expectedTitle = id, title
	}
	if _, err := index.New(s.cfg, s.store).FullStrict(); err != nil {
		return result, err
	}
	targetID, oldTitle, ok, err := s.renameTarget(uri, pos)
	if err != nil {
		return result, err
	}
	if !ok || expectedID != targetID || expectedTitle != oldTitle {
		return result, fmt.Errorf("rename target changed; start the rename again")
	}
	if oldTitle == newName {
		return result, nil
	}
	if err := trackrename.ValidateTarget(s.cfg, s.store, targetID, newName); err != nil {
		return result, err
	}
	meta, found, err := note.ReadMetadata(s.cfg.MetadataPath(targetID))
	if err != nil {
		return result, err
	}
	if !found || meta.Title != oldTitle {
		return result, fmt.Errorf("title changed during rename")
	}
	for opened := range s.docs {
		if id, ok := s.noteIDFromURI(opened); ok && id == targetID {
			result.TargetURI = opened
			break
		}
	}
	changes := map[documentURI][]textEdit{}

	backlinks, err := s.backlinkSources(targetID)
	if err != nil {
		return result, err
	}
	for _, src := range backlinks {
		srcURI := uriFromPath(s.notePath(src.FileKind, src.NoteID))
		text, err := s.documentText(srcURI)
		if err != nil {
			return result, err
		}
		owner, err := s.documentOwner(srcURI)
		if err != nil {
			return result, err
		}
		if owner != "" {
			srcURI = owner
			// The editor owns this buffer (it may hold unsaved edits), so hand it a workspace edit
			// rather than writing the file ourselves. didSave will reindex it once the user saves.
			for _, ref := range link.Refs(text) {
				if ref.Text != oldTitle {
					continue
				}
				rng, ok := refKeyRange(text, ref)
				if !ok {
					continue
				}
				result.Updated++
				changes[documentURI(srcURI)] = append(changes[documentURI(srcURI)], textEdit{Range: rng, NewText: newName})
			}
			continue
		}
		// Closed file: rewrite it on disk so the reindex below reads the new link text. A workspace
		// edit only reaches open buffers, so without this the backlink would silently drop until the
		// file is next opened and saved.
		rewritten, n := link.ReplaceRefKey(text, oldTitle, newName)
		if n == 0 {
			continue
		}
		path, err := s.canonicalDocumentPath(srcURI)
		if err != nil {
			return result, err
		}
		result.Updated += n
		if err := os.WriteFile(path, []byte(rewritten), 0o644); err != nil {
			return result, err
		}
	}

	updated := meta
	updated.Title = newName
	if err := note.WriteMetadataAtomic(s.cfg.MetadataPath(targetID), meta, updated); err != nil {
		return result, fmt.Errorf("could not rename note: %w; check closed files for links already rewritten", err)
	}
	if _, err := index.New(s.cfg, s.store).FullStrict(); err != nil {
		return result, err
	}

	if editorview.Enabled() {
		e, aliasErr := trackrename.RefreshEditorPath(s.cfg, s.store, targetID, newName)
		if aliasErr != nil {
			s.pendingWarnings = append(s.pendingWarnings, s.identityWarning(fmt.Errorf("title saved, but editor alias refresh failed: %w", aliasErr))...)
		} else if msg, err := newNotification("track/editorPathChanged", map[string]string{"previous": e.PreviousPath, "path": e.Path, "editorPath": e.EditorPath}); err == nil {
			s.afterResponse = append(s.afterResponse, msg)
		}
	}
	if len(changes) == 0 {
		return result, nil
	}
	result.Edit = &workspaceEdit{Changes: changes}
	return result, nil
}

// renameTarget resolves pos to the note a rename acts on: the note a [[link]] under the cursor points
// to, or the current note when the cursor is not on a link. oldTitle is that note's current title,
// the key rewritten in backlinks.
func (s *Server) renameTarget(uri string, pos position) (id int64, oldTitle string, ok bool, err error) {
	text, err := s.documentText(uri)
	if err != nil {
		return 0, "", false, err
	}
	dict, err := s.keywordDict()
	if err != nil {
		return 0, "", false, err
	}
	for _, ref := range link.ParseMarkdown(text) {
		if markdownContainsPosition(ref, pos) {
			target, found := s.markdownTarget(uri, ref)
			return target.NoteID, target.Title, found, nil
		}
	}
	for _, ref := range link.Refs(text) {
		if !refContainsPosition(ref, pos) {
			continue
		}
		kw, found := dict[ref.Text]
		if !found {
			return 0, "", false, nil // unresolved link: nothing to rename
		}
		key := ref.Text
		if self := s.xv.SelfName(); self != "" {
			key = strings.TrimPrefix(key, self+":")
		}
		target, found, err := s.store.ResolveLink(key, s.cfg.LinkFormat)
		if err != nil {
			return 0, "", false, err
		}
		if found {
			return kw.NoteID, target.Title, true, nil
		}
		return 0, "", false, nil
	}

	// Not on a link: rename the current note's metadata title.
	currentID, ok := s.noteIDFromURI(uri)
	if !ok {
		return 0, "", false, nil
	}
	meta, found, err := note.ReadMetadata(s.cfg.MetadataPath(currentID))
	if err != nil {
		return 0, "", false, err
	}
	if !found || meta.Title == "" {
		return 0, "", false, nil
	}
	return currentID, meta.Title, true, nil
}
