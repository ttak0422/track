package cli

import (
	"flag"
	"strconv"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/site"
	"github.com/ttak0422/track/internal/track/store"
)

// cmdExportSite publishes the selected notes as standalone HTML by default.
func cmdExportSite(args []string) int {
	fs := flag.NewFlagSet("export-site", flag.ContinueOnError)
	root := fs.String("root", "", "entry note id for the site landing page (defaults to the vault config's web.home)")
	var ids idsFlag
	fs.Var(&ids, "id", "note id to publish (repeatable, comma-separated)")
	all := fs.Bool("all", false, "publish all non-journal notes plus the root")
	rejectConfidential := fs.Bool("reject-confidential", false, "stop on a CONFIDENTIAL flag in the selection, including the root (flags only, requires a new output directory)")
	frontend := fs.String("frontend", "", "optional Web reader build for an interactive static site")
	out := fs.String("out", "", "output directory")
	calendar := fs.Bool("calendar", false, "include the calendar view and per-day pages")
	baseURL := fs.String("base-url", "", "absolute site origin (https://example.com/site) for og:image/og:url, sitemap.xml, and robots.txt; omitted, those files are skipped")
	var apps appsFlag
	fs.Var(&apps, "app", "vault app name to publish (repeatable, comma-separated; default none)")
	appsBaseURL := fs.String("apps-base-url", "", "absolute URL prefix before /apps/<name>/ for apps hosted separately")
	share := fs.Bool("share", false, "include X and copy-link actions below static notes; requires --base-url")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	if *out == "" {
		return fail("--out <dir> is required")
	}
	if *frontend == "" && (*calendar || *share) {
		return fail("--calendar and --share require an external --frontend")
	}
	if *share && strings.TrimSpace(*baseURL) == "" {
		return fail("--share requires --base-url so the published note URL is absolute")
	}

	var rootID int64
	if *root != "" {
		id, err := strconv.ParseInt(*root, 10, 64)
		if err != nil {
			return fail("--root must be a note id (got %q)", *root)
		}
		rootID = id
	}

	cfg, s, err := open()
	if err != nil {
		return fail("%v", err)
	}
	defer s.Close()

	// Reindex so the published link graph reflects every note's current links: a note that links to one
	// created later only gets that edge on a full reindex, which export should not miss.
	if _, err := index.New(cfg, s).FullStrict(); err != nil {
		return fail("reindex: %v", err)
	}

	// --all is how a vault publishes what a directory published: every note in it. Selecting notes by
	// id stays available, so the two are mutually exclusive rather than additive — a command that says
	// both "all of them" and "these three" means one of the two was a mistake.
	//
	// Journals are not notes here. They are day hubs indexing creates as a side effect, so a vault
	// accumulates them without anyone writing one, and the set of them is a record of which days their
	// author worked (ADR 0055). Publishing that must be something the caller asks for by id, never
	// something "all" hands over.
	if *all {
		if len(ids) > 0 {
			return fail("--all publishes every note; drop --id to use it, or drop --all to publish a selection")
		}
		refs, err := s.AllNotes()
		if err != nil {
			return fail("list notes: %v", err)
		}
		for _, ref := range refs {
			if ref.FileKind == config.KindJournal {
				continue
			}
			ids = append(ids, ref.NoteID)
		}
	}

	// A site's front door does not change per deployment, so a vault that names one in its config
	// (web.home, the landing note for this site) needs no --root. The flag still wins when
	// given, and is still required for a vault that names none. Resolving it needs the index, so it
	// happens after the reindex above.
	if rootID == 0 {
		if rootID = homeNoteID(cfg, s); rootID == 0 {
			return fail("--root <id> is required (entry note for the site landing page), or set web.home in the vault config")
		}
	}

	res, err := site.Build(cfg, s, site.Options{
		Root: rootID, IDs: ids, Calendar: *calendar, Share: *share, BaseURL: *baseURL,
		Apps: apps, AppsBaseURL: *appsBaseURL, RejectConfidential: *rejectConfidential,
	}, *frontend, *out)
	if err != nil {
		return fail("export-site: %v", err)
	}
	return emit(res)
}

// homeNoteID resolves the vault config's web.home (a note title or a numeric id) to a note id, or 0
// when it is unset or names nothing.
func homeNoteID(cfg *config.Config, s *store.Store) int64 {
	home := strings.TrimSpace(cfg.WebHome)
	if home == "" {
		return 0
	}
	if ref, found, err := s.ResolveTerm(home); err == nil && found {
		return ref.NoteID
	}
	if id, err := strconv.ParseInt(home, 10, 64); err == nil {
		return id
	}
	return 0
}
