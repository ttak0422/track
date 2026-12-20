package link

import (
	"net/url"
	"regexp"
	"strings"
)

// MarkdownLink holds a single-line relative Markdown destination. All offsets
// are byte columns. Start:End excludes angle brackets, query and fragment.
type MarkdownLink struct {
	Target, Fragment              string
	Line, Open, Close, Start, End int
}

var inlineDestination = regexp.MustCompile(`\[(?:\\.|[^\]\\\n]|\[[^\]\n]*\])*\]\([ \t]*(?:<([^<>\n]*)>|((?:[^()\s<>\\]|\\.|\([^()\s]*\))+))(?:[ \t]+(?:"(?:\\.|[^"\\])*"|'[^']*'|\([^)]*\)))?[ \t]*\)`)

func ParseMarkdown(body string) []MarkdownLink {
	if !strings.Contains(body, "](") {
		return nil
	}
	var out []MarkdownLink
	for _, line := range scannableLines(body) {
		for _, m := range inlineDestination.FindAllStringSubmatchIndex(line.Text, -1) {
			open := m[0]
			if open > 0 && line.Text[open-1] == '!' || InlineCodeSpanAt(line.Text, open) {
				continue
			}
			i := open
			for i > 0 && line.Text[i-1] == '\\' {
				i--
			}
			if (open-i)%2 != 0 {
				continue
			}
			start, end := m[2], m[3]
			if start < 0 {
				start, end = m[4], m[5]
			}
			raw := line.Text[start:end]
			u, err := url.Parse(raw)
			if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\\\x00\r\n") {
				continue
			}
			if n := strings.IndexAny(raw, "?#"); n >= 0 {
				end = start + n
			}
			out = append(out, MarkdownLink{Target: u.Path, Fragment: u.Fragment, Line: line.Number, Open: open, Close: m[1], Start: start, End: end})
		}
	}
	return out
}
