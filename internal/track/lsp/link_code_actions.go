package lsp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	protocol "typefox.dev/lsp"
)

func (s *Server) codeActions(uri string, rng rangeValue) ([]codeAction, error) {
	return s.collectCodeActions(uri, rng, s.lazyQuickFixes)
}

// actionSource ties a choice to its source text and (for rename) stable target.
// Rebuild commands from the current document rather than accepting client arguments.
type actionSource struct {
	URI     string     `json:"uri"`
	Range   rangeValue `json:"range"`
	Version int32      `json:"version"`
	NoteID  int64      `json:"noteID,omitempty"`
}

func (s *Server) actionData(uri string, rng rangeValue, id int64) *json.RawMessage {
	data, _ := json.Marshal(actionSource{URI: uri, Range: rng, Version: s.versions[uri], NoteID: id})
	raw := json.RawMessage(data)
	return &raw
}

func (s *Server) resolveCodeAction(action codeAction) (any, *rpcError) {
	var source actionSource
	if action.Data == nil || json.Unmarshal(*action.Data, &source) != nil || !s.inVault(source.URI) {
		return nil, &rpcError{Code: -32602, Message: "invalid track code action source"}
	}
	stale := &rpcError{Code: -32801, Message: "the note or link changed; request code actions again"}
	if source.Version != s.versions[source.URI] {
		return nil, stale
	}
	actions, err := s.collectCodeActions(source.URI, source.Range, false)
	if err != nil {
		return nil, &rpcError{Code: -32000, Message: err.Error()}
	}
	for _, candidate := range actions {
		var current actionSource
		if candidate.Kind == action.Kind && candidate.Title == action.Title &&
			json.Unmarshal(*candidate.Data, &current) == nil && current == source {
			return candidate, nil
		}
	}
	return nil, stale
}

func (s *Server) collectCodeActions(uri string, rng rangeValue, lazy bool) ([]codeAction, error) {
	if !s.inVault(uri) {
		return []codeAction{}, nil
	}
	text, err := s.documentText(uri)
	if err != nil {
		return nil, err
	}
	dict, err := s.keywordDict()
	if err != nil {
		return nil, err
	}
	var actions []codeAction
	for _, ref := range link.Refs(text) {
		// An explicit missing ID is not a request to create a title with that spelling.
		key := ref.Text
		if self := s.cfg.VaultName; self != "" {
			key = strings.TrimPrefix(key, self+":")
		}
		if _, explicit := link.ExplicitID(key, s.cfg.LinkFormat); explicit {
			continue
		}
		if _, _, qualified := link.SplitVaultRef(ref.Text, s.xv.IsVault); qualified {
			continue
		}
		if _, ok := dict[ref.Text]; ok {
			continue
		}
		if !rangeTouchesRef(rng, ref) {
			continue
		}
		title := ref.Text
		replacement, ok := refKeyRange(text, ref)
		if !ok {
			continue
		}
		action := codeAction{
			Title: fmt.Sprintf("Create note %q", title),
			Kind:  protocol.QuickFix,
			Data:  s.actionData(uri, replacement, 0),
		}
		if !lazy {
			action.Command = createNoteLSPCommand(title, uri, replacement)
		}
		actions = append(actions, action)
	}
	if action, ok := s.renameNoteAction(uri, rng); ok {
		actions = append(actions, action)
	}
	if actions == nil {
		actions = []codeAction{}
	}
	return actions, nil
}

// renameNoteAction offers renaming the note the action range targets: the note a resolved [[link]]
// under the range points to, or the current note when the range is not on a link. The client uses the target ID to bind the prompt to this note.
func (s *Server) renameNoteAction(uri string, rng rangeValue) (codeAction, bool) {
	id, oldTitle, ok, err := s.renameTarget(uri, rng.Start)
	if err != nil || !ok || oldTitle == "" {
		return codeAction{}, false
	}
	return codeAction{
		Title: fmt.Sprintf("Rename note %q", oldTitle),
		Kind:  protocol.Refactor,
		Data:  s.actionData(uri, rng, id),
		// The dedicated Neovim rename binding reads the command directly.
		Command: renameNoteLSPCommand(uri, rng.Start, oldTitle, id),
	}, true
}

func refKeyRange(text string, ref link.Ref) (rangeValue, bool) {
	lines := strings.Split(text, "\n")
	if ref.Line < 0 || ref.Line >= len(lines) || ref.StartByte > ref.EndByte || ref.EndByte > len(lines[ref.Line]) {
		return rangeValue{}, false
	}
	inner := lines[ref.Line][ref.StartByte:ref.EndByte]
	i := strings.Index(inner, ref.Text)
	if i < 0 {
		return rangeValue{}, false
	}
	start := ref.StartByte + i
	return newRange(ref.Line, start, ref.Line, start+len(ref.Text)), true
}

func rangeTouchesRef(rng rangeValue, ref link.Ref) bool {
	startLine := int(rng.Start.Line)
	endLine := int(rng.End.Line)
	startCharacter := int(rng.Start.Character)
	endCharacter := int(rng.End.Character)
	if startLine > ref.Line || endLine < ref.Line {
		return false
	}
	start := ref.OpenByte
	end := ref.CloseByte
	if startLine == endLine && startCharacter == endCharacter {
		return startLine == ref.Line && startCharacter >= start && startCharacter <= end
	}
	rangeStart := 0
	if startLine == ref.Line {
		rangeStart = startCharacter
	}
	rangeEnd := end
	if endLine == ref.Line {
		rangeEnd = endCharacter
	}
	return rangeStart <= end && rangeEnd >= start
}
