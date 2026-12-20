package lsp

import (
	"slices"
	"strings"

	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
	protocol "typefox.dev/lsp"
)

func tagAt(text string, pos position) (note.InlineTag, bool) {
	var found note.InlineTag
	note.ScanInlineTags(text, func(tag note.InlineTag) {
		if tag.Line == int(pos.Line) && tag.StartByte <= int(pos.Character) && int(pos.Character) < tag.EndByte {
			found = tag
		}
	})
	return found, found.Name != ""
}

func tagRange(tag note.InlineTag) rangeValue {
	return newRange(tag.Line, tag.StartByte, tag.Line, tag.EndByte)
}

func (s *Server) tagReferences(name string) ([]location, error) {
	sources, err := s.store.NotesWithTag(name)
	if err != nil {
		return nil, err
	}
	out := []location{}
	err = s.visitSources(s.withOpenSources(sources), func(_ store.NoteRef, _, uri, body string) error {
		note.ScanInlineTags(body, func(tag note.InlineTag) {
			if tag.Name == name {
				out = append(out, location{URI: documentURI(uri), Range: tagRange(tag)})
			}
		})
		return nil
	})
	return out, err
}

func (s *Server) tagCompletion(uri, text string, pos position) ([]completionItem, error) {
	items := []completionItem{}
	lines := strings.Split(text, "\n")
	row, col := int(pos.Line), int(pos.Character)
	if row >= len(lines) || col > len(lines[row]) || !strings.Contains(lines[row][:col], "#") {
		return items, nil
	}
	// A placeholder makes "#" and "#project/" valid prefixes for the same
	// scanner used by indexing. Keep the suffix to detect code spans and
	// replace the whole token even if completion starts in its middle.
	line := lines[row]
	lines[row] = line[:col] + "a" + line[col:]
	token, ok := tagAt(strings.Join(lines[:row+1], "\n"), pos)
	if !ok || token.StartByte >= col {
		return items, nil
	}
	prefix := strings.ToLower(line[token.StartByte+1 : col])
	names, err := s.store.TagNames()
	if err != nil {
		return nil, err
	}
	owner, err := s.documentOwner(uri)
	if err != nil {
		return nil, err
	}
	for open, body := range s.docs {
		if !s.inVault(open) {
			continue
		}
		note.ScanInlineTags(body, func(tag note.InlineTag) {
			if open != owner || tag.Line != row || tag.StartByte != token.StartByte {
				names = append(names, tag.Name)
			}
		})
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if !strings.HasPrefix(strings.ToLower(name), prefix) || !note.ValidInlineTag(name) {
			continue
		}
		label := "#" + name
		items = append(items, completionItem{
			Label: label, Kind: protocol.ReferenceCompletion, Detail: "tag",
			FilterText: label, InsertText: label,
			TextEdit: plainCompletionTextEdit(row, token.StartByte, token.EndByte-1, label),
		})
	}
	return items, nil
}
