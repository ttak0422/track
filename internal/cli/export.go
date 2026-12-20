package cli

import (
	"flag"
	"fmt"
	"os"

	"github.com/ttak0422/track/internal/track/export"
	"github.com/ttak0422/track/internal/track/note"
)

func cmdExport(args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	id := fs.Int64("id", 0, "note id")
	title := fs.String("title", "", "note title (alternative to --id)")
	path := fs.String("path", "", "note path (alternative to --id/--title)")
	out := fs.String("out", "", "write to a file instead of stdout")
	frontmatter := fs.Bool("frontmatter", false, "prepend a YAML metadata block")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	notePath, err := resolveNotePath(cfg, s, *id, *title, *path)
	if err != nil {
		return fail("%v", err)
	}

	n, err := note.ParseFile(notePath, cfg)
	if err != nil {
		return fail("read note: %v", err)
	}

	res, err := export.Export(n, export.NewMarkdownRenderer(), export.Options{
		Frontmatter: *frontmatter,
	})
	if err != nil {
		return fail("export: %v", err)
	}

	if *out != "" {
		if err := os.WriteFile(*out, []byte(res.Markdown), 0o644); err != nil {
			return fail("write %s: %v", *out, err)
		}
		return emit(map[string]any{"path": *out})
	}
	fmt.Print(res.Markdown)
	return 0
}
