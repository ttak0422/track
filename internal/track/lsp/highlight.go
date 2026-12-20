package lsp

import (
	"cmp"
	"slices"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
	protocol "typefox.dev/lsp"
)

func markdownContainsPosition(ref link.MarkdownLink, pos position) bool {
	return ref.Line == int(pos.Line) && int(pos.Character) >= ref.Open && int(pos.Character) < ref.Close
}

// IDs only identify a note within a vault. Unresolved wiki links still share
// a spelling, but a display label or section anchor never changes identity.
type highlightTarget struct {
	vault      string
	id         int64
	unresolved string
}

func (s *Server) wikiHighlightTarget(key string, dict map[string]store.Keyword) highlightTarget {
	vault, title, qualified := link.SplitVaultRef(key, s.xv.IsVault)
	if qualified {
		if res, found, err := s.xv.Resolve(vault, title); err == nil && found {
			return highlightTarget{vault: vault, id: res.NoteID}
		}
	} else if kw, ok := dict[key]; ok {
		return highlightTarget{id: kw.NoteID}
	}
	return highlightTarget{unresolved: key}
}

func (s *Server) documentHighlights(uri string, pos position) ([]protocol.DocumentHighlight, error) {
	out := []protocol.DocumentHighlight{}
	if !s.inVault(uri) {
		return out, nil
	}
	text, err := s.documentText(uri)
	if err != nil {
		return nil, err
	}
	add := func(r rangeValue) {
		out = append(out, protocol.DocumentHighlight{Range: r, Kind: protocol.Text})
	}
	if current, ok := tagAt(text, pos); ok {
		note.ScanInlineTags(text, func(tag note.InlineTag) {
			if tag.Name == current.Name {
				add(tagRange(tag))
			}
		})
		return out, nil
	}

	refs, paths := link.Refs(text), link.ParseMarkdown(text)
	var key string
	var target highlightTarget
	for _, ref := range refs {
		if refContainsPosition(ref, pos) || includeBangPos(text, ref, pos) {
			key = ref.Text
			break
		}
	}
	if key == "" {
		for _, ref := range paths {
			if markdownContainsPosition(ref, pos) {
				target.id, _ = s.markdownID(uri, ref)
				break
			}
		}
		if target.id == 0 {
			return out, nil
		}
	}
	dict, err := s.keywordDict()
	if err != nil {
		return nil, err
	}
	if key != "" {
		target = s.wikiHighlightTarget(key, dict)
	}
	for _, ref := range refs {
		if s.wikiHighlightTarget(ref.Text, dict) == target {
			add(newRange(ref.Line, ref.OpenByte, ref.Line, ref.CloseByte))
		}
	}
	if target.id != 0 && target.vault == "" {
		for _, ref := range paths {
			if id, ok := s.markdownID(uri, ref); ok && id == target.id {
				add(newRange(ref.Line, ref.Open, ref.Line, ref.Close))
			}
		}
	}
	slices.SortFunc(out, func(a, b protocol.DocumentHighlight) int {
		return cmp.Or(cmp.Compare(a.Range.Start.Line, b.Range.Start.Line), cmp.Compare(a.Range.Start.Character, b.Range.Start.Character))
	})
	return out, nil
}
