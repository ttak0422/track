package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/export"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
)

func cmdExport(args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	var ids idsFlag
	fs.Func("id", "note ID (repeat or comma-separate multiple IDs for a directory)", func(value string) error {
		// An empty list element must never turn an intended directory export
		// into a single-file overwrite.
		for _, part := range strings.Split(value, ",") {
			if strings.TrimSpace(part) == "" {
				return fmt.Errorf("empty ID")
			}
		}
		return ids.Set(value)
	})
	title := fs.String("title", "", "note title (alternative to --id)")
	path := fs.String("path", "", "note path (alternative to --id/--title)")
	all := fs.Bool("all", false, "export every page and record in this vault")
	tag := fs.String("tag", "", "export documents with this exact tag")
	query := fs.String("query", "", "export all search matches in this vault")
	scope := fs.String("scope", "all", "query scope: all, title, body or path")
	journals := fs.Bool("include-journals", false, "include journals with --all, --tag or --query")
	out := fs.String("out", "", "output file for one note, required new directory for a batch")
	frontmatter := fs.Bool("frontmatter", false, "prepend a YAML metadata block")
	if code, ok := parseArgs(fs, args, `Usage:
  track export (--id N | --title S | --path P) [--out FILE] [--frontmatter]
  track export (--all | --tag TAG | --query TEXT [--scope S]) [--include-journals] --out NEW_DIR [--frontmatter]
  track export --id N --id M ... --out NEW_DIR [--frontmatter]`); !ok {
		return code
	}
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if fs.NArg() != 0 {
		return fail("unexpected argument %q", fs.Arg(0))
	}
	*query = strings.TrimSpace(*query)
	*tag = strings.TrimPrefix(strings.TrimSpace(*tag), "#")
	if seen["tag"] && *tag == "" || seen["query"] && *query == "" {
		return fail("--tag and --query cannot be empty")
	}
	if seen["scope"] && !seen["query"] {
		return fail("--scope requires --query")
	}
	if *scope == "" {
		return fail("--scope cannot be empty")
	}
	if *all || seen["tag"] || seen["query"] || len(ids) > 1 {
		if seen["title"] || seen["path"] || *out == "" {
			return fail("batch export requires --out NEW_DIR and cannot use --title or --path")
		}
		cfg, err := config.Load()
		if err != nil {
			return fail("%v", err)
		}
		if err := requireVaultDir(cfg); err != nil {
			return fail("%v", err)
		}
		res, err := export.Batch(cfg, export.Selection{
			All: *all, IDs: ids, Tag: *tag, Query: *query,
			Scope: store.SearchScope(*scope), IncludeJournals: *journals,
		}, *out, export.Options{Frontmatter: *frontmatter})
		if err != nil {
			return fail("export: %v", err)
		}
		return emit(res)
	}
	if *journals {
		return fail("--include-journals requires --all, --tag or --query")
	}
	var id int64
	if len(ids) == 1 {
		id = ids[0]
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	notePath, err := resolveNotePath(cfg, s, id, *title, *path)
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
