package site

import (
	"bytes"
	"html"
	"os"
	"path/filepath"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Use the already published bodies and keys. Raw HTML is disabled by default.
func writeStaticPages(out string, routes []pageRoute, site jsonSite, names *assetNamer, bodies map[int64]string, keys map[string]doc) error {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	for _, page := range routes {
		prefix := ""
		if page.route != "/" {
			prefix = "../../"
		}
		d := page.doc
		source := []byte(staticLinks(bodies[d.id], keys, prefix))
		tree := md.Parser().Parse(text.NewReader(source))
		err := ast.Walk(tree, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				switch n := node.(type) {
				case *ast.Image:
					n.Destination = staticPath(n.Destination, prefix, site.AppsBaseURL)
				case *ast.Link:
					n.Destination = staticPath(n.Destination, prefix, site.AppsBaseURL)
				}
			}
			return ast.WalkContinue, nil
		})
		if err != nil {
			return err
		}
		var b bytes.Buffer
		b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`)
		b.WriteString(pageHead(site, d, page.route, names))
		if site.Icon != "" {
			b.WriteString(`<link rel="icon" href="` + prefix + html.EscapeString(site.Icon) + `">`)
		}
		b.WriteString(`<style>:root{color-scheme:light dark}body{max-width:52rem;padding:2rem 5%;margin:auto;font:1rem/1.65 system-ui;overflow-wrap:anywhere}pre,table{display:block;overflow:auto}pre,td,th{padding:.6em;background:#8881}img{max-width:100%}a{color:light-dark(#145799,#8acbff)}</style></head><body><nav><a href="` + prefix + `index.html">` + html.EscapeString(siteName(site)) + `</a></nav><main>`)
		if err := md.Renderer().Render(&b, source, tree); err != nil {
			return err
		}
		b.WriteString("</main></body></html>")
		path := filepath.Join(out, page.output)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, b.Bytes(), 0644); err != nil {
			return err
		}
	}
	return nil
}

func staticPath(dest []byte, prefix, appsBase string) []byte {
	path := strings.TrimPrefix(string(dest), "../")
	if app := strings.TrimPrefix(path, "/"); strings.HasPrefix(app, "apps/") {
		if appsBase != "" {
			return []byte(appsBase + "/" + app)
		}
		return []byte(prefix + app)
	}
	if strings.HasPrefix(path, "assets/") {
		return []byte(prefix + path)
	}
	return dest
}

func staticLinks(body string, keys map[string]doc, prefix string) string {
	lines := strings.Split(body, "\n")
	refs := link.Refs(body)
	for i := len(refs) - 1; i >= 0; i-- {
		r := refs[i]
		target, ok := keys[r.Text]
		if !ok {
			continue
		}
		dest := prefix + "notes/" + slugOf(&target) + "/index.html"
		if r.Heading != "" {
			dest += "#" + string(parser.NewContext().IDs().Generate([]byte(r.Heading), ast.KindHeading))
		}
		line := lines[r.Line]
		lines[r.Line] = line[:r.OpenByte] + "[" + r.Display + "](" + dest + ")" + line[r.CloseByte:]
	}
	return strings.Join(lines, "\n")
}
