package migration

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	"gopkg.in/yaml.v3"
)

// Leave any leading YAML in the document. Only a title is consulted, as a
// fallback when a Markdown export carried its title solely in frontmatter.
func splitHeader(raw string) (header, body string) {
	body = strings.TrimPrefix(raw, "\ufeff")
	first, rest, ok := strings.Cut(body, "\n")
	if ok && strings.TrimSuffix(first, "\r") == "---" {
		for rest != "" {
			line, next, _ := strings.Cut(rest, "\n")
			if strings.TrimSuffix(line, "\r") == "---" {
				// Two horizontal rules around ordinary prose or an H1 do not
				// make that prose a YAML header.
				candidate := raw[:len(raw)-len(next)]
				var node yaml.Node
				if yaml.Unmarshal([]byte(candidate), &node) == nil && len(node.Content) > 0 && node.Content[0].Kind == yaml.MappingNode {
					return candidate, next
				}
				break
			}
			rest = next
		}
	}
	return raw[:len(raw)-len(body)], body
}

func importTitle(name, raw string) (string, string) {
	header, body := splitHeader(raw)
	for _, h := range link.Headings(body) {
		if h.Level == 1 && h.Text != "" {
			return h.Text, "h1"
		}
	}
	if header != "" {
		var meta struct {
			Title string `yaml:"title"`
		}
		if yaml.Unmarshal([]byte(header), &meta) == nil && strings.TrimSpace(meta.Title) != "" {
			return strings.TrimSpace(meta.Title), "frontmatter"
		}
	}
	return strings.TrimSpace(stem(path.Base(name))), "filename"
}

type directoryTargets struct {
	files   map[string]ImportedPage
	titles  map[string]string
	aliases map[string]string
}

func newDirectoryTargets() *directoryTargets {
	return &directoryTargets{map[string]ImportedPage{}, map[string]string{}, map[string]string{}}
}

func (d *directoryTargets) add(page ImportedPage) error {
	if other, exists := d.titles[page.Title]; exists {
		return fmt.Errorf("duplicate title %q in %s and %s; choose distinct H1 headings", page.Title, other, page.Source)
	}
	d.titles[page.Title] = page.Source
	d.files[page.Source] = page
	base := path.Base(page.Source)
	for _, key := range []string{page.Title, base, stem(base)} {
		if other, exists := d.aliases[key]; exists && other != page.Source {
			d.aliases[key] = "" // A bare key must identify exactly one source.
		} else {
			d.aliases[key] = page.Source
		}
	}
	return nil
}

func (d *directoryTargets) wiki(source, key string) (ImportedPage, error) {
	if strings.HasPrefix(key, "/") || strings.ContainsAny(key, "\\:") {
		return ImportedPage{}, nil
	}
	if strings.Contains(key, "/") {
		// Paths are relative to the source. An explicit ./ or ../ disambiguates
		// a filename that would also name another page by title.
		name := path.Join(path.Dir(source), key)
		if !strings.EqualFold(path.Ext(name), ".md") {
			name += ".md"
		}
		if title, ok := d.titles[key]; ok && !strings.HasPrefix(key, "./") && !strings.HasPrefix(key, "../") {
			if _, found := d.files[name]; found && title != name {
				return ImportedPage{}, fmt.Errorf("ambiguous wiki link %q; use an explicit relative path", key)
			}
			return d.files[title], nil
		}
		return d.files[name], nil
	}
	name, exists := d.aliases[key]
	if exists && name == "" {
		return ImportedPage{}, fmt.Errorf("ambiguous wiki link %q; use an explicit relative path such as ./guide.md", key)
	}
	return d.files[name], nil
}

func (d *directoryTargets) rewrite(r *DirectoryReport, source, raw string) (string, error) {
	header, body := splitHeader(raw)
	offset := strings.Count(header, "\n")
	lines := strings.Split(body, "\n")
	type edit struct {
		from, to int
		text     string
	}
	edits := map[int][]edit{}
	for _, dest := range link.ParseMarkdown(body) {
		if !strings.EqualFold(path.Ext(dest.Target), ".md") {
			continue
		}
		// Resolve only against enumerated input names. Never open a link target.
		name := path.Join(path.Dir(source), dest.Target)
		target, ok := d.files[name]
		if !ok {
			r.Skipped = append(r.Skipped, SkippedLink{source, offset + dest.Line + 1, dest.Target, "outside the imported files"})
			continue
		}
		edits[dest.Line] = append(edits[dest.Line], edit{dest.Start, dest.End, path.Base(target.Path)})
	}
	refs := link.Refs(body)
	if len(refs) > 0 {
		prose := proseOffsets(body)
		start, line := 0, 0
		for _, ref := range refs {
			for line < ref.Line {
				start += len(lines[line]) + 1
				line++
			}
			if !prose[start+ref.OpenByte] {
				continue
			}
			target, err := d.wiki(source, ref.Text)
			if err != nil {
				return "", fmt.Errorf("%s:%d: %w", source, offset+line+1, err)
			}
			updated, reason := "", "no unique local target"
			if target.ID > 0 {
				updated, reason = replacement(lines[line][ref.StartByte:ref.EndByte], ref, link.IDKey(target.ID))
			}
			if reason != "" {
				r.Skipped = append(r.Skipped, SkippedLink{source, offset + line + 1, ref.Text, reason})
				continue
			}
			edits[line] = append(edits[line], edit{ref.StartByte, ref.EndByte, updated})
		}
	}
	for i, before := range lines {
		row := edits[i]
		if len(row) == 0 {
			continue
		}
		slices.SortFunc(row, func(a, b edit) int { return cmp.Compare(a.from, b.from) })
		var out strings.Builder
		from := 0
		for _, e := range row {
			if e.from < from {
				return "", fmt.Errorf("%s:%d: overlapping links", source, offset+i+1)
			}
			out.WriteString(before[from:e.from])
			out.WriteString(e.text)
			from = e.to
		}
		out.WriteString(before[from:])
		lines[i] = out.String()
		r.Rewritten += len(row)
		r.Diff = append(r.Diff, LineChange{source, offset + i + 1, before, lines[i]})
	}
	return header + strings.Join(lines, "\n"), nil
}
