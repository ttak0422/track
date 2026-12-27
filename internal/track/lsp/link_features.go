package lsp

import (
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
	protocol "typefox.dev/lsp"
)

func (s *Server) documentLinks(uri string) ([]documentLink, error) {
	if !s.inVault(uri) {
		return []documentLink{}, nil
	}
	text, err := s.documentText(uri)
	if err != nil {
		return nil, err
	}
	currentID, hasCurrentID := s.noteIDFromURI(uri)
	dict, err := s.keywordDict()
	if err != nil {
		return nil, err
	}
	// Resolving a note's editor URI can read metadata, verify its alias and
	// inspect every open document. Do it once per local note in this response.
	// The next request must see changes to titles and open buffer ownership.
	targets := make(map[int64]protocol.URI)
	localTarget := func(kind string, id int64) protocol.URI {
		if target, ok := targets[id]; ok {
			return target
		}
		target := protocol.URI(s.uriForPath(s.notePath(kind, id)))
		targets[id] = target
		return target
	}

	refs := link.Refs(text)
	links := make([]documentLink, 0, len(refs))
	for _, ref := range refs {
		// The qualifier gate runs before the local dictionary, mirroring the indexer.
		if res, _, _, state := s.resolveQualified(ref.Text); state != notQualified {
			if state == crossResolved {
				target := protocol.URI(s.uriForPath(res.Path))
				links = append(links, documentLink{
					Range:   newRange(ref.Line, ref.StartByte, ref.Line, ref.EndByte),
					Target:  &target,
					Tooltip: ref.Text,
				})
			}
			continue
		}
		kw, ok := dict[ref.Text]
		if !ok {
			continue // unresolved [[...]]: the Lua side highlights these separately
		}
		// A same-note link is inert unless it carries a heading anchor, which navigates within the note.
		if hasCurrentID && kw.NoteID == currentID && ref.Heading == "" {
			continue
		}
		target := localTarget(kw.FileKind, kw.NoteID)
		links = append(links, documentLink{
			Range:   newRange(ref.Line, ref.StartByte, ref.Line, ref.EndByte),
			Target:  &target,
			Tooltip: ref.Text,
		})
	}
	for _, ref := range link.ParseMarkdown(text) {
		n, ok := s.markdownTarget(uri, ref)
		if !ok || hasCurrentID && n.NoteID == currentID && ref.Fragment == "" {
			continue
		}
		target := localTarget(n.FileKind, n.NoteID)
		links = append(links, documentLink{Range: newRange(ref.Line, ref.Start, ref.Line, ref.End), Target: &target, Tooltip: n.Title})
	}
	return links, nil
}

func (s *Server) backlinks(uri string) ([]backlink, error) {
	if !s.inVault(uri) {
		return []backlink{}, nil
	}
	currentID, ok := s.noteIDFromURI(uri)
	if !ok {
		return []backlink{}, nil
	}
	return s.backlinksTo(currentID)
}

func (s *Server) outgoingLinks(uri string) ([]outgoingLink, error) {
	if !s.inVault(uri) {
		return []outgoingLink{}, nil
	}
	text, err := s.documentText(uri)
	if err != nil {
		return nil, err
	}
	currentID, hasCurrentID := s.noteIDFromURI(uri)
	dict, err := s.keywordDict()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(text, "\n")
	var out []outgoingLink
	for _, ref := range link.Refs(text) {
		kw, ok := dict[ref.Text]
		if !ok {
			continue
		}
		if hasCurrentID && kw.NoteID == currentID && ref.Heading == "" {
			continue
		}
		preview := ""
		if ref.Line >= 0 && ref.Line < len(lines) {
			preview = strings.TrimSpace(lines[ref.Line])
		}
		targetPath := s.notePath(kw.FileKind, kw.NoteID)
		title := kw.Term
		if resolved, found, err := s.store.ResolveLink(ref.Text, s.cfg.LinkFormat); err == nil && found {
			title = resolved.Title
		}
		out = append(out, outgoingLink{
			NoteID:  kw.NoteID,
			URI:     s.uriForPath(targetPath),
			Path:    targetPath,
			Title:   title,
			Range:   newRange(ref.Line, ref.OpenByte, ref.Line, ref.CloseByte),
			Preview: preview,
		})
	}
	for _, ref := range link.ParseMarkdown(text) {
		n, ok := s.markdownTarget(uri, ref)
		if !ok || hasCurrentID && n.NoteID == currentID && ref.Fragment == "" {
			continue
		}
		path := s.notePath(n.FileKind, n.NoteID)
		out = append(out, outgoingLink{NoteID: n.NoteID, URI: s.uriForPath(path), Path: path, Title: n.Title, Range: newRange(ref.Line, ref.Open, ref.Line, ref.Close), Preview: strings.TrimSpace(lines[ref.Line])})
	}
	if out == nil {
		out = []outgoingLink{}
	}
	return out, nil
}

// backlinkSources includes open notes even when their unsaved text has added a new reference.
// The durable index remains a view of disk; the actual link occurrences are filtered from current text.
func (s *Server) backlinkSources(id int64) ([]store.NoteRef, error) {
	sources, err := s.store.Backlinks(id)
	if err != nil {
		return nil, err
	}
	return s.withOpenSources(sources), nil
}

func (s *Server) withOpenSources(sources []store.NoteRef) []store.NoteRef {
	seen := map[int64]bool{}
	for _, src := range sources {
		seen[src.NoteID] = true
	}
	for uri := range s.docs {
		path, err := s.canonicalDocumentPath(uri)
		if err != nil {
			continue
		}
		sourceID, err := note.IDFromPath(path)
		if err != nil || seen[sourceID] {
			continue
		}
		kind, ok := s.cfg.KindFromPath(path)
		if !ok {
			continue
		}
		title := ""
		if meta, _, err := note.ReadMetadata(s.cfg.MetadataPath(sourceID)); err == nil {
			title = meta.Title
		}
		sources = append(sources, store.NoteRef{NoteID: sourceID, FileKind: kind, Title: title})
		seen[sourceID] = true
	}
	return sources
}

func (s *Server) backlinksTo(noteID int64) ([]backlink, error) {
	sources, err := s.backlinkSources(noteID)
	if err != nil {
		return nil, err
	}
	dict, err := s.keywordDict()
	if err != nil {
		return nil, err
	}

	var out []backlink
	err = s.visitSources(sources, func(source store.NoteRef, sourcePath, sourceURI, text string) error {
		lines := strings.Split(text, "\n")
		for _, ref := range link.Refs(text) {
			kw, ok := dict[ref.Text]
			if !ok || kw.NoteID != noteID {
				continue
			}
			preview := ""
			if ref.Line >= 0 && ref.Line < len(lines) {
				preview = strings.TrimSpace(lines[ref.Line])
			}
			out = append(out, backlink{
				NoteID:  source.NoteID,
				URI:     sourceURI,
				Path:    sourcePath,
				Title:   source.Title,
				Range:   newRange(ref.Line, ref.OpenByte, ref.Line, ref.CloseByte),
				Preview: preview,
			})
		}
		for _, ref := range link.ParseMarkdown(text) {
			target, ok, err := s.store.MarkdownTarget(s.cfg, s.cfg.PathForKind(source.FileKind, source.NoteID), ref)
			if err != nil {
				return err
			}
			if !ok || target.NoteID != noteID {
				continue
			}
			out = append(out, backlink{NoteID: source.NoteID, URI: sourceURI, Path: sourcePath, Title: source.Title, Range: newRange(ref.Line, ref.Open, ref.Line, ref.Close), Preview: strings.TrimSpace(lines[ref.Line])})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []backlink{}
	}
	return out, nil
}

func (s *Server) references(uri string, pos position) ([]location, error) {
	if !s.inVault(uri) {
		return []location{}, nil
	}
	text, err := s.documentText(uri)
	targetID, ok := s.noteIDFromURI(uri)
	if err != nil && !ok {
		return nil, err
	}
	if err == nil {
		if tag, found := tagAt(text, pos); found {
			return s.tagReferences(tag.Name)
		}
		targetID, ok, err = s.referenceTarget(uri, text, pos)
		if err != nil {
			return nil, err
		}
	}
	if !ok {
		return []location{}, nil
	}
	backlinks, err := s.backlinksTo(targetID)
	if err != nil {
		return nil, err
	}
	out := make([]location, 0, len(backlinks))
	for _, backlink := range backlinks {
		out = append(out, location{
			URI:   protocol.DocumentURI(backlink.URI),
			Range: backlink.Range,
		})
	}
	return out, nil
}

func (s *Server) referenceTarget(uri, text string, pos position) (int64, bool, error) {
	for _, ref := range link.Refs(text) {
		if !refContainsPosition(ref, pos) {
			continue
		}
		dict, err := s.keywordDict()
		if err != nil {
			return 0, false, err
		}
		kw, ok := dict[ref.Text]
		return kw.NoteID, ok, nil
	}
	for _, ref := range link.ParseMarkdown(text) {
		if markdownContainsPosition(ref, pos) {
			id, ok := s.markdownID(uri, ref)
			return id, ok, nil
		}
	}
	currentID, ok := s.noteIDFromURI(uri)
	return currentID, ok, nil
}

func (s *Server) refreshDocumentLinks(uri string) error {
	srcID, ok := s.noteIDFromURI(uri)
	if !ok {
		return nil
	}
	text, err := s.documentText(uri)
	if err != nil {
		return err
	}
	dict, err := s.keywordDict()
	if err != nil {
		return err
	}
	var dstIDs []int64
	var ext []store.ExtRef
	seen := map[int64]bool{}
	seenExt := map[store.ExtRef]bool{}
	for _, ref := range link.ParseMarkdown(text) {
		if id, ok := s.markdownID(uri, ref); ok && !seen[id] {
			seen[id] = true
			dstIDs = append(dstIDs, id)
		}
	}
	for _, ref := range link.Refs(text) {
		// Mirror the indexer: refs qualified with another vault's name become (vault, title) ext edges,
		// never local links. The active vault's own name is not a qualifier (IsVault), so it falls
		// through to the dictionary below and writes a plain links row.
		if vault, title, ok := link.SplitVaultRef(ref.Text, s.xv.IsVault); ok {
			key, valid := store.NewExtRef(vault, title, s.cfg.LinkFormat)
			if !valid {
				continue
			}
			if !seenExt[key] {
				seenExt[key] = true
				ext = append(ext, key)
			}
			continue
		}
		kw, ok := dict[ref.Text]
		if !ok || seen[kw.NoteID] {
			continue
		}
		seen[kw.NoteID] = true
		dstIDs = append(dstIDs, kw.NoteID)
	}
	if err := s.store.ReplaceLinks(srcID, dstIDs); err != nil {
		return err
	}
	return s.store.ReplaceExtLinks(srcID, ext)
}

func (s *Server) definition(uri string, pos position) (*location, error) {
	if !s.inVault(uri) {
		return nil, nil
	}
	text, err := s.documentText(uri)
	if err != nil {
		return nil, err
	}
	currentID, hasCurrentID := s.noteIDFromURI(uri)
	dict, err := s.keywordDict()
	if err != nil {
		return nil, err
	}
	for _, ref := range link.ParseMarkdown(text) {
		if !markdownContainsPosition(ref, pos) {
			continue
		}
		n, ok := s.markdownTarget(uri, ref)
		if !ok || hasCurrentID && n.NoteID == currentID && ref.Fragment == "" {
			continue
		}
		path := s.notePath(n.FileKind, n.NoteID)
		row := 0
		if ref.Fragment != "" {
			if block, ok := strings.CutPrefix(ref.Fragment, "^"); ok {
				row, _ = s.blockLine(path, block)
			} else {
				for level := 1; level <= 6; level++ {
					if l, found := s.headingLine(path, level, ref.Fragment); found {
						row = l
						break
					}
				}
			}
		}
		return &location{URI: protocol.DocumentURI(s.uriForPath(path)), Range: newRange(row, 0, row, 0)}, nil
	}
	for _, ref := range link.Refs(text) {
		if !refContainsPosition(ref, pos) && !includeBangPos(text, ref, pos) {
			continue
		}
		// A qualified ref jumps into its target vault; anchors resolve against that file.
		if res, _, _, state := s.resolveQualified(ref.Text); state != notQualified {
			if state != crossResolved {
				return nil, nil
			}
			line := 0
			if ref.Heading != "" {
				if l, found := s.headingLine(res.Path, ref.HeadingLevel, ref.Heading); found {
					line = l
				}
			}
			if ref.BlockID != "" {
				if l, found := s.blockLine(res.Path, ref.BlockID); found {
					line = l
				}
			}
			return &location{
				URI:   protocol.DocumentURI(s.uriForPath(res.Path)),
				Range: newRange(line, 0, line, 0),
			}, nil
		}
		kw, ok := dict[ref.Text]
		if !ok {
			return nil, nil
		}
		// A heading or block anchor ([[note#heading]], [[note#^id]]) navigates within the note,
		// so same-note links are still worth following; a plain self-link has nowhere to jump.
		if hasCurrentID && kw.NoteID == currentID && ref.Heading == "" && ref.BlockID == "" {
			return nil, nil
		}
		line := 0
		if ref.Heading != "" {
			if l, found := s.headingLine(s.notePath(kw.FileKind, kw.NoteID), ref.HeadingLevel, ref.Heading); found {
				line = l
			}
		}
		if ref.BlockID != "" {
			if l, found := s.blockLine(s.notePath(kw.FileKind, kw.NoteID), ref.BlockID); found {
				line = l
			}
		}
		return &location{
			URI:   protocol.DocumentURI(s.uriForPath(s.notePath(kw.FileKind, kw.NoteID))),
			Range: newRange(line, 0, line, 0),
		}, nil
	}
	return nil, nil
}

// headingLine resolves a [[note#heading]] anchor to a 0-based line in the target note.
// It reads the target's current text (open buffer or disk) and returns the first heading whose
// level and text match. The boolean is false when the note has no such heading.
func (s *Server) headingLine(path string, level int, heading string) (int, bool) {
	text, err := s.documentText(s.uriForPath(path))
	if err != nil {
		return 0, false
	}
	return link.FindHeading(text, level, heading)
}

// blockLine resolves a [[note#^id]] block anchor to the marked block's first line in the target note.
func (s *Server) blockLine(path, id string) (int, bool) {
	text, err := s.documentText(s.uriForPath(path))
	if err != nil {
		return 0, false
	}
	from, _, found := link.FindBlock(text, id)
	return from, found
}

func refContainsPosition(ref link.Ref, pos position) bool {
	return ref.Line == int(pos.Line) && int(pos.Character) >= ref.OpenByte && int(pos.Character) < ref.CloseByte
}

// includeBangPos reports whether pos sits on the "!" that prefixes a block include
// (![[...]]). Includes are block-level (link.Includes only accepts a whole-line directive), so
// the "!" must be the first non-space byte of its line, immediately before the ref's "[[".
// This lets Enter on the leading "!" of an include follow it, without treating a "!" that
// happens to precede a plain inline [[...]] as a navigable span.
func includeBangPos(text string, ref link.Ref, pos position) bool {
	if ref.Line != int(pos.Line) || int(pos.Character) != ref.OpenByte-1 {
		return false
	}
	lines := strings.Split(text, "\n")
	if ref.Line < 0 || ref.Line >= len(lines) {
		return false
	}
	line := lines[ref.Line]
	trimmed := strings.TrimLeft(line, " \t")
	// ref.OpenByte points at "[["; the "!" sits one byte earlier and must be the line's first
	// non-space byte (block-level include prefix).
	return len(line)-len(trimmed) == ref.OpenByte-1 && strings.HasPrefix(trimmed, "![[")
}

// keywordDict loads the auto-link dictionary keyed by term, so resolving each [[...]] is an O(1) lookup.
func (s *Server) keywordDict() (map[string]store.Keyword, error) {
	if err := s.cfg.ValidateLinkFormat(); err != nil {
		return nil, err
	}
	kws, err := s.store.LinkKeywords(s.cfg.LinkFormat)
	if err != nil {
		return nil, err
	}
	dict := make(map[string]store.Keyword, len(kws))
	for _, kw := range kws {
		if _, ok := dict[kw.Term]; !ok {
			dict[kw.Term] = kw
		}
	}
	// Mirror the indexer (index.keywordDict): a reference qualified with the active vault's own name
	// is not a cross-vault reference, so "self:Term" is another spelling of the local title and every
	// lookup through this dictionary — links, definition, hover, diagnostics, rename — sees it. A note
	// literally titled that way keeps precedence, hence the second pass.
	if self := s.xv.SelfName(); self != "" {
		for _, kw := range kws {
			key := self + ":" + kw.Term
			if _, ok := dict[key]; !ok {
				dict[key] = kw
			}
		}
	}
	return dict, nil
}

func noteIDFromURI(uri string) (int64, bool) {
	path, err := pathFromURI(uri)
	if err != nil {
		return 0, false
	}
	id, err := note.IDFromPath(path)
	return id, err == nil
}

func (s *Server) notePath(kind string, id int64) string {
	title := ""
	if meta, _, err := note.ReadMetadata(s.cfg.MetadataPath(id)); err == nil {
		title = meta.Title
	}
	return s.editorPath(s.cfg, id, kind, title)
}
