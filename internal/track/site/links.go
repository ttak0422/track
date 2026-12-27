package site

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
)

// graphEdges annotates only existing in-set edges. A line belongs to the published
// source, after dashboard expansion and link rewriting, just like a search hit.
// Keep paths and lookup keys out of graph.json and scan each source only once.
func graphEdges(edges []edge, docs map[int64]doc, keys map[string]doc, bodies map[int64]string) []jsonGraphEdge {
	out := make([]jsonGraphEdge, len(edges))
	sources := make(map[int64]bool)
	paths := make(map[string]int64)
	lookup := make(map[edge]*jsonGraphEdge, len(edges))
	for i, e := range edges {
		out[i].SourceID = slugOf(docPtr(docs, e.src))
		out[i].TargetID = slugOf(docPtr(docs, e.dst))
		lookup[e] = &out[i]
		sources[e.src] = true
		paths[docs[e.dst].path] = e.dst
	}
	for src := range sources {
		add := func(dst int64, line int) {
			if e := lookup[edge{src, dst}]; e != nil {
				e.SourceLines = append(e.SourceLines, line+1)
			}
		}
		for _, ref := range link.Refs(bodies[src]) {
			add(keys[ref.Text].id, ref.Line)
		}
		dir := filepath.Dir(docs[src].path)
		for _, ref := range link.ParseMarkdown(bodies[src]) {
			add(paths[filepath.Join(dir, ref.Target)], ref.Line)
		}
	}
	// Wiki links and Markdown links can share a line and are scanned separately.
	for i := range out {
		slices.Sort(out[i].SourceLines)
		out[i].SourceLines = slices.Compact(out[i].SourceLines)
	}
	return out
}

// Published targets use the same opaque identity as published routes, not the
// source vault's numeric IDs. Unpublished targets stay unresolved, but opaque.
func publishedLinkKey(key, format, self string) string {
	if format != link.IDFormat {
		return key
	}
	prefix, local := "", key
	if before, after, ok := strings.Cut(key, ":"); ok && before != "id" {
		prefix, local = before+":", after
		if before == self {
			prefix = ""
		}
	}
	id, explicit := link.ExplicitID(local, format)
	if !explicit {
		return key
	}
	if id <= 0 {
		// An invalid source ID must never gain a destination just because it
		// happens to spell one of the published, nonnumeric aliases.
		return prefix + "id:" + publishSlug("unresolved-link:"+local)
	}
	return prefix + "id:" + PublishID(id)
}

func publishBodyLinks(body, format, self string) string {
	if format != link.IDFormat {
		return body
	}
	lines := strings.Split(body, "\n")
	refs := link.Refs(body)
	// Rewrite original spans once, right to left. A source key may happen to
	// spell another link's published alias, so sequential global replacements
	// could turn that invalid source reference into a valid link (or vice versa).
	for i := len(refs) - 1; i >= 0; i-- {
		ref := refs[i]
		key := publishedLinkKey(ref.Text, format, self)
		if key == ref.Text {
			continue
		}
		line := lines[ref.Line]
		start := ref.StartByte + strings.Index(line[ref.StartByte:ref.EndByte], ref.Text)
		lines[ref.Line] = line[:start] + key + line[start+len(ref.Text):]
	}
	return strings.Join(lines, "\n")
}
