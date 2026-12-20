package note

import (
	"regexp"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
)

// inlineTagRe matches a hierarchical #tag in prose: "#proj/track", "#golang". The first segment
// must start with a letter or underscore, so a Markdown ATX heading ("# Heading", "## Foo") and a
// bare number ("#2026") are never tags; later segments accept the same loose [A-Za-z0-9_-] charset
// the sidecar already stores. The '#' must not be preceded by a word character or another '#', so
// "foo#bar" and "c#sharp" are not tags (RE2 has no lookbehind, so the boundary is a consumed
// non-capturing group; submatch 1 is the tag). A trailing separator ("#a/") drops the empty segment. Hex colors like
// "#ff0000" in prose are picked up the way Obsidian does — prose about colors usually quotes them
// in code.
var inlineTagRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_#])#([A-Za-z_][A-Za-z0-9_-]*(?:/[A-Za-z0-9_-]+)*)`)

// InlineTag identifies a prose tag. The zero-based UTF-8 byte range includes
// the leading '#' and excludes EndByte. Name omits the marker.
type InlineTag struct {
	Name                     string
	Line, StartByte, EndByte int
}

// ValidInlineTag reports whether an arbitrary metadata tag can be written inline.
func ValidInlineTag(name string) bool {
	m := inlineTagRe.FindStringSubmatch("#" + name)
	return m != nil && m[1] == name
}

// ScanInlineTags visits each occurrence in source order, including repeats.
func ScanInlineTags(body string, visit func(InlineTag)) {
	ScanProse(body, func(line string, num int) {
		if !strings.Contains(line, "#") {
			return
		}
		// Link fragments and labels belong to the enclosing link. Each
		// scanner visits the line in source order, so skip past links once.
		var wiki []link.Ref
		var paths []link.MarkdownLink
		if strings.Contains(line, "[") {
			wiki, paths = link.Refs(line), link.ParseMarkdown(line)
		}
		for _, m := range inlineTagRe.FindAllStringSubmatchIndex(line, -1) {
			start := m[2] - 1
			for len(wiki) > 0 && wiki[0].CloseByte <= start {
				wiki = wiki[1:]
			}
			for len(paths) > 0 && paths[0].Close <= start {
				paths = paths[1:]
			}
			if (len(wiki) > 0 && wiki[0].OpenByte <= start) ||
				(len(paths) > 0 && paths[0].Open <= start) ||
				(strings.Contains(line, "`") && link.InlineCodeSpanAt(line, start)) {
				continue
			}
			visit(InlineTag{Name: line[m[2]:m[3]], Line: num - 1, StartByte: start, EndByte: m[3]})
		}
	})
}

// InlineTags scans a note body for hierarchical #tags outside fenced code blocks and inline code
// spans, returning them in first-seen order with duplicates dropped. It is the body half of
// CollectTags, mirroring how InlineFields is the body half of CollectProps: the same ScanProse
// fence walk gates every scan.
func InlineTags(body string) []string {
	var out []string
	seen := map[string]bool{}
	ScanInlineTags(body, func(tag InlineTag) {
		if !seen[tag.Name] {
			seen[tag.Name] = true
			out = append(out, tag.Name)
		}
	})
	return out
}

// CollectTags returns every tag of a note — sidecar tags first, then inline #tags in body order —
// deduplicated with sidecar precedence for indexing and search.
func CollectTags(meta Metadata, body string) []string {
	tags := make([]string, 0, len(meta.Tags)+8)
	tags = append(tags, meta.Tags...)
	tags = append(tags, InlineTags(body)...)
	return DedupTags(tags)
}
