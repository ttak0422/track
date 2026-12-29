package cli

import (
	"flag"
	"strings"
	"time"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/search"
	"github.com/ttak0422/track/internal/track/store"
	"github.com/ttak0422/track/internal/track/vaultref"
)

func cmdKeywords(args []string) int {
	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	kws, err := s.Keywords()
	if err != nil {
		return fail("keywords: %v", err)
	}
	if kws == nil {
		kws = []store.Keyword{}
	}
	for i := range kws {
		kws[i].Path = cfg.PathForKind(kws[i].FileKind, kws[i].NoteID)
	}
	return emitRead(s, map[string]any{"keywords": kws})
}

func cmdResolve(args []string) int {
	fs := flag.NewFlagSet("resolve", flag.ContinueOnError)
	term := fs.String("term", "", "keyword to resolve (or pass it as the first argument). The match is exact and\ncase-sensitive on the title - no substring, no ranking - which is what makes\nthis, and not search, the way to confirm a title before linking to it.\n\"<vault>:Title\" resolves in a registered vault and adds \"vault\" to the reply")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	keyword := strings.TrimSpace(*term)
	if keyword == "" && fs.NArg() > 0 {
		keyword = strings.TrimSpace(fs.Arg(0))
	}
	if keyword == "" {
		return fail("--term (or a keyword argument) is required")
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	// A "vault:title" keyword whose prefix is another registered vault's name resolves in that vault.
	// The active vault's own name is not a qualifier (it is in its own registry, ADR 0051): fold it
	// away so "self:Title" resolves locally, exactly like the plain title it names.
	r := vaultref.New(cfg)
	defer r.Close()
	if _, title, ok := link.SplitVaultRef(keyword, func(name string) bool { return name == r.SelfName() }); ok {
		keyword = title
	}
	if vault, title, ok := link.SplitVaultRef(keyword, r.IsVault); ok {
		resolved, found, err := r.Resolve(vault, title)
		if err != nil {
			return fail("resolve %s:%s: %v", vault, title, err)
		}
		if !found {
			return emitRead(s, map[string]any{"found": false, "vault": vault})
		}
		return emitRead(s, map[string]any{"found": true, "vault": vault, "note_id": resolved.NoteID, "path": resolved.Path})
	}

	ref, found, err := s.ResolveTerm(keyword)
	if err != nil {
		return fail("resolve: %v", err)
	}
	if !found {
		return emitRead(s, map[string]any{"found": false})
	}
	return emitRead(s, map[string]any{"found": true, "note_id": ref.NoteID, "path": cfg.PathForKind(ref.FileKind, ref.NoteID)})
}

type searchRequest struct {
	query       store.SearchQuery
	limit       int
	scope       store.SearchScope
	cached      bool
	refreshOnly bool
}

func (r searchRequest) response(page search.Page, active string, pending bool) map[string]any {
	if r.refreshOnly {
		out := map[string]any{"refreshed": true}
		if active != "" {
			out["active_vault"] = active
		}
		return out
	}
	if page.Results == nil {
		page.Results = []store.SearchResult{}
	}
	out := map[string]any{"results": page.Results}
	if page.Truncated {
		out["truncated"] = true
	}
	if r.cached {
		out["cached"] = true
	}
	if pending {
		out["cache_pending"] = true
	}
	return out
}

func (r searchRequest) config(path string) (*config.Config, error) {
	if r.cached {
		return config.LoadForInspection(path)
	}
	if path == "" {
		return config.Load()
	}
	return config.LoadAt(path)
}

func (r searchRequest) open(cfg *config.Config) (*store.Store, error) {
	if err := requireVaultDir(cfg); err != nil {
		return nil, err
	}
	if r.cached {
		return store.OpenSearchSnapshot(cfg.DBPath, cfg.LinkFormat)
	}
	s, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	ix := index.New(cfg, s)
	// A bounded cold start can publish a partial index. Let the usual freshness
	// check reconcile newly discovered files before the first search.
	if _, err = ix.EnsureInitialized(); err == nil {
		_, err = ix.RefreshIfStale()
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func cmdSearch(args []string) int {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	query := fs.String("query", "", "search query: space-separated terms are ANDed, an uppercase OR splits\nalternatives ('a b OR c' is (a AND b) OR c), and a lowercase and/or is an\nordinary term. There is no negation, no quoted phrase and no field: prefix.\nMatching is case-insensitive substring, so a short term over-matches -\nlengthen it rather than quoting. '#tag' filters tags (hierarchically: #a\nmatches a/b, never ab) on the title path only")
	limit := fs.Int("limit", search.DefaultLimit, "max results, shared by title, body and path hits under --scope all.\nIf more matches exist, the response includes truncated=true.\nRaise --limit or narrow --scope to see more results.")
	scope := fs.String("scope", string(store.SearchAll), "search scope: all, title, body, path. 'all' is the title hits, ranked, then the\nbody hits, ranked separately - one list, two scales - and last the note whose\nfile the query names, if it named one. 'path' asks only that: a whole note id,\nwith or without a directory and a .md suffix. A '#tag' term is a tag filter only\non the title path; under 'body' it is hunted as literal body text, and tags live\nin sidecars, so it matches nothing")
	kind := fs.String("kind", "", "restrict matches to page (including legacy notes), record or journal. The default searches all three.")
	cached := fs.Bool("cached", false, "query the last published index without refreshing it (interactive searches only)")
	refreshOnly := fs.Bool("refresh-only", false, "check for external changes and publish the index without running a query")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	if *refreshOnly && (*cached || *query != "") {
		return fail("--refresh-only cannot be combined with --query or --cached")
	}
	if !*refreshOnly && *query == "" {
		return fail("--query is required")
	}
	switch *kind {
	case "", config.PageDirName, config.RecordDirName, config.KindJournal:
	default:
		return fail("search: unknown document kind %q", *kind)
	}
	req := searchRequest{
		query: store.SearchQuery{Text: *query, Kind: *kind},
		limit: *limit, scope: store.SearchScope(*scope),
		cached: *cached, refreshOnly: *refreshOnly,
	}
	switch req.scope {
	case store.SearchTitle, store.SearchBody, store.SearchPath, store.SearchAll:
	default:
		return fail("search: unknown search scope %q", *scope)
	}
	vaults, err := config.Vaults()
	if err != nil {
		return fail("%v", err)
	}
	cfg, err := req.config("")
	if err != nil {
		return fail("%v", err)
	}
	active := activeVaultName(cfg, vaults)
	if selectedVault == "" && len(vaults) > 0 {
		out, err := req.federated(registryTargets(cfg, vaults), cfg, active)
		if err != nil {
			return fail("search: %v", err)
		}
		return emit(out)
	}
	s, err := req.open(cfg)
	if err != nil {
		return fail("open search index: %v", err)
	}
	if s == nil {
		return emit(req.response(search.Page{}, active, true))
	}
	defer s.Close()
	var page search.Page
	if !req.refreshOnly {
		page, err = search.Scoped(cfg, s, req.query, req.limit, req.scope)
		if err != nil {
			return fail("search: %v", err)
		}
	}
	return emitRead(s, req.response(page, active, false))
}

// cmdNotes lists pages and records, or resolves an ordered set of document IDs.
func cmdNotes(args []string) int {
	fs := flag.NewFlagSet("notes", flag.ContinueOnError)
	order := fs.String("sort", "updated", "updated (latest edit first) or created (highest note ID first)")
	var ids idsFlag
	fs.Var(&ids, "id", "look up notes and journals in the given order (repeatable, comma-separated, excludes --sort)")
	untagged := fs.Bool("untagged", false, "only notes that carry no tags")
	limit := fs.Int("limit", 0, "max results (0 = no limit)")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	if *order != "updated" && *order != "created" {
		return fail("notes: --sort must be updated or created")
	}
	if flagWasSet(fs, "id") {
		if len(ids) == 0 {
			return fail("notes: --id needs at least one ID")
		}
		if flagWasSet(fs, "sort") {
			return fail("notes: --id preserves input order and cannot be combined with --sort")
		}
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	// Self-heal before reading so the listing — and its untagged filter — reflects tags on disk, including
	// ones an editor wrote directly since this process last indexed.
	if _, err := index.New(cfg, s).RefreshIfStale(); err != nil {
		return fail("refresh index: %v", err)
	}

	notes, err := s.ListNotes(store.NoteListOptions{
		ByCreation: *order == "created", IDs: ids, Untagged: *untagged, Limit: *limit,
	})
	if err != nil {
		return fail("notes: %v", err)
	}
	if notes == nil {
		notes = []store.SearchResult{}
	}
	search.AddPaths(cfg, notes)
	return emitRead(s, map[string]any{"notes": notes})
}

func cmdBacklinks(args []string) int {
	fs := flag.NewFlagSet("backlinks", flag.ContinueOnError)
	id := fs.Int64("id", 0, "note id")
	path := fs.String("path", "", "note path (alternative to --id)")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	noteID := *id
	if noteID == 0 {
		if *path == "" {
			return fail("--id or --path is required")
		}
		parsed, err := note.IDFromPath(*path)
		if err != nil {
			return fail("invalid path: %v", err)
		}
		noteID = parsed
	}

	back, err := s.Backlinks(noteID)
	if err != nil {
		return fail("backlinks: %v", err)
	}
	if back == nil {
		back = []store.NoteRef{}
	}
	for i := range back {
		back[i].Path = cfg.PathForKind(back[i].FileKind, back[i].NoteID)
	}
	out := map[string]any{"backlinks": back}

	// With a registry, inbound references may also live in other vaults as [[name:title]] edges.
	// They are keyed by this note's title, and a vault that cannot be consulted is reported —
	// a missing backlink must be distinguishable from a missing vault.
	if len(cfg.Vaults) > 0 {
		meta, found, err := s.ReadMetadata(noteID, cfg.MetadataPath(noteID))
		if err != nil {
			issue := store.FileReadIssue(noteID, cfg.MetadataPath(noteID), cfg.MetadataPath(noteID), err.Error(), true)
			times, dbErr := s.NoteMtimes()
			if dbErr != nil {
				return fail("read state: %v", dbErr)
			}
			issue.BodyMtime = times[noteID]
			if stateErr := s.AddReadIssue(issue); stateErr != nil {
				return fail("read state: %v", stateErr)
			}
		}
		if err == nil && found && meta.Title != "" {
			r := vaultref.New(cfg)
			defer r.Close()
			external, unavailable := r.Inbound(meta.Title)
			if external == nil {
				external = []vaultref.ExternalRef{}
			}
			if unavailable == nil {
				unavailable = []vaultref.Unavailable{}
			}
			out["external"] = external
			out["unavailable"] = unavailable
		}
	}
	return emitRead(s, out)
}

// cmdNav prints a note's hierarchy navigation, built from the "up" relation property: the ancestor
// trail (root first) and the children (notes whose "up" points at this note). This is the same data
// the web note view renders as breadcrumbs.
// navUsage spells out the hierarchy contract: how a parent is written, and the two ways nav quietly
// returns nothing — a parent title that does not match exactly, and an index that has not caught up.
const navUsage = `Usage: track nav (--id N | --path P)

Prints {"trail":[…],"children":[…]} — the "up" ancestors, root first and excluding this note, and
the notes whose "up" points here, newest first. Takes no --title, unlike its sibling read commands.

A parent is written as an inline body line, "up:: [[Parent]]", or as an "up" sidecar prop holding a
[[link]] — a plain string value is not a parent. Prefer the inline form: it is an ordinary wikilink
as well, so the parent gains a backlink and track rename rewrites it. The title must match exactly,
case included; a near miss is stored happily and produces no parent and no error. Several parents
are legal but the trail follows the first.

Unlike search/notes, nav does not self-heal a stale index, so an "up" written by
an editor rather than by track shows up only after the next reindex.
`

func cmdNav(args []string) int {
	fs := flag.NewFlagSet("nav", flag.ContinueOnError)
	id := fs.Int64("id", 0, "note id")
	path := fs.String("path", "", "note path (alternative to --id)")
	if code, ok := parseArgs(fs, args, navUsage); !ok {
		return code
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	noteID := *id
	if noteID == 0 {
		if *path == "" {
			return fail("--id or --path is required")
		}
		parsed, err := note.IDFromPath(*path)
		if err != nil {
			return fail("invalid path: %v", err)
		}
		noteID = parsed
	}

	trail, err := s.Trail(noteID)
	if err != nil {
		return fail("trail: %v", err)
	}
	children, err := s.ChildNotes(noteID)
	if err != nil {
		return fail("children: %v", err)
	}
	if trail == nil {
		trail = []store.NoteRef{}
	}
	if children == nil {
		children = []store.NoteRef{}
	}
	for _, refs := range [][]store.NoteRef{trail, children} {
		for i := range refs {
			refs[i].Path = cfg.PathForKind(refs[i].FileKind, refs[i].NoteID)
		}
	}
	return emitRead(s, map[string]any{"trail": trail, "children": children})
}

func cmdAgenda(args []string) int {
	fs := flag.NewFlagSet("agenda", flag.ContinueOnError)
	date := fs.String("date", "", "calendar day (default: today)")
	mode := fs.String("mode", "activity", "list notes created or updated on the day")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}

	if *mode != "activity" {
		return fail("agenda supports only --mode activity")
	}
	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	// Self-heal before reading so an editor's direct save (recorded into the sidecar by RefreshIfStale)
	// is reflected in today's agenda.
	if _, err := index.New(cfg, s).RefreshIfStale(); err != nil {
		return fail("refresh index: %v", err)
	}

	day := *date
	if day == "" {
		day = time.Now().Format(cfg.DateFormat)
	}

	notes, err := s.NotesOnDay(day)
	if err != nil {
		return fail("agenda: %v", err)
	}
	if notes == nil {
		notes = []store.NoteRef{}
	}
	for i := range notes {
		notes[i].Path = cfg.PathForKind(notes[i].FileKind, notes[i].NoteID)
	}
	return emitRead(s, map[string]any{"date": day, "notes": notes})
}

func cmdGraph(args []string) int {
	fs := flag.NewFlagSet("graph", flag.ContinueOnError)
	id := fs.Int64("id", 0, "note id")
	path := fs.String("path", "", "note path (alternative to --id)")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	noteID := *id
	if noteID == 0 {
		if *path == "" {
			return fail("--id or --path is required")
		}
		parsed, err := note.IDFromPath(*path)
		if err != nil {
			return fail("invalid path: %v", err)
		}
		noteID = parsed
	}

	graph, err := s.LocalGraph(noteID)
	if err != nil {
		return fail("graph: %v", err)
	}
	for i := range graph.Nodes {
		graph.Nodes[i].Path = cfg.PathForKind(graph.Nodes[i].FileKind, graph.Nodes[i].NoteID)
	}
	return emitRead(s, map[string]any{"graph": graph})
}
