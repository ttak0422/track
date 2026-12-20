package lsp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/editorview"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
	protocol "typefox.dev/lsp"
)

type documentMove struct {
	from, to, newURI string
}

// A file operation can change page/record placement. It cannot assign an ID,
// move a journal, rename an editor alias, or authorize a path outside the vault.
func (s *Server) movePath(uri string) (string, int64, bool) {
	raw, err := pathFromURI(uri)
	if err != nil || editorview.IsViewPath(raw) || strings.ContainsAny(uri, "?#") {
		return "", 0, false
	}
	path, err := s.canonicalDocumentPath(uri)
	if err != nil {
		return "", 0, false
	}
	kind := filepath.Base(filepath.Dir(path))
	if kind != config.PageDirName && kind != config.RecordDirName {
		return "", 0, false
	}
	id, err := note.IDFromPath(path)
	if err != nil || id < 1 || filepath.Base(path) != strconv.FormatInt(id, 10)+s.cfg.PrimaryExt() {
		return "", 0, false
	}
	return path, id, true
}

func (s *Server) documentMoves(raw json.RawMessage, after bool) (map[int64]documentMove, error) {
	var params protocol.RenameFilesParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	if !s.cfg.SplitDocuments {
		return nil, nil
	}
	moves := map[int64]documentMove{}
	for _, file := range params.Files {
		from, id, ok := s.movePath(file.OldURI)
		to, newID, valid := s.movePath(file.NewURI)
		if !ok || !valid || id != newID || from == to {
			continue
		}
		present, absent := from, to
		if after {
			present, absent = to, from
		}
		if _, err := os.Lstat(present); err != nil {
			return nil, fmt.Errorf("cannot verify document move: %w", err)
		}
		if _, err := os.Lstat(absent); !os.IsNotExist(err) {
			return nil, fmt.Errorf("expected an unused document path at %s", absent)
		}
		moves[id] = documentMove{from: from, to: to, newURI: file.NewURI}
	}
	return moves, nil
}

// willRenameFiles returns edits against the pre-move URIs. Evaluate a batch
// together so a link between two notes moving together stays relative.
func (s *Server) willRenameFiles(raw json.RawMessage) (any, error) {
	moves, err := s.documentMoves(raw, false)
	if err != nil || len(moves) == 0 {
		return nil, err
	}
	// FullStrict rebuilds edges without recording activity in the sidecars.
	if _, err := index.New(s.cfg, s.store).FullStrict(); err != nil {
		return nil, err
	}
	var sources []store.NoteRef
	for id := range moves {
		src, found, err := s.store.NoteByID(id)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("missing document %d", id)
		}
		backlinks, err := s.store.Backlinks(id)
		if err != nil {
			return nil, err
		}
		sources = append(sources, src)
		sources = append(sources, backlinks...)
	}
	changes := map[documentURI][]textEdit{}
	seen := map[int64]bool{}
	for _, src := range s.withOpenSources(sources) {
		if seen[src.NoteID] {
			continue
		}
		seen[src.NoteID] = true
		path := s.cfg.PathForKind(src.FileKind, src.NoteID)
		body, err := s.documentText(uriFromPath(path))
		if err != nil {
			return nil, err
		}
		edits, err := s.moveEdits(src.NoteID, path, body, moves)
		if err != nil {
			return nil, err
		}
		if len(edits) != 0 {
			uri := s.uriForPath(s.editorPath(s.cfg, src.NoteID, src.FileKind, src.Title))
			changes[documentURI(uri)] = edits
		}
	}
	if len(changes) == 0 {
		return nil, nil
	}
	return &workspaceEdit{Changes: changes}, nil
}

func (s *Server) moveEdits(sourceID int64, source, body string, moves map[int64]documentMove) ([]textEdit, error) {
	// Use the configured vault prefix consistently even if the client used a
	// symlinked path (for example /var and /private/var on macOS).
	after := func(id int64, path string) string {
		if move, ok := moves[id]; ok {
			return filepath.Join(s.cfg.VaultDir, filepath.Base(filepath.Dir(move.to)), filepath.Base(move.to))
		}
		return path
	}
	newDir := filepath.Dir(after(sourceID, source))
	var edits []textEdit
	for _, ref := range link.ParseMarkdown(body) {
		// Restrict edits to actual track destinations. Both directories have
		// equal depth, so vault-relative assets keep their existing paths.
		target, found, err := s.store.MarkdownTarget(s.cfg, source, ref)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		to := after(target.NoteID, s.cfg.PathForKind(target.FileKind, target.NoteID))
		if filepath.Join(newDir, ref.Target) == to {
			continue
		}
		rel, err := filepath.Rel(newDir, to)
		if err != nil {
			return nil, err
		}
		edits = append(edits, textEdit{
			Range: newRange(ref.Line, ref.Start, ref.Line, ref.End), NewText: filepath.ToSlash(rel),
		})
	}
	return edits, nil
}

// didRenameFiles only follows observed moves. A rename normally preserves the
// mtime, so a stat-based refresh could leave obsolete relative-link edges.
func (s *Server) didRenameFiles(raw json.RawMessage) error {
	moves, err := s.documentMoves(raw, true)
	if err != nil || len(moves) == 0 {
		return err
	}
	if _, err := index.New(s.cfg, s.store).FullStrict(); err != nil {
		return err
	}
	for id, move := range moves {
		if editorview.Enabled() {
			src, found, err := s.store.NoteByID(id)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("missing document %d after move", id)
			}
			if _, err := editorview.Ensure(s.cfg, src.FileKind, id, src.Title); err != nil {
				return err
			}
		}
		// Preserve an open alias and its unsaved contents. A client that
		// opened the physical path moves to its own spelling of newUri.
		for uri, pinned := range s.docPaths {
			if pinned == move.from {
				if path, err := s.canonicalDocumentPath(uri); err == nil && path == move.to {
					s.docPaths[uri] = move.to
				}
			}
		}
		old, err := s.documentOwner(uriFromPath(move.from))
		if err != nil {
			return err
		}
		if old != "" {
			if other, err := s.documentOwner(move.newURI); err != nil {
				return err
			} else if other != "" {
				return fmt.Errorf("cannot move an open document over another buffer: %s", other)
			}
			s.docs[move.newURI], s.versions[move.newURI], s.docPaths[move.newURI] = s.docs[old], s.versions[old], move.to
			delete(s.docs, old)
			delete(s.versions, old)
			delete(s.docPaths, old)
		}
	}
	return nil
}
