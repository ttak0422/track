// Package fence recognizes Markdown code fences without interpreting their contents.
package fence

import "strings"

// scan reports whether line is a code-fence line and returns its marker char, run length, and
// info string. Follows CommonMark: up to 3 leading spaces, then 3+ backticks or tildes; a backtick
// fence's info string may not contain a backtick.
func scan(line string) (marker byte, length int, info string, ok bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 {
		return 0, 0, "", false
	}
	rest := line[indent:]
	if len(rest) < 3 {
		return 0, 0, "", false
	}
	ch := rest[0]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := 0
	for n < len(rest) && rest[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info = strings.TrimSpace(rest[n:])
	if ch == '`' && strings.Contains(info, "`") {
		return 0, 0, "", false
	}
	return ch, n, info, true
}

// State tracks a single Markdown document, starting outside any code fence.
type State struct {
	marker byte
	length int
}

// Protected consumes a line and reports whether it belongs to a fenced block,
// including the opening and closing lines.
func (s *State) Protected(line string) bool {
	ch, width, info, ok := scan(line)
	if s.length > 0 {
		if ok && ch == s.marker && width >= s.length && info == "" {
			*s = State{}
		}
		return true
	}
	if ok {
		s.marker, s.length = ch, width
	}
	return ok
}

// Replace renders complete blocks tagged with language. A longer enclosing
// fence protects any examples inside it, including shorter closing markers.
func Replace(body, language string, render func(string) string) string {
	lines := strings.Split(body, "\n")
	var out []string
	next := 0
	for i := 0; i < len(lines); i++ {
		marker, width, info, ok := scan(lines[i])
		if !ok {
			continue
		}
		from := i
		for i++; i < len(lines); i++ {
			m, n, rest, ok := scan(lines[i])
			if ok && m == marker && n >= width && rest == "" {
				break
			}
		}
		if i == len(lines) {
			break
		}
		fields := strings.Fields(info)
		if len(fields) == 0 || !strings.EqualFold(fields[0], language) {
			continue
		}
		out = append(out, lines[next:from]...)
		out = append(out, render(strings.Join(lines[from+1:i], "\n")))
		next = i + 1
	}
	if next == 0 {
		return body
	}
	return strings.Join(append(out, lines[next:]...), "\n")
}
