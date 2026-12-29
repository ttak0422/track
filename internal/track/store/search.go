package store

import (
	"cmp"
	// Aliased: this file builds queries in locals named sql, which would shadow the package.
	gosql "database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The columns every search row is scanned from (see scanSearchRows), named once so a second query
// cannot drift from the first.
const searchColumns = `n.id, n.kind, n.body_dir, n.title, n.mtime, n.icon, n.flags,
	   COALESCE((
	     SELECT group_concat(tag, char(31))
	     FROM (SELECT tag FROM tags WHERE note_id = n.id ORDER BY tag)
	   ), '') AS tags`

// deprecatedRankPenalty is how much the DEPRECATED flag lowers a note's search rank: a note carrying
// it sorts below an otherwise-equivalent unflagged note in the title/tag rank vector and the body bm25
// path alike. Both ranking paths order ascending (lower is better), so the penalty is added to the
// score. One named constant keeps the magnitude easy to tune.
const deprecatedRankPenalty = 0.5

// flagPenaltyExpr is a SQL fragment adding deprecatedRankPenalty to a rank when the note's stored
// flags (char(31)-joined, like searchColumns splits) contain the DEPRECATED token. The delimiter-
// wrapped instr match keeps a future flag whose name embeds "DEPRECATED" from demoting by accident.
func flagPenaltyExpr() string {
	return fmt.Sprintf(" + %g * (CASE WHEN instr(char(31) || n.flags || char(31), char(31) || 'DEPRECATED' || char(31)) > 0 THEN 1 ELSE 0 END)", deprecatedRankPenalty)
}

// SearchQuery travels unchanged through every scope and every vault. A
// blank Kind keeps the ordinary CLI search across all indexed documents.
type SearchQuery struct {
	Text string
	Kind string
}

// Apply this predicate before ranking and LIMIT, including the extra hit
// used to report truncation. Legacy note/ bodies are pages.
func (q SearchQuery) where() string {
	switch q.Kind {
	case "page":
		return "n.body_dir IN ('page', 'note')"
	case "record":
		return "n.body_dir = 'record'"
	case "journal":
		return "n.body_dir = 'journal'"
	case "":
		return "n.kind IN ('note', 'journal')"
	default:
		return "0"
	}
}

type SearchScope string

const (
	SearchAll   SearchScope = "all"
	SearchTitle SearchScope = "title"
	SearchBody  SearchScope = "body"
	// SearchPath finds a note by the file it is stored in. Every kind's file name is derived from the
	// note's id (config.PathForKind), so this scope is an id lookup wearing a path's clothes — see
	// search.NoteIDFromFileName for what counts as naming a file.
	SearchPath SearchScope = "path"
)

// SearchResult is one hit from a title search, or a file-backed body search assembled by callers.
// Line and Snippet locate the first matching body line (1-based); they are zero/empty
// when the hit is title-only.
type SearchResult struct {
	NoteID   int64  `json:"note_id"`
	FileKind string `json:"file_kind"`
	BodyDir  string `json:"-"` // indexed directory, including page vs record within file_kind "note"
	// Vault is the registry name of the vault this hit came from, filled only by federated
	// cross-vault search ("" both for single-vault search and for the unregistered active vault).
	// It is the vault half of the (vault, id) identity a result needs once ids can repeat across
	// vaults; follow-up commands target the hit with --vault <name>.
	Vault string   `json:"vault,omitempty"`
	Path  string   `json:"path"`
	Title string   `json:"title"`
	Tags  []string `json:"tags,omitempty"`
	Days  []string `json:"days,omitempty"` // activity days (YYYY-MM-DD); only the notes listing fills this
	// Icon is the note's icon shown beside its title. The store fills it with the per-note sidecar
	// override; the serving layer (webui addSearchPaths / the static export) resolves it against the
	// config tag/kind mapping via config.NoteIcon, so an empty override falls back to the mapping.
	Icon string `json:"icon,omitempty"`
	// Flags are the note's author-assigned markers from the implementation-defined closed set (ADR
	// 0074), as stored normalized in the index. They ride on every listing so badges come from vault
	// metadata, and search uses them to rank DEPRECATED notes down.
	Flags   []string `json:"flags,omitempty"`
	Line    int      `json:"line,omitempty"`
	Snippet string   `json:"snippet,omitempty"`
	// Match says which search produced this hit, "title" or "body", so a frontend can group them.
	// It is not derivable from Line/Snippet: a body hit whose terms straddle lines legitimately has
	// neither (see the composition in internal/track/search).
	Match string `json:"match,omitempty"`
	Mtime int64  `json:"-"`
	// Rank is the sort key the vault's own query gave this hit: the packed title/tag rank vector for a
	// title search, bm25 for a body search, 0 for an unranked listing. It exists so results from
	// several vaults can be merged (MergeSearchResults) on exactly the key SQLite ranked them by —
	// recomputing it in Go would diverge from SQLite's LIKE and COLLATE NOCASE on non-ASCII titles.
	// It never goes on the wire.
	Rank float64 `json:"-"`
}

// MergeSearchResults merges per-vault result pages into the global top-k. Every vault ran the same
// query under the same total order and each page is already that vault's top-k, so any row that
// places in the global first `limit` is in one of the pages: concatenating and re-applying the order
// gives exactly what one query spanning every vault would have returned. Ranks come from each vault's
// own SQL (SearchResult.Rank); bm25 scores from different FTS indexes are only approximately
// comparable, the same accepted imprecision cross-vault body search has always had.
func MergeSearchResults(pages [][]SearchResult, limit int) []SearchResult {
	total := 0
	for _, page := range pages {
		total += len(page)
	}
	out := make([]SearchResult, 0, total) // never nil: callers put this straight on the wire
	for _, page := range pages {
		out = append(out, page...)
	}
	slices.SortFunc(out, compareSearchResults)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// compareSearchResults is the ORDER BY of the single-vault queries expressed in Go: rank, then most
// recently modified, then highest id. The trailing vault comparison is the cross-vault tiebreak that
// keeps a merge deterministic when everything else collides — ids are vault-local, so two vaults can
// legitimately hold the same one (journal ids collide by construction).
func compareSearchResults(a, b SearchResult) int {
	if a.Rank != b.Rank {
		return cmp.Compare(a.Rank, b.Rank)
	}
	if a.Mtime != b.Mtime {
		return cmp.Compare(b.Mtime, a.Mtime)
	}
	if a.NoteID != b.NoteID {
		return cmp.Compare(b.NoteID, a.NoteID)
	}
	return cmp.Compare(a.Vault, b.Vault)
}

// rankExpr packs a rank vector of 0/1 CASE expressions — the ORDER BY of a title/tag search, most
// significant term first — into one integer column. Selecting the key instead of only ordering by it
// keeps SQL the single source of ranking semantics while letting a caller merge several vaults'
// results on it.
func rankExpr(cases []string) string {
	if len(cases) == 0 {
		return "0"
	}
	parts := make([]string, len(cases))
	for i, expr := range cases {
		parts[i] = fmt.Sprintf("(%s) * %d", expr, int64(1)<<(len(cases)-1-i))
	}
	return strings.Join(parts, " + ")
}

// Search returns notes whose title contains query (case-insensitive substring).
// FTS5 can replace this later behind the same signature.
func (s *Store) Search(query string, limit int) ([]SearchResult, error) {
	return s.SearchScoped(SearchQuery{Text: query}, limit, SearchAll)
}

func (s *Store) SearchScoped(query SearchQuery, limit int, scope SearchScope) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 50
	}
	sql, args, err := searchQuery(scope, query, limit)
	if err != nil {
		return nil, err
	}
	rows, err := s.runner().Query(sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSearchRows(rows)
}

// SearchByID returns the one note stored at a given id, as a search result. It is the second half of
// the file-name lookup: a note's file is named from its id, so naming the file is naming the id.
func (s *Store) SearchByID(id int64, query SearchQuery) ([]SearchResult, error) {
	rows, err := s.runner().Query(`SELECT `+searchColumns+`, 0 AS rank_key
	 FROM notes n
	 WHERE n.id = ? AND `+query.where()+`
	 LIMIT 1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSearchRows(rows)
}

func scanSearchRows(rows *gosql.Rows) ([]SearchResult, error) {
	var out []SearchResult
	for rows.Next() {
		var r SearchResult
		var tags, flags string
		if err := rows.Scan(&r.NoteID, &r.FileKind, &r.BodyDir, &r.Title, &r.Mtime, &r.Icon, &flags, &tags, &r.Rank); err != nil {
			return nil, err
		}
		r.Tags = splitTags(tags)
		r.Flags = splitTags(flags)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Only the wildcards added by the query builder have special meaning. Use
// the same literal text for candidate selection and prefix ranking.
var likeLiteral = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

const titlePrefixRank = `CASE WHEN n.title LIKE ? ESCAPE '\' THEN 0 ELSE 1 END`

func searchQuery(scope SearchScope, q SearchQuery, limit int) (string, []any, error) {
	switch scope {
	case SearchAll, SearchTitle:
		// title search runs against the SQLite cache; body search does not (see below).
	case SearchBody:
		// Body search runs through the FTS5 index, not this title query — see SearchBodyFTS.
		return "", nil, fmt.Errorf("use SearchBodyFTS for body scope")
	case SearchPath:
		// A file name resolves to one id rather than a text match — see SearchByID.
		return "", nil, fmt.Errorf("use SearchByID for path scope")
	default:
		return "", nil, fmt.Errorf("unknown search scope %q", scope)
	}

	query := q.Text
	if parsed, ok := parseTaggedQuery(query); ok {
		sql, args := searchTagged(parsed, limit, q.where())
		return sql, args, nil
	}

	titleClause, titleArgs := titleMatchClause(query)
	where := q.where()
	if titleClause != "" {
		where += " AND (" + titleClause + ")"
	}
	// The rank vector is selected as one packed column and ordered by that alias, so a caller merging
	// several vaults sorts on the very key SQLite ranked with. Its args come before the WHERE args.
	// The DEPRECATED flag penalty rides in the same column, so the merged order agrees with the
	// single-vault one (see flagPenaltyExpr).
	rank := "(" + rankExpr([]string{
		"CASE WHEN n.title = ? COLLATE NOCASE THEN 0 ELSE 1 END",
		titlePrefixRank,
	}) + ")" + flagPenaltyExpr()
	sql := `SELECT ` + searchColumns + `,
	   ` + rank + ` AS rank_key
	 FROM notes n
	 WHERE ` + where + `
	 ORDER BY
	   rank_key,
	   n.mtime DESC,
	   n.id DESC
	 LIMIT ?`
	args := []any{query, likeLiteral.Replace(query) + "%"}
	args = append(args, titleArgs...)
	args = append(args, limit)
	return sql, args, nil
}

// titleMatchClause builds a WHERE fragment matching n.title against a text query that supports
// space-separated implicit-AND terms with an uppercase OR between alternative groups. It returns
// ("", nil) for an empty query, so the caller matches every title. Each term
// is a bound substring pattern with literal user punctuation.
func titleMatchClause(text string) (string, []any) {
	groups := splitOrGroups(text)
	var ors []string
	var args []any
	for _, terms := range groups {
		var ands []string
		for _, term := range terms {
			ands = append(ands, `n.title LIKE ? ESCAPE '\'`)
			args = append(args, "%"+likeLiteral.Replace(term)+"%")
		}
		ors = append(ors, "("+strings.Join(ands, " AND ")+")")
	}
	if len(ors) == 0 {
		return "", nil
	}
	return strings.Join(ors, " OR "), args
}

// splitOrGroups splits a query into OR-separated groups of AND terms. Uppercase OR ends a group and
// uppercase AND is the (implicit) default and is dropped, so a bare lowercase "and"/"or" stays a
// literal search term.
func splitOrGroups(text string) [][]string {
	var groups [][]string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			groups = append(groups, cur)
			cur = nil
		}
	}
	for _, field := range strings.Fields(text) {
		switch field {
		case "OR":
			flush()
		case "AND":
			// implicit between terms; nothing to add
		default:
			cur = append(cur, field)
		}
	}
	flush()
	return groups
}

type parsedTaggedQuery struct {
	Text string
	Tags []string
}

func parseTaggedQuery(query string) (parsedTaggedQuery, bool) {
	var parsed parsedTaggedQuery
	var text []string
	seen := map[string]bool{}
	for _, field := range strings.Fields(query) {
		if strings.HasPrefix(field, "#") {
			// A trailing "/" is how someone writes "everything under this", which is what the filter
			// already means — and left in place it means the opposite, since no tag is stored with one:
			// "#a/" would match nothing and quietly fall through to a full-text hunt for the literal text.
			tag := strings.TrimRight(strings.TrimSpace(strings.TrimPrefix(field, "#")), "/")
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			parsed.Tags = append(parsed.Tags, tag)
			continue
		}
		text = append(text, field)
	}
	parsed.Text = strings.Join(text, " ")
	return parsed, len(parsed.Tags) > 0
}

// searchTagged builds the SQL and args for a query that carries one or more #tags, combining the tag
// filters (AND) with the same AND/OR title matching used for a plain query. Tags are hierarchical:
// #a matches a note tagged "a" or any descendant like "a/b", but never "ab".
func searchTagged(parsed parsedTaggedQuery, limit int, filter string) (string, []any) {
	where := []string{filter}
	var whereArgs []any
	for _, tag := range parsed.Tags {
		where = append(where, `EXISTS (SELECT 1 FROM tags t WHERE t.note_id = n.id AND (t.tag = ? COLLATE NOCASE OR t.tag LIKE ? ESCAPE '\'))`)
		whereArgs = append(whereArgs, tag, likeLiteral.Replace(tag)+"/%")
	}
	if titleClause, titleArgs := titleMatchClause(parsed.Text); titleClause != "" {
		where = append(where, "("+titleClause+")")
		whereArgs = append(whereArgs, titleArgs...)
	}

	// Exact tag matches rank before descendant (prefix) matches. The whole vector is packed into one
	// selected column (see rankExpr) so a cross-vault merge can order on it; its args come first.
	var rankCases []string
	var rankArgs []any
	for _, tag := range parsed.Tags {
		rankCases = append(rankCases, `CASE WHEN EXISTS (
	     SELECT 1 FROM tags t WHERE t.note_id = n.id AND t.tag = ? COLLATE NOCASE
	   ) THEN 0 ELSE 1 END`)
		rankArgs = append(rankArgs, tag)
	}
	if parsed.Text != "" {
		rankCases = append(rankCases,
			"CASE WHEN n.title = ? COLLATE NOCASE THEN 0 ELSE 1 END",
			titlePrefixRank,
		)
		rankArgs = append(rankArgs, parsed.Text, likeLiteral.Replace(parsed.Text)+"%")
	}

	// The packed integer has 53 exact bits in a float64. Each ranking
	// expression binds one argument. Drop both together so the remaining
	// filters and LIMIT keep their bindings, even with 52 tags plus text.
	const rankBits = 53
	if len(rankCases) > rankBits {
		rankCases, rankArgs = rankCases[:rankBits], rankArgs[:rankBits]
	}

	sql := `SELECT ` + searchColumns + `,
	   ` + "(" + rankExpr(rankCases) + ")" + flagPenaltyExpr() + ` AS rank_key
	 FROM notes n
	 WHERE ` + strings.Join(where, " AND ") + `
	 ORDER BY
	   rank_key,
	   n.mtime DESC,
	   n.id DESC
	 LIMIT ?`
	args := append(rankArgs, whereArgs...)
	args = append(args, limit)
	return sql, args
}

// BodyGroups parses a body query into OR-separated groups of AND terms — the same grammar as title
// search: an uppercase OR separates alternatives, an uppercase AND is the implicit default between
// terms. A note matches when any one group's terms are all present. "a b OR c" yields [[a b] [c]].
func BodyGroups(query string) [][]string {
	return splitOrGroups(query)
}

// bigramTokens encodes each overlapping pair of lowercased codepoints as one
// ASCII token. Hex preserves punctuation, spaces and all UTF-8 boundaries. A
// quoted phrase of those tokens matches only consecutive pairs in the body.
func bigramTokens(text string) string {
	text = strings.ToLower(text)
	var out strings.Builder
	out.Grow(5 * len(text)) // two hex bytes per input byte, twice, plus separators
	var pair [4 * utf8.UTFMax]byte
	_, next := utf8.DecodeRuneInString(text)
	for start := 0; next < len(text); {
		_, width := utf8.DecodeRuneInString(text[next:])
		if start != 0 {
			out.WriteByte(' ')
		}
		n := hex.Encode(pair[:], []byte(text[start:next+width]))
		out.Write(pair[:n])
		start, next = next, next+width
	}
	return out.String()
}

const (
	trigramTable = "notes_fts"
	bigramTable  = "notes_bigrams"
)

// Select one index for the whole expression so BM25 scores stay comparable
// across OR groups. Queries with any single character require a body scan.
func bodyFTSTable(groups [][]string) string {
	if len(groups) == 0 {
		return ""
	}
	table := trigramTable
	for _, terms := range groups {
		for _, term := range terms {
			switch utf8.RuneCountInString(term) {
			case 0, 1:
				return ""
			case 2:
				table = bigramTable
			}
		}
	}
	return table
}

// BodyQueryUsesFTS reports whether the index can answer every term.
func BodyQueryUsesFTS(query string) bool {
	return bodyFTSTable(BodyGroups(query)) != ""
}

// SearchBodyFTS ranks matches by BM25 relevance, then recency. The caller
// supplies line numbers and snippets after selecting the visible results.
func (s *Store) SearchBodyFTS(query SearchQuery, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 50
	}
	groups := BodyGroups(query.Text)
	table := bodyFTSTable(groups)
	if table == "" {
		return nil, nil
	}
	if table == bigramTable {
		for _, terms := range groups {
			for i, term := range terms {
				terms[i] = bigramTokens(term)
			}
		}
	}
	// Only table constants are interpolated. MATCH receives a bound expression.
	score := "bm25(" + table + ")" + flagPenaltyExpr()
	rows, err := s.runner().Query(
		`SELECT `+searchColumns+`, `+score+` AS bm25_rank
		 FROM `+table+` f
		 JOIN notes n ON n.id = f.rowid
		 WHERE `+table+` MATCH ? AND `+query.where()+`
		 ORDER BY bm25_rank, n.mtime DESC, n.id DESC
		 LIMIT ?`,
		ftsMatchExprGroups(groups), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSearchRows(rows)
}

// ftsMatchExprGroups builds an FTS5 MATCH expression from OR-separated groups of AND terms:
// ("a" AND "b") OR ("c"). Each term is wrapped as a quoted string (doubling any embedded quote) so
// user punctuation is never parsed as FTS5 query syntax; terms within a group join with AND and the
// groups join with OR.
func ftsMatchExprGroups(groups [][]string) string {
	ors := make([]string, 0, len(groups))
	for _, terms := range groups {
		quoted := make([]string, len(terms))
		for i, term := range terms {
			quoted[i] = `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
		}
		ors = append(ors, "("+strings.Join(quoted, " AND ")+")")
	}
	return strings.Join(ors, " OR ")
}

// SearchRefs returns indexed notes with search-only ranking/display metadata.
func (s *Store) SearchRefs() ([]SearchResult, error) {
	rows, err := s.db.Query(
		`SELECT n.id, n.kind, n.title, n.mtime, n.icon, n.flags,
		   COALESCE((
		     SELECT group_concat(tag, char(31))
		     FROM (SELECT tag FROM tags WHERE note_id = n.id ORDER BY tag)
		   ), '') AS tags
		 FROM notes n
		 WHERE n.kind IN ('note', 'journal')`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SearchResult
	for rows.Next() {
		var r SearchResult
		var tags, flags string
		if err := rows.Scan(&r.NoteID, &r.FileKind, &r.Title, &r.Mtime, &r.Icon, &flags, &tags); err != nil {
			return nil, err
		}
		r.Tags = splitTags(tags)
		r.Flags = splitTags(flags)
		out = append(out, r)
	}
	return out, rows.Err()
}

type NoteListOptions struct {
	ByCreation bool
	IDs        []int64
	Untagged   bool
	Limit      int
}

// ListNotes applies the filter and order before the limit. An explicit list of
// IDs can also name journals and keeps the first occurrence of each ID.
func (s *Store) ListNotes(opts NoteListOptions) ([]SearchResult, error) {
	from := `FROM notes n WHERE n.kind = 'note'`
	order := "n.mtime DESC, n.id DESC"
	var args []any
	if opts.IDs != nil {
		// Resolve a visit history in one snapshot without loading every title.
		ids, err := json.Marshal(opts.IDs)
		if err != nil {
			return nil, err
		}
		from = `FROM (SELECT value AS id, min(key) AS position FROM json_each(?) GROUP BY value) requested
		        JOIN notes n ON n.id = requested.id WHERE n.kind IN ('note', 'journal')`
		order = "requested.position"
		args = append(args, string(ids))
	} else if opts.ByCreation {
		// IDs encode creation order within each second. Scan the integer
		// primary key backwards so LIMIT can stop at the newest notes.
		// The (kind, mtime) index would require sorting every matching ID.
		from = "FROM notes n NOT INDEXED WHERE n.kind = 'note'"
		order = "n.id DESC"
	}
	if opts.Untagged {
		from += " AND NOT EXISTS (SELECT 1 FROM tags WHERE note_id = n.id)"
	}
	query := `SELECT ` + searchColumns + `, 0 AS rank_key ` + from + " ORDER BY " + order
	if opts.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, opts.Limit)
	}
	rows, err := s.runner().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSearchRows(rows)
}

func splitTags(value string) []string {
	if value == "" {
		return nil
	}
	tags := strings.Split(value, "\x1f")
	tags = slices.DeleteFunc(tags, func(tag string) bool { return tag == "" })
	if len(tags) == 0 {
		return nil
	}
	return tags
}
