package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"github.com/ttak0422/track/internal/track/dataset"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Render both Markdown files and JSON prose with the static reader's GFM
// extension and the default safe renderer (raw HTML disabled).
func articleMarkdown() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(extension.GFM))
}

// MarkdownDocument resolves only complete top-level viewspec fences. Parse the
// entire note before separating prose runs so references can cross figures.
// Nested examples, ordinary code and incomplete fences remain readable code.
func MarkdownDocument(source []byte, dataDir string) (Document, error) {
	md := articleMarkdown()
	root := md.Parser().Parse(text.NewReader(source))
	var doc Document
	var prose bytes.Buffer
	flush := func() {
		if prose.Len() > 0 {
			doc.Items = append(doc.Items, Item{proseHTML: prose.String()})
			prose.Reset()
		}
	}
	var files dataset.Snapshot
	chart := 0
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level == 1 && doc.Title == "" {
			doc.Title = headingText(h, source)
		}
		block, ok := n.(*ast.FencedCodeBlock)
		if !ok || !isChartFence(block, source) {
			if err := md.Renderer().Render(&prose, source, n); err != nil {
				return Document{}, fmt.Errorf("render Markdown: %w", err)
			}
			continue
		}
		flush()
		chart++
		raw := block.Lines().Value(source)
		if !json.Valid(raw) {
			return Document{}, fmt.Errorf("viewspec %d: expected one JSON object", chart)
		}
		res, err := ResolveSpecFromSnapshot(raw, dataDir, &files)
		if err != nil {
			if dataDir == "" {
				return Document{}, fmt.Errorf("viewspec %d (inline data only without --data-dir): %w", chart, err)
			}
			return Document{}, fmt.Errorf("viewspec %d: %w", chart, err)
		}
		if dataDir == "" {
			for _, overlay := range res.Spec.Overlays {
				if overlay.Source != "" {
					return Document{}, fmt.Errorf("viewspec %d: provide --data-dir to read an overlay source", chart)
				}
			}
		}
		doc.Items = append(doc.Items, Item{Chart: &res})
	}
	flush()
	if len(doc.Items) == 0 {
		return Document{}, fmt.Errorf("empty Markdown article")
	}
	return doc, nil
}

// The page title is plain text even if the heading contains emphasis or links.
func headingText(h *ast.Heading, source []byte) string {
	var title strings.Builder
	_ = ast.Walk(h, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch v := n.(type) {
			case *ast.Text:
				title.Write(v.Value(source))
				if v.SoftLineBreak() || v.HardLineBreak() {
					title.WriteByte(' ')
				}
			case *ast.String:
				title.Write(v.Value)
			}
		}
		return ast.WalkContinue, nil
	})
	return html.UnescapeString(title.String())
}

func isChartFence(block *ast.FencedCodeBlock, source []byte) bool {
	if block.Info == nil {
		return false
	}
	fields := strings.Fields(string(block.Info.Segment.Value(source)))
	if len(fields) == 0 || !strings.EqualFold(fields[0], "viewspec") {
		return false
	}
	// Goldmark treats EOF as a valid fence close. A real closing line
	// must follow the last content segment (or the opener for an empty block).
	lines := block.Lines()
	if lines.Len() == 0 {
		return len(bytes.TrimSpace(source[block.Info.Segment.Stop:])) > 0
	}
	return lines.At(lines.Len()-1).Stop < len(source)
}
