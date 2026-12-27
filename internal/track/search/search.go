// Package search composes the store's title and body search into the result list every frontend
// shows: title matches first, then full-text matches for notes the titles did not already name.
//
// It lives here rather than in internal/cli because the composition is engine work, not a command:
// the store answers title and body separately (SearchScoped is title-only; body goes through
// SearchBodyFTS), and locating matched lines needs the current search context.
package search

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/store"
	"github.com/ttak0422/track/internal/track/vaultfile"
)

// Vault is one reachable vault a cross-vault search reads: the name that labels its rows ("" for a
// vault with no registry name), its config, and an open index handle. The caller supplies the name
// because the CLI labels by registry name while the web server labels by the name a view was opened
// under.
type Vault struct {
	Name  string
	Cfg   *config.Config
	Store *store.Store
}

// Failed is one vault whose own search returned an error. A cross-vault search reports it and
// answers from the vaults that could reply: ADR 0062 gives a vault exactly two outcomes in a
// cross-vault read, searched or unavailable with a reason, and a query that errored is the second
// one just as much as a vault that could not be opened. Vault is the label the caller handed in, so
// the caller can map it back to whatever it reports gaps as.
type Failed struct {
	Vault string
	Err   error
}

// vaultKey is the (vault, id) identity a cross-vault result needs: the same numeric id can name
// different notes in different vaults.
type vaultKey struct {
	vault string
	id    int64
}

// Keep the path on the same snapshot as the match. Looking for a record
// on disk here could turn a cached page hit into a newly moved record.
func resultPath(cfg *config.Config, hit store.SearchResult) string {
	switch hit.BodyDir {
	case config.KindNote, config.PageDirName, config.RecordDirName:
		return filepath.Join(cfg.VaultDir, hit.BodyDir, strconv.FormatInt(hit.NoteID, 10)+cfg.PrimaryExt())
	default:
		return cfg.PathForKind(hit.FileKind, hit.NoteID)
	}
}

// AddPaths fills each result's file path, which the store leaves empty (a path is a serving-layer
// concern, derived from the vault config).
func AddPaths(cfg *config.Config, results []store.SearchResult) {
	for i := range results {
		results[i].Path = resultPath(cfg, results[i])
	}
}

const DefaultLimit = 50

// Page reports only omissions caused by the result cap. A partial read
// or an unavailable vault is reported separately by the caller.
type Page struct {
	Results   []store.SearchResult
	Truncated bool
}

// Ask the normal ranking pipeline for one more distinct candidate. MaxInt
// already holds every result that can fit in a slice.
func pageLimits(limit int) (visible, fetch int) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit == math.MaxInt {
		return limit, limit
	}
	return limit, limit + 1
}

func page(results []store.SearchResult, limit int) Page {
	if len(results) > limit {
		return Page{Results: results[:limit], Truncated: true}
	}
	return Page{Results: results}
}

// Scoped counts one extra match after deduplicating across scopes.
func Scoped(cfg *config.Config, s *store.Store, query store.SearchQuery, limit int, scope store.SearchScope) (Page, error) {
	visible, fetch := pageLimits(limit)
	rows, err := scopedCandidates(cfg, s, query, fetch, scope)
	return page(rows, visible), err
}

// Candidate limits include one extra slot to detect truncation.
func scopedCandidates(cfg *config.Config, s *store.Store, query store.SearchQuery, limit int, scope store.SearchScope) ([]store.SearchResult, error) {
	switch scope {
	case store.SearchTitle:
		results, err := s.SearchScoped(query, limit, scope)
		AddPaths(cfg, results)
		mark(results, MatchTitle)
		return results, err
	case store.SearchAll:
		results, err := s.SearchScoped(query, limit, scope)
		if err != nil {
			return nil, err
		}
		AddPaths(cfg, results)
		mark(results, MatchTitle)
		seen := make(map[int64]bool, len(results))
		for _, result := range results {
			seen[result.NoteID] = true
		}
		body, err := bodySearchResults(cfg, s, query, limit-len(results), seen)
		if err != nil {
			return nil, err
		}
		// Title matches have priority. A page probe can reach the body group even when all visible slots went to titles.
		results = append(results, body...)
		for _, result := range body {
			seen[result.NoteID] = true
		}
		// Last, and at most one: naming a file is the coarsest of the three ways to ask for a note,
		// so it goes after what the query said about the note's own words.
		path, err := pathSearchResults(cfg, s, query, limit-len(results), seen)
		if err != nil {
			return nil, err
		}
		return append(results, path...), nil
	case store.SearchBody:
		return bodySearchResults(cfg, s, query, limit, nil)
	case store.SearchPath:
		return pathSearchResults(cfg, s, query, limit, nil)
	default:
		return nil, fmt.Errorf("unknown search scope %q", scope)
	}
}

// Match values, the discriminator a frontend groups on.
const (
	MatchTitle = "title"
	MatchBody  = "body"
	MatchPath  = "path"
)

// NoteIDFromFileName reads the note id out of a query that names a file. A coding agent that has been
// reading the vault refers to notes the way the filesystem does — "note/1785024006000.md", or just the
// file name, or the bare id — and every kind's file is named from the id (config.PathForKind), so all
// three are the same lookup.
//
// The rule is deliberately exact rather than a substring match on the path: ids are timestamps, so a
// substring rule would turn any digit run into a shower of near-misses. Naming a file is naming one
// note, and anything that is not a whole id is left to the title and body searches.
func NoteIDFromFileName(query string) (int64, bool) {
	name := strings.TrimSpace(query)
	if name == "" {
		return 0, false
	}
	// Both separators: an agent on Windows, or one quoting a path it read from a Go error, may hand
	// over either.
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSuffix(name, ".md")
	if name == "" {
		return 0, false
	}
	for _, r := range name {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return 0, false // a run of digits too long for an id names no note
	}
	return id, true
}

// pathSearchResults returns the note whose file the query names, or nothing. skip drops a note the
// title or body groups already listed, so one note never appears twice in a composed list.
func pathSearchResults(cfg *config.Config, s *store.Store, query store.SearchQuery, limit int, skip map[int64]bool) ([]store.SearchResult, error) {
	if limit <= 0 {
		return nil, nil
	}
	id, ok := NoteIDFromFileName(query.Text)
	if !ok || skip[id] {
		return nil, nil
	}
	results, err := s.SearchByID(id, query)
	if err != nil {
		return nil, err
	}
	AddPaths(cfg, results)
	mark(results, MatchPath)
	return results, nil
}

func mark(results []store.SearchResult, match string) {
	for i := range results {
		results[i].Match = match
	}
}

// An uncased character can be matched literally in SQLite without copying
// every body into Go. Keep the existing lowercase semantics for letters with
// case variants, including U+0130, and for malformed UTF-8 and compound queries.
func literalBodyRune(groups [][]string) string {
	if len(groups) != 1 || len(groups[0]) != 1 {
		return ""
	}
	term := groups[0][0]
	r, width := utf8.DecodeRuneInString(term)
	if width != len(term) || r == utf8.RuneError || unicode.ToLower(r) != r || unicode.SimpleFold(r) != r {
		return ""
	}
	return term
}

func bodySearchResults(cfg *config.Config, s *store.Store, query store.SearchQuery, limit int, skip map[int64]bool) ([]store.SearchResult, error) {
	if limit <= 0 {
		return []store.SearchResult{}, nil
	}
	groups := store.BodyGroups(query.Text)
	if len(groups) == 0 {
		return []store.SearchResult{}, nil
	}
	// Over-fetch by the skip count so title hits do not shrink the page.
	fetch := limit + len(skip)
	var hits []store.SearchResult
	var err error
	indexed := store.BodyQueryUsesFTS(query.Text)
	if indexed {
		hits, err = s.SearchBodyFTS(query, fetch)
	} else if literal := literalBodyRune(groups); literal != "" {
		hits, err = s.ScanCachedLiteral(store.SearchQuery{Text: literal, Kind: query.Kind}, fetch)
	} else {
		hits, err = s.ScanCachedBodies(query, fetch, func(body string) bool { return bodyMatchesAnyGroup(body, groups) })
	}
	if err != nil {
		return nil, err
	}
	out := make([]store.SearchResult, 0, len(hits))
	for _, hit := range hits {
		if skip[hit.NoteID] {
			continue
		}
		// The final candidate can't be visible, even after merging vaults.
		// Reading its file would do extra I/O and could cause a spurious partial read.
		if len(out) == limit-1 {
			out = append(out, hit)
			break
		}
		hit.Path = resultPath(cfg, hit)
		if s.IsSearchSnapshot() || !indexed {
			body, err := s.CachedBody(hit.NoteID)
			if err != nil {
				return nil, err
			}
			hit.Line, hit.Snippet = bodyLineMatchGroups(body, groups)
		} else {
			var readErr error
			hit.Line, hit.Snippet, readErr = fileLineMatchGroups(hit.Path, groups)
			if readErr != nil {
				var local *vaultfile.Error
				if !errors.As(readErr, &local) {
					return nil, readErr
				}
				if err := s.AddReadIssue(store.FileReadIssue(hit.NoteID, hit.Path, cfg.MetadataPath(hit.NoteID), readErr.Error(), true)); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, hit)
	}
	mark(out, MatchBody)
	return out, nil
}

func Sort(results []store.SearchResult) {
	slices.SortFunc(results, func(a, b store.SearchResult) int {
		if a.Mtime != b.Mtime {
			return cmpDesc(a.Mtime, b.Mtime)
		}
		return cmpDesc(a.NoteID, b.NoteID)
	})
}

func cmpDesc[T ~int64](a, b T) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	default:
		return 0
	}
}

// bodyMatchesAnyGroup reports whether body satisfies any one OR group (all of that group's terms
// present), mirroring the FTS "(a AND b) OR (c)" semantics for the scan fallback.
func bodyMatchesAnyGroup(body string, groups [][]string) bool {
	lowerBody := strings.ToLower(body)
nextGroup:
	for _, terms := range groups {
		for _, term := range terms {
			if !strings.Contains(lowerBody, strings.ToLower(term)) {
				continue nextGroup
			}
		}
		return true
	}
	return false
}

// bodyLineMatchGroups returns the 1-based line and snippet best representing the match: the first line
// that contains every term of some satisfied OR group (the tightest match), else the first line
// containing any query term. It returns (0, "") when no line holds a term.
func bodyLineMatchGroups(body string, groups [][]string) (int, string) {
	if term := literalBodyRune(groups); term != "" {
		before, _, found := strings.Cut(body, term)
		if !found {
			return 0, ""
		}
		line, _, _ := strings.Cut(body[strings.LastIndexByte(before, '\n')+1:], "\n")
		return strings.Count(before, "\n") + 1, truncateSearchSnippet(strings.TrimSpace(line), 120)
	}
	lineNo, anyLine, anyText := 0, 0, ""
	for line := range strings.SplitSeq(body, "\n") {
		lineNo++
		lowerLine := strings.ToLower(line)
		for _, terms := range groups {
			all, any := len(terms) > 0, false
			for _, term := range terms {
				if strings.Contains(lowerLine, strings.ToLower(term)) {
					any = true
				} else {
					all = false
				}
			}
			if all {
				return lineNo, truncateSearchSnippet(strings.TrimSpace(line), 120)
			}
			if any && anyLine == 0 {
				anyLine, anyText = lineNo, truncateSearchSnippet(strings.TrimSpace(line), 120)
			}
		}
	}
	return anyLine, anyText
}

// fileLineMatchGroups reads path and locates the best matching line for the query's OR groups. A read
// error yields the title-only sentinel rather than failing the search: the FTS hit is authoritative.
func fileLineMatchGroups(path string, groups [][]string) (int, string, error) {
	raw, err := vaultfile.Read(path)
	if err != nil {
		return 0, "", err
	}
	body, _, _ := note.SplitLegacyFootmatter(string(raw))
	line, snippet := bodyLineMatchGroups(body, groups)
	return line, snippet, nil
}

func truncateSearchSnippet(s string, max int) string {
	if len(s) <= max {
		return s
	}
	end := max
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…"
}

// Federated mirrors Scoped across vaults, but keeps its two phases apart: title hits from
// every vault merge into one page, then body hits from every vault merge into another. Merging each
// vault's already-composed title-then-body list instead would interleave bm25-ranked body hits with
// title hits, which are ranked on a different scale. Hits are deduplicated by (vault, id).
//
// A vault whose own query fails comes back in the second value rather than sinking the search; the
// error return is reserved for a caller mistake — an unknown scope — that no vault can degrade.
func Federated(vaults []Vault, query store.SearchQuery, limit int, scope store.SearchScope) (Page, []Failed, error) {
	visible, fetch := pageLimits(limit)
	rows, failed, err := federatedCandidates(vaults, query, fetch, scope)
	return page(rows, visible), failed, err
}

func federatedCandidates(vaults []Vault, query store.SearchQuery, limit int, scope store.SearchScope) ([]store.SearchResult, []Failed, error) {
	switch scope {
	case store.SearchTitle:
		results, failed := federatedTitle(vaults, query, limit)
		return results, failed, nil
	case store.SearchAll:
		results, failed := federatedTitle(vaults, query, limit)
		seen := make(map[vaultKey]bool, len(results))
		for _, r := range results {
			seen[vaultKey{r.Vault, r.NoteID}] = true
		}
		// A vault that already failed its title query is not asked again: it would fail the same way
		// and be reported twice.
		body, bodyFailed := federatedBody(without(vaults, failed), query, limit-len(results), seen)
		results = append(results, body...)
		failed = append(failed, bodyFailed...)
		for _, r := range body {
			seen[vaultKey{r.Vault, r.NoteID}] = true
		}
		// Ids are vault-local, so a file name can name a note in more than one vault; each answers for
		// itself, the same way the title and body groups do.
		path, pathFailed := federatedPath(without(vaults, failed), query, limit-len(results), seen)
		return append(results, path...), append(failed, pathFailed...), nil
	case store.SearchBody:
		results, failed := federatedBody(vaults, query, limit, nil)
		return results, failed, nil
	case store.SearchPath:
		results, failed := federatedPath(vaults, query, limit, nil)
		return results, failed, nil
	default:
		return nil, nil, fmt.Errorf("unknown search scope %q", scope)
	}
}

// without drops the vaults that already failed a phase. Vaults are matched by name, which the
// registry keeps unique.
func without(vaults []Vault, failed []Failed) []Vault {
	out := make([]Vault, 0, len(vaults))
	for _, v := range vaults {
		if !slices.ContainsFunc(failed, func(f Failed) bool { return f.Vault == v.Name }) {
			out = append(out, v)
		}
	}
	return out
}

// federatedTitleResults runs the single-vault title query in every vault, labels and resolves each
// hit against the vault it came from, and merges the pages into the global top-k.
func federatedTitle(vaults []Vault, query store.SearchQuery, limit int) ([]store.SearchResult, []Failed) {
	pages := make([][]store.SearchResult, 0, len(vaults))
	var failed []Failed
	for _, v := range vaults {
		page, err := v.Store.SearchScoped(query, limit, store.SearchTitle)
		if err != nil {
			failed = append(failed, Failed{Vault: v.Name, Err: err})
			continue
		}
		for i := range page {
			page[i].Vault = v.Name
			page[i].Path = resultPath(v.Cfg, page[i])
		}
		mark(page, MatchTitle)
		pages = append(pages, page)
	}
	return store.MergeSearchResults(pages, limit), failed
}

// federatedBodyResults is the cross-vault counterpart of bodySearchResults, and runs exactly that per
// vault — so the FTS path, the short-term scan fallback, and the line/snippet lookup all stay in one
// place. Already-returned title hits are skipped per vault, since ids only mean anything inside one.
func federatedPath(vaults []Vault, query store.SearchQuery, limit int, seen map[vaultKey]bool) ([]store.SearchResult, []Failed) {
	if limit <= 0 {
		return []store.SearchResult{}, nil
	}
	if _, ok := NoteIDFromFileName(query.Text); !ok {
		return []store.SearchResult{}, nil
	}
	pages := make([][]store.SearchResult, 0, len(vaults))
	var failed []Failed
	for _, v := range vaults {
		skip := map[int64]bool{}
		for key := range seen {
			if key.vault == v.Name {
				skip[key.id] = true
			}
		}
		page, err := pathSearchResults(v.Cfg, v.Store, query, limit, skip)
		if err != nil {
			failed = append(failed, Failed{Vault: v.Name, Err: err})
			continue
		}
		for i := range page {
			page[i].Vault = v.Name
		}
		pages = append(pages, page)
	}
	return store.MergeSearchResults(pages, limit), failed
}

func federatedBody(vaults []Vault, query store.SearchQuery, limit int, seen map[vaultKey]bool) ([]store.SearchResult, []Failed) {
	if limit <= 0 {
		return []store.SearchResult{}, nil
	}
	if len(store.BodyGroups(query.Text)) == 0 {
		return []store.SearchResult{}, nil
	}
	pages := make([][]store.SearchResult, 0, len(vaults))
	var failed []Failed
	for _, v := range vaults {
		skip := map[int64]bool{}
		for key := range seen {
			if key.vault == v.Name {
				skip[key.id] = true
			}
		}
		page, err := bodySearchResults(v.Cfg, v.Store, query, limit, skip)
		if err != nil {
			failed = append(failed, Failed{Vault: v.Name, Err: err})
			continue
		}
		if limit == 1 && len(page) > 0 {
			page[0].Vault = v.Name
			return page, failed
		}
		for i := range page {
			page[i].Vault = v.Name
		}
		pages = append(pages, page)
	}
	return store.MergeSearchResults(pages, limit), failed
}
