package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/search"
	"github.com/ttak0422/track/internal/track/store"
)

// A request pins one published index, including its read state. Never run
// migrations or a refresh here, even when the store has not been built yet.
type indexState struct {
	Cached    bool  `json:"cached"`
	Partial   bool  `json:"partial"`
	CheckedAt int64 `json:"checked_at,omitempty"`
	CacheUsed bool  `json:"cache_used,omitempty"`
}

var errIndex = errors.New("could not read this vault's search index. Check it with the Track CLI")

func (v *vault) snapshot() (*store.Store, indexState, error) {
	s, err := store.OpenSearchSnapshot(v.cfg.DBPath, v.cfg.LinkFormat)
	if err != nil {
		return nil, indexState{}, errIndex
	}
	if s == nil {
		return nil, indexState{}, errors.New("cache_pending: no usable index for this vault. Refresh it separately with the Track CLI and retry")
	}
	state, err := s.ReadState()
	if err != nil {
		s.Close()
		return nil, indexState{}, errIndex
	}
	// Read issues and the CLI's result paths can contain machine-local paths.
	return s, indexState{Cached: true, Partial: state.Partial, CheckedAt: state.CheckedAt, CacheUsed: state.CacheUsed}, nil
}

func pageSize(limit int) (int, error) {
	if limit == 0 {
		return 10, nil
	}
	if limit < 1 || limit > search.DefaultLimit {
		return 0, errors.New("limit must be between 1 and 50")
	}
	return limit, nil
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"Words (AND), uppercase OR, #tag or a note filename."`
	Scope string `json:"scope,omitempty" jsonschema:"all (default), title, body or path."`
	Kind  string `json:"kind,omitempty" jsonschema:"page, record or journal. Omit for all kinds."`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum results, 1 to 50 (default 10)."`
}

type hit struct {
	NoteID  int64    `json:"note_id"`
	Title   string   `json:"title"`
	Kind    string   `json:"kind"`
	Match   string   `json:"match"`
	Line    int      `json:"line,omitempty"`
	Snippet string   `json:"snippet,omitempty"`
	Flags   []string `json:"flags,omitempty"`
}

type searchResult struct {
	indexState
	Results   []hit `json:"results"`
	Truncated bool  `json:"truncated"`
}

func (v *vault) search(_ context.Context, args searchArgs) (searchResult, error) {
	if strings.TrimSpace(args.Query) == "" {
		return searchResult{}, errors.New("query is required")
	}
	switch args.Kind {
	case "", config.PageDirName, config.RecordDirName, config.KindJournal:
	default:
		return searchResult{}, errors.New("kind must be page, record or journal")
	}
	scope := store.SearchScope(args.Scope)
	switch scope {
	case "":
		scope = store.SearchAll
	case store.SearchAll, store.SearchTitle, store.SearchBody, store.SearchPath:
	default:
		return searchResult{}, errors.New("scope must be all, title, body or path")
	}
	limit, err := pageSize(args.Limit)
	if err != nil {
		return searchResult{}, err
	}
	s, state, err := v.snapshot()
	if err != nil {
		return searchResult{}, err
	}
	defer s.Close()
	page, err := search.Scoped(v.cfg, s, store.SearchQuery{Text: args.Query, Kind: args.Kind}, limit, scope)
	if err != nil {
		return searchResult{}, errIndex
	}
	results := make([]hit, 0, len(page.Results))
	for _, r := range page.Results {
		kind := r.BodyDir
		if kind == config.KindNote {
			kind = config.PageDirName
		}
		results = append(results, hit{NoteID: r.NoteID, Title: r.Title, Kind: kind, Match: r.Match, Line: r.Line, Snippet: r.Snippet, Flags: r.Flags})
	}
	return searchResult{indexState: state, Results: results, Truncated: page.Truncated}, nil
}

type resolveArgs struct {
	Term string `json:"term" jsonschema:"Exact note title in the selected vault."`
}

type resolution struct {
	indexState
	Found  bool  `json:"found"`
	NoteID int64 `json:"note_id,omitempty"`
}

func (v *vault) resolve(_ context.Context, args resolveArgs) (resolution, error) {
	term := strings.TrimSpace(args.Term)
	if term == "" {
		return resolution{}, errors.New("term is required")
	}
	if name, title, ok := link.SplitVaultRef(term, func(name string) bool {
		_, registered := v.cfg.Vaults[name]
		return registered
	}); ok {
		if name != v.cfg.VaultName {
			return resolution{}, errors.New("cross-vault references are not available")
		}
		term = title
	}
	s, state, err := v.snapshot()
	if err != nil {
		return resolution{}, err
	}
	defer s.Close()
	ref, found, err := s.ResolveTerm(term)
	if err != nil {
		return resolution{}, errIndex
	}
	return resolution{indexState: state, Found: found, NoteID: ref.NoteID}, nil
}

type backlinksArgs struct {
	NoteID int64 `json:"note_id"`
	Limit  int   `json:"limit,omitempty" jsonschema:"Maximum results, 1 to 50 (default 10)."`
	Offset int   `json:"offset,omitempty" jsonschema:"Number of incoming links to skip."`
}

type backlink struct {
	NoteID int64    `json:"note_id"`
	Title  string   `json:"title"`
	Flags  []string `json:"flags,omitempty"`
}

type backlinksResult struct {
	indexState
	Backlinks []backlink `json:"backlinks"`
	Truncated bool       `json:"truncated"`
}

func (v *vault) backlinks(_ context.Context, args backlinksArgs) (backlinksResult, error) {
	if args.NoteID <= 0 || args.Offset < 0 {
		return backlinksResult{}, errors.New("note_id must be positive and offset nonnegative")
	}
	limit, err := pageSize(args.Limit)
	if err != nil {
		return backlinksResult{}, err
	}
	s, state, err := v.snapshot()
	if err != nil {
		return backlinksResult{}, err
	}
	defer s.Close()
	if _, ok, err := s.NoteByID(args.NoteID); err != nil {
		return backlinksResult{}, errIndex
	} else if !ok {
		return backlinksResult{}, errors.New("note not found in this vault's index")
	}
	refs, err := s.BacklinksPage(args.NoteID, limit+1, args.Offset)
	if err != nil {
		return backlinksResult{}, errIndex
	}
	results := make([]backlink, min(limit, len(refs)))
	for i, ref := range refs[:len(results)] {
		results[i] = backlink{NoteID: ref.NoteID, Title: ref.Title, Flags: ref.Flags}
	}
	return backlinksResult{indexState: state, Backlinks: results, Truncated: len(refs) > limit}, nil
}
