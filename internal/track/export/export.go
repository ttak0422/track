// Package export writes a track note out to a portable format. The current target is Markdown.
// The design rationale is docs/adr/0011-markdown-export-pipeline.md and the behaviour is specified in
// docs/spec/export.md.
//
// Export preserves code fences and rewrites inline links in prose.
package export

import (
	"regexp"
	"strings"

	"github.com/ttak0422/track/internal/track/fence"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
)

// Renderer turns the track-specific spans of a note into output for one format. It is the analogue of
// an org-export backend; the first implementation is Markdown (see markdown.go).
type Renderer interface {
	// WikiLink renders a [[...]] occurrence given its inner text (the part between the brackets).
	WikiLink(inner string) string
	// ActionLink renders a track action markdown link given its label (empty when the link had none).
	ActionLink(label string) string
	// Frontmatter renders a leading metadata block, or "" when there is nothing to emit.
	Frontmatter(meta note.Metadata) string
}

// Options is the communication channel threaded through a run, the analogue of org-export's info plist.
type Options struct {
	// Frontmatter prepends a metadata block when true.
	Frontmatter bool
}

// Result holds the rendered document.
type Result struct {
	Markdown string
}

var (
	// actionLink matches a markdown link whose destination is an angle-bracketed track action,
	// capturing the label. A plain [text](http://...) link has no "<" after "(" and is left untouched.
	actionLink = regexp.MustCompile(`\[([^\[\]]*)\]\(<[^>]*>\)`)
	// bareAction matches an angle-bracketed action that stands without a label.
	bareAction = regexp.MustCompile(`<(?:journal|note)\?[^>]*>`)
)

// Export renders a note with the given renderer and options.
func Export(n *note.Note, r Renderer, opts Options) (Result, error) {
	var res Result
	var out []string

	if opts.Frontmatter {
		if fm := r.Frontmatter(n.Meta); fm != "" {
			// The trailing "" becomes a blank line between the frontmatter and the body after join.
			out = append(out, strings.TrimRight(fm, "\n"), "")
		}
	}

	var block fence.State
	for _, line := range strings.Split(strings.TrimRight(n.Body, "\n"), "\n") {
		if !block.Protected(line) {
			line = transformInline(line, n.Path, r)
		}
		out = append(out, line)
	}

	res.Markdown = strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
	return res, nil
}

// transformInline rewrites the track-specific inline spans of a single body line. Action links are
// handled before wiki links; their single-bracket label cannot match the double-bracket wiki pattern,
// so the order only matters for clarity.
func transformInline(line, source string, r Renderer) string {
	// A directory renderer also rewrites ordinary Markdown links. It needs
	// all spans in the original line to avoid transforming generated text.
	if inline, ok := r.(interface {
		renderLine(line, source string) string
	}); ok {
		return inline.renderLine(line, source)
	}
	line = actionLink.ReplaceAllStringFunc(line, func(m string) string {
		return r.ActionLink(actionLink.FindStringSubmatch(m)[1])
	})
	line = bareAction.ReplaceAllString(line, "")
	refs := link.Refs(line)
	for i := len(refs) - 1; i >= 0; i-- {
		ref := refs[i]
		line = line[:ref.OpenByte] + r.WikiLink(line[ref.StartByte:ref.EndByte]) + line[ref.CloseByte:]
	}
	return line
}
