package lsp

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ttak0422/track/internal/track/fence"
	"github.com/ttak0422/track/internal/track/link"
	protocol "typefox.dev/lsp"
)

// foldingRanges uses the same ATX and fence rules as link navigation. Keep
// blank separators visible and omit empty sections and single-line ranges.
func (s *Server) foldingRanges(uri string) ([]protocol.FoldingRange, error) {
	out := []protocol.FoldingRange{}
	if !s.inVault(uri) {
		return out, nil
	}
	body, err := s.documentText(uri)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(body, "\n")
	add := func(start, end int) {
		for end > start && strings.TrimSpace(lines[end]) == "" {
			end--
		}
		if start < end {
			out = append(out, protocol.FoldingRange{
				StartLine: new(uint32(start)), EndLine: new(uint32(end)), Kind: string(protocol.Region),
			})
		}
	}

	headings := link.Headings(body)
	for i, h := range headings {
		end := len(lines) - 1
		for _, next := range headings[i+1:] {
			if next.Level <= h.Level {
				end = next.Line - 1
				break
			}
		}
		add(h.Line, end)
	}

	var state fence.State
	start := -1
	for i, line := range lines {
		if !state.Protected(strings.TrimLeft(line, " \t")) {
			continue
		}
		if start == -1 {
			start = i
		} else if state == (fence.State{}) {
			add(start, i)
			start = -1
		}
	}
	if start != -1 {
		add(start, len(lines)-1)
	}
	slices.SortFunc(out, func(a, b protocol.FoldingRange) int {
		return cmp.Compare(*a.StartLine, *b.StartLine)
	})
	return out, nil
}
