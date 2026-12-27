package export

import (
	"cmp"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/store"
)

// batchRenderer resolves against the whole dictionary but can emit only the
// generated paths in the selection. In particular, excluding one of two notes
// with the same title must never make a formerly ambiguous link unambiguous.
type batchRenderer struct {
	markdownRenderer
	cfg    *config.Config
	source string
	terms  map[string]int64
	files  map[int64]string
	paths  map[string]string
	report *BatchResult
}

func newBatchRenderer(cfg *config.Config, keywords []store.Keyword, inputs map[int64]sourceFile, report *BatchResult) *batchRenderer {
	r := &batchRenderer{
		cfg: cfg, report: report,
		terms: map[string]int64{}, files: map[int64]string{}, paths: map[string]string{},
	}
	for _, k := range keywords {
		if id, ok := r.terms[k.Term]; ok && id != k.NoteID {
			r.terms[k.Term] = 0
		} else {
			r.terms[k.Term] = k.NoteID
		}
	}
	for _, file := range report.Files {
		r.files[file.ID] = file.Path
		r.paths[inputs[file.ID].path] = file.Path
	}
	return r
}

var escapeLabel = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`)

// Most Markdown readers give a plain ATX heading a lowercase, dash-separated
// fragment. Block markers have no portable equivalent and target the file.
func headingFragment(heading string) string {
	slug := strings.Map(func(ch rune) rune {
		switch {
		case unicode.IsLetter(ch), unicode.IsNumber(ch), ch == '-', ch == '_':
			return unicode.ToLower(ch)
		case unicode.IsSpace(ch):
			return '-'
		default:
			return -1
		}
	}, heading)
	if slug == "" {
		return ""
	}
	return "#" + url.PathEscape(slug)
}

func (r *batchRenderer) wiki(ref link.Ref, inner string) (string, bool) {
	text := flattenWiki(inner)
	_, _, external := link.SplitVaultRef(ref.Text, func(name string) bool {
		return name != r.cfg.VaultName && r.cfg.Vaults[name] != ""
	})
	path := r.files[r.terms[ref.Text]]
	if external || path == "" {
		return text, false
	}
	return "[" + escapeLabel.Replace(text) + "](" + path + headingFragment(ref.Heading) + ")", true
}

// renderLine operates on original byte offsets only. Rendering an outer link
// consumes its entire span, including anything that looks like a link in its label.
func (r *batchRenderer) renderLine(line string) string {
	type span struct {
		start, end       int
		text             string
		document, linked bool
	}
	var edits []span
	for _, dest := range link.ParseMarkdown(line) {
		if !slices.Contains(r.cfg.Extensions, filepath.Ext(dest.Target)) && !strings.EqualFold(filepath.Ext(dest.Target), ".md") {
			continue
		}
		path := filepath.Join(filepath.Dir(r.source), dest.Target)
		endLabel := strings.LastIndex(line[dest.Open:dest.Start], "](")
		value := line[dest.Open+1 : dest.Open+endLabel]
		target := r.paths[path]
		if target != "" {
			value = line[dest.Open:dest.Start] + target + line[dest.End:dest.Close]
		}
		edits = append(edits, span{dest.Open, dest.Close, value, true, target != ""})
	}
	for _, m := range actionLink.FindAllStringSubmatchIndex(line, -1) {
		if bareAction.MatchString(line[m[3]:m[1]]) && !link.InlineCodeSpanAt(line, m[0]) {
			edits = append(edits, span{start: m[0], end: m[1], text: r.ActionLink(line[m[2]:m[3]])})
		}
	}
	for _, m := range bareAction.FindAllStringIndex(line, -1) {
		if !link.InlineCodeSpanAt(line, m[0]) {
			edits = append(edits, span{start: m[0], end: m[1]})
		}
	}
	for _, ref := range link.Refs(line) {
		open := ref.OpenByte
		value, linked := r.wiki(ref, line[ref.StartByte:ref.EndByte])
		if open > 0 && line[open-1] == '!' {
			open--
			value = `\!` + value
		}
		edits = append(edits, span{open, ref.CloseByte, value, true, linked})
	}
	if len(edits) == 0 {
		return line
	}
	slices.SortStableFunc(edits, func(a, b span) int { return cmp.Compare(a.start, b.start) })
	var b strings.Builder
	from := 0
	for _, edit := range edits {
		if edit.start < from {
			continue
		}
		if edit.linked {
			r.report.Linked++
		} else if edit.document {
			r.report.Flattened++
		}
		b.WriteString(line[from:edit.start])
		b.WriteString(edit.text)
		from = edit.end
	}
	b.WriteString(line[from:])
	return b.String()
}
