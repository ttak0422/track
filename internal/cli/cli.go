// Package cli is the command router for the track binary.
// It is a thin layer over the engine packages (config, note, store, index): it parses arguments, calls engine functions, and prints JSON.
// A future LSP server reuses the same engine packages directly rather than shelling out to these commands.
package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/store"
)

const Version = "0.1.0"

// Run dispatches a subcommand and returns a process exit code.
func Run(args []string) int {
	if len(args) > 0 && args[0] == "__backup" {
		return cmdBackupWorker(args[1:])
	}
	// Backup loads its configuration in a worker. MCP reserves stdout for
	// the protocol, including when vault selection fails at startup.
	switch cmd, rest := commandWithVaultFlag(args); cmd {
	case "backup":
		return cmdBackup(rest)
	case "mcp":
		return cmdMCP(rest)
	}
	args, ok := applyVaultFlag(args)
	if !ok {
		return 1
	}
	// Reject unsupported paths before the editor resolver can open or echo them.
	if len(args) > 0 && args[0] == "dump" {
		return cmdDump(args[1:])
	}
	var editorErr error
	args, editorErr = canonicalEditorArgs(args)
	if editorErr != nil {
		return fail("%v", editorErr)
	}
	applyPathVault(args)
	if len(args) == 0 {
		usage()
		return 1
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "version", "--version", "-v":
		fmt.Printf("track %s\n", Version)
		return 0
	case "skills":
		return cmdSkills(rest)
	case "migrate-v1":
		return cmdMigrateV1(rest)
	case "migrate-links":
		return cmdMigrateLinks(rest)
	case "init":
		return cmdInit(rest)
	case "reindex":
		return cmdReindex(rest)
	case "doctor":
		return cmdDoctor(rest)
	case "refresh-all":
		return cmdRefreshAll(rest)
	case "fmt":
		return cmdFmt(rest)
	case "new":
		return cmdNew(rest)
	case "editor-path":
		return cmdEditorPath(rest)
	case "editor-view":
		return cmdEditorView(rest)
	case "open":
		return cmdOpen(rest)
	case "journal":
		return cmdJournal(rest)
	case "append":
		return cmdAppend(rest)
	case "capture":
		return cmdCapture(rest)
	case "refile":
		return cmdRefile(rest)
	case "archive":
		return cmdArchive(rest)
	case "update":
		return cmdUpdate(rest)
	case "comment":
		return cmdComment(rest)
	case "meta":
		return cmdMeta(rest)
	case "cite":
		return cmdCite(rest)
	case "source":
		return cmdSource(rest)
	case "asset":
		return cmdAsset(rest)
	case "rename":
		return cmdRename(rest)
	case "mv":
		return cmdMv(rest)
	case "rm":
		return cmdRm(rest)
	case "keywords":
		return cmdKeywords(rest)
	case "resolve":
		return cmdResolve(rest)
	case "search":
		return cmdSearch(rest)
	case "notes":
		return cmdNotes(rest)
	case "backlinks":
		return cmdBacklinks(rest)
	case "nav":
		return cmdNav(rest)
	case "agenda":
		return cmdAgenda(rest)
	case "graph":
		return cmdGraph(rest)
	case "vault":
		return cmdVault(rest)
	case "template":
		return cmdTemplate(rest)
	case "export":
		return cmdExport(rest)
	case "import-dir":
		return cmdImportDir(rest)
	case "web":
		return cmdWeb(rest)
	case "export-site":
		return cmdExportSite(rest)
	case "render":
		return cmdRender(rest)
	case "metrics":
		return cmdMetrics(rest)
	default:
		fmt.Fprintf(os.Stderr, "track: unknown command %q\n", cmd)
		usage()
		return 1
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `track - note tool

Notes carry content through these commands; titles are link keywords. Write [[Title]] in a body to
link notes. --body is read from stdin when omitted and stdin is piped. Creating or appending indexes
the note immediately, so reindex is for bulk repair.

Every command accepts a global --vault NAME flag selecting a named vault from the machine config's
vaults: registry (a name -> path map) for this invocation; without it the default vault is used.
An unknown name is an error, never a new vault. --vault is also the only thing that narrows search,
reindex, doctor and refresh-all back to one vault: with a registry they cover every registered vault,
and TRACK_VAULT does not scope them.

Usage:
  track editor-path --path P [--check]  resolve a readable editor path; --check never creates aliases (JSON)
  track editor-view [--path FILE ...]   build all or selected aliases under TRACK_EDITOR_VIEW (JSON)
  track vault list                      list registered vaults, marking the active one (JSON)
  track vault current                   print the active vault's name (empty when unregistered) and path (JSON)
  track vault which <name>              resolve a registered vault name to its path (JSON)
  track skills [--out NEW_DIRECTORY]   list bundled agent skills or export them without opening a vault (JSON)
  track mcp [--vault NAME]             serve five read-only MCP tools for one vault over stdio
  track migrate-v1 [--records ID,ID] [--out NEW_DIRECTORY]   verify a copy or preview migration without writing
  track migrate-links [--apply TOKEN]   preview title links as id-v1 links or apply a reviewed preview
  track new --title <t> [--kind page|record] [--id <id>] [--template <s>] [--body <s>] [--tag <s>] [--parent-path P]
                                        create a note (fails if the title exists); --body is saved
                                        verbatim, and --parent-path fills a template's {{ parent }}
                                        with that note's title
  track open --title <t> [--template <s>] [--body <s>] [--tag <s>] [--parent-path P]
                                        open the note with this title, creating it if absent. --body
                                        and --tag apply only on creation: passing either when the note
                                        already exists is an error naming track append. --template is
                                        the exception and is ignored on an existing note
  track append (--id N | --title S | --path P) [--body <s>] [--tag <s>]
                                        append body text and/or merge tags into an existing note
  track capture [--target "<note>#<heading>"] [--template <s>] [--body <s>]
                                        append a (templated) entry under a heading; --target defaults
                                        to the configured capture inbox (created on first use) (JSON)
  track refile --from "<note>#<heading>" --to "<note>#<heading>" [--line N]
                                        move a heading subtree (or, with --line, one list item) to
                                        another anchor; text moves verbatim and both ends reindex (JSON)
  track archive "<note>#<heading>"      move a subtree into the archive note (per-year by default),
                                        stamping a [[link]] back to the source and the date (JSON)
  track update (--id N | --title S | --path P) [--body <s>] [--tag <s>] [--clear-tags]
                                        replace body text and/or update tags on an existing note
  track comment list|add|reply|resolve|reopen|reattach (--id N | --path P) [--expect N] [--thread ID] [--body TEXT] [--start N --end N] [--operation ID]
  track meta (--id N | --title S | --path P) [--description S] [--image assets/F] [--icon S]
             [--set key=value ...] [--unset key ...] [--edit (FILE|-)]
                                        print a note's metadata (incl. its editable YAML document
                                        under "doc"), or set it: description (og:description), cover
                                        image (og:image; an existing vault asset), the per-note icon,
                                        and typed properties (--set/--unset; comma-separated value
                                        makes a list). "up" is the conventional property that files a
                                        note under a parent, and only a [[link]] value counts.
                                        An empty description/image clears the field. --edit applies a
                                        full document (title/tags/description/image/props) from a file
                                        or stdin, validated as a whole before anything is written; a
                                        changed title renames the note, backlinks included (JSON)
  track cite --id N [--version SHA256] [--heading S | --block S | --page N | --start-line N --end-line N]
                                        return exact evidence and its resolved position (JSON)
  track source save --id N --source URI --format MIME --at RFC3339 [--original FILE]
                                        freeze a source note and optional original file (JSON)
  track source save --id N --input N:VERSION --method S --settings S --format MIME --at RFC3339 [--run S]
                                        freeze a derived note with pinned inputs; retries reuse its version (JSON)
  track source list --id N              list saved evidence versions (JSON)
  track asset import <file>             copy a file into the vault's assets/ dir; prints Markdown ref and metadata vault_ref (JSON)
  track asset dir [--ensure]            print (and optionally create) the vault's assets directory (JSON)
  track rename (--id N | --title S | --path P) --to S
                                        rename a note's title and rewrite its backlinks (JSON)
  track mv (--id N | --title S | --path P) --to VAULT [--unlink | --qualify]
                                        move a note into a registered vault without leaving dead links (JSON)
  track rm (--id N | --title S | --path P)
                                        soft-delete a note: move it and its sidecar into .track/trash (JSON)
  track journal [--offset <n>] [--template <s>] [--body <s>]
                                        open/create a daily note
  track init                            create the vault directory skeleton; the only command that
                                        ever creates a vault, so a typo elsewhere cannot (idempotent, JSON)
  track reindex [--full] [--prune-missing] rebuild accessible files; optionally confirm missing entries
  track doctor [--fix]                  report vault/sidecar divergence without changing files; finding
                                        issues is not a failure, so branch on .ok rather than the exit
                                        code (JSON). --fix repairs by auto-numbered restore and then
                                        reindexes: titles and tags of a missing sidecar are gone, renumbered
                                        duplicates keep no backlinks, and it demands an explicit --vault
  track refresh-all                     run the maintenance pipeline in one idempotent pass (full reindex +
                                        read-only doctor report); suitable for cron/launchd (JSON)
  track fmt [--check] (<path>... | --all)
                                         canonically format Markdown files (rewrites in place); --all
                                         covers every note, journal, and sidecar metadata file in the
                                         vault, normalizing heading markers (no closing "#"), blank
                                         lines, trailing whitespace, list bullets, and sidecar key
                                         order. --check writes nothing and exits non-zero when a
                                         file would change. Never touches fenced code (JSON)
  track keywords                        dump the auto-link dictionary (JSON)
  track resolve (--term <s> | <s>)      resolve a keyword to a note (JSON)
  track search --refresh-only           refresh search indexes without running a query
  track search --query <s> [--scope all|title|body|path] [--kind page|record|journal] [--limit N] [--cached]
                                        Omit --kind to search all document kinds.
                                        --cached reads the last published index without refreshing it.
                                        Space-separated terms are ANDed and an uppercase
                                        OR splits alternatives; matching is case-insensitive substring.
                                        #tag filters tags on the title path only — under --scope body a
                                        #tag term is hunted as literal body text. With a vaults: registry
                                        and no --vault this crosses every registered vault (JSON)
  track notes [--sort updated|created | --id N,...] [--untagged] [--limit N]
                                        list pages and records, newest update first by default.
                                        --id looks up notes and journals in input order (JSON)
  track backlinks (--id N | --path P)   list backlinks (JSON)
  track nav (--id N | --path P)         print hierarchy navigation from the "up" property (up:: [[Parent]]
                                        in the body, or an up sidecar prop holding a [[link]]): the
                                        ancestor trail, root first, and the notes whose up points here.
                                        Takes no --title, and does not self-heal a stale index (JSON)
  track agenda [--date YYYY-MM-DD] [--mode activity]
                                        list notes created or updated on the day (JSON)
  track graph (--id N | --path P)       show a local link graph (JSON)
  track template new --name <s> [--id N]
                                        create a template (JSON)
  track template open --name <s>         open or create a template (JSON)
  track template list                    list templates (JSON)
  track backup --out F.tar.gz [--vault NAME | --all-vaults] [--overwrite] [--timeout 5m]
                                        write canonical vault files with checksums, outside the vault (JSON)
  track export (--id N | --title S | --path P) [--out F] [--frontmatter]
                                        write a note out as Markdown (stdout, or JSON path with --out)
  track export (--all | --tag TAG | --query TEXT [--scope S] | --id N --id M ...)
                                        [--include-journals] [--frontmatter] --out NEW_DIR
                                        write a linked Markdown selection from this vault (JSON)
  track import-dir --src DIR --out NEW_DIR [--apply TOKEN]
                                        preview Markdown as a new v1 vault, or apply that preview (JSON)
  track web [--addr 127.0.0.1:8765] [--root N] [--frontend DIR]
                                        browse this vault locally, read only (Ctrl-C to stop)
  track export-site [--all | --id N ...] [--root N] [--calendar] [--share]
                                        [--base-url URL] [--app NAME ...] [--apps-base-url URL]
                                        [--reject-confidential] [--frontend <dist>] --out <dir>
                                        publish static HTML; --root defaults to web.home (JSON)
                                        --reject-confidential checks selected flags including the root,
                                        requires a new output directory and does not inspect content
  track render --spec <spec.json> --out <file> [--renderer echarts]
                                        render a View Spec chart, or a composed article (a spec with
                                        "blocks"), to an HTML file (JSON path);
                                        run "track render --help" for the View Spec notation
  track metrics scrape|derive|dashboard|alert [...]
                                        Grafana-style monitoring on adopted specs (ADR 0076);
                                        run "track metrics" for subcommand usage
  track dump [runtime] [vault] [cache]  select read-only diagnostics without paths or note data (JSON)
  track version                         print the version

Examples:
  cat article.md | track new --title "記事"
                                        save stdin verbatim; leading # headings are allowed
  printf '本文 [[他ノート]]\n' | track open --title "メモ"
                                        create if absent, otherwise open existing note
  track search --query '#zettel'         filter search by #tag
  track export --id 1781314534000        write a note as Markdown to stdout
  track rename --title "旧題" --to "新題"
                                        rename title and rewrite backlinks
`)
}

// emit prints v as a single line of compact JSON to stdout.
func emit(v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		return fail("marshal: %v", err)
	}
	fmt.Println(string(b))
	return 0
}

// fail prints {"error":...} to stdout and returns exit code 1, so the Lua side can branch on decoded.error uniformly.
func fail(format string, args ...any) int {
	msg := fmt.Sprintf(format, args...)
	b, _ := json.Marshal(map[string]string{"error": msg})
	fmt.Println(string(b))
	return 1
}

// open loads config and opens the index store.
func open() (*config.Config, *store.Store, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	// No vault is ever created implicitly: a missing directory is refused here rather than scaffolded,
	// because the downstream writers (createTitledNote, the sidecar writer, the journal) all MkdirAll
	// their own parents and would happily populate a typo'd or unmounted path. `track init` is the one
	// command that creates a vault.
	if err := requireVaultDir(cfg); err != nil {
		return nil, nil, err
	}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, nil, err
	}
	// A schema-versioned cache starts empty after an upgrade. Populate it before
	// resolution or uniqueness checks can mistake existing notes for new titles.
	if _, err := index.New(cfg, s).EnsureInitialized(); err != nil {
		s.Close()
		return nil, nil, fmt.Errorf("initialize index: %w", err)
	}
	return cfg, s, nil
}

// emitRead adds freshness information only when the result is partial.
func emitRead(s *store.Store, result map[string]any) int {
	state, err := s.ReadState()
	if err != nil {
		return fail("read state: %v", err)
	}
	if state.Partial {
		result["read_state"] = state
	}
	return emit(result)
}
