package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
)

// Keyword is one entry in the auto-link dictionary: a note title that, written as [[title]], links to NoteID.
type Keyword struct {
	Term     string `json:"term"`
	NoteID   int64  `json:"note_id"`
	FileKind string `json:"file_kind"`
	Path     string `json:"path,omitempty"`
	Kind     string `json:"kind"`
}

// NoteRef is a lightweight reference to a note.
type NoteRef struct {
	NoteID   int64  `json:"note_id"`
	FileKind string `json:"file_kind"`
	// Vault is the registry name of the vault this reference lives in, filled by the serving layer
	// when it addresses more than one vault (empty for a single vault and for the unregistered
	// active one). It is the vault half of the (vault, id) identity a reference needs once ids can
	// repeat across vaults.
	Vault string `json:"vault,omitempty"`
	Path  string `json:"path,omitempty"`
	Title string `json:"title"`
	// Flags are the note's author-assigned markers from the implementation-defined closed set (ADR
	// 0074), as stored in the index. They ride on every note-list surface (backlinks, On-this-day,
	// hierarchy refs) so badges draw from vault metadata the same way SearchResult carries them.
	Flags []string `json:"flags,omitempty"`
}

// UpsertNote inserts or updates a note row and replaces its tags in a single transaction.
func (s *Store) UpsertNote(n *note.Note) error {
	return s.atomic(func(tx *sql.Tx) error {

		kind := n.Kind
		if kind == "" {
			kind = "note"
		}
		// Pages and records share kind "note" and a title namespace. Keep
		// their directory in the same snapshot as the title and body.
		bodyDir := kind
		if n.Path != "" {
			bodyDir = filepath.Base(filepath.Dir(n.Path))
		}
		if _, err := tx.Exec(
			`INSERT INTO notes (id, kind, body_dir, title, created, mtime, meta_mtime, body_version, meta_version, icon, flags)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   kind=excluded.kind, body_dir=excluded.body_dir, title=excluded.title, created=excluded.created, mtime=excluded.mtime, meta_mtime=excluded.meta_mtime,
		   body_version=excluded.body_version, meta_version=excluded.meta_version, icon=excluded.icon,
		   flags=excluded.flags`,
			n.ID, kind, bodyDir, n.Meta.Title, n.Meta.Created, n.Mtime, n.MetaMtime, n.Versions.Body, n.Versions.Metadata, n.Meta.Icon,
			// The index carries the normalized flags as one char(31)-joined column, the same separator
			// searchColumns splits on, so search can demote DEPRECATED notes and listings can badge them.
			strings.Join(n.Meta.Flags, "\x1f"),
		); err != nil {
			return err
		}

		// Publish both search indexes and the source text in this same transaction.
		if _, err := tx.Exec(`DELETE FROM notes_fts WHERE rowid = ?`, n.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO notes_fts (rowid, body) VALUES (?, ?)`, n.ID, n.Body); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO notes_bigrams (rowid, pairs) VALUES (?, ?)`, n.ID, bigramTokens(n.Body)); err != nil {
			return err
		}

		if _, err := tx.Exec(`DELETE FROM tags WHERE note_id = ?`, n.ID); err != nil {
			return err
		}
		// note.CollectTags owns tag flattening (sidecar tags plus inline #tags from the body), so the
		// index's tags table and the sidecar never disagree about what tags a note carries.
		for _, tg := range note.CollectTags(n.Meta, n.Body) {
			if tg == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO tags (note_id, tag) VALUES (?, ?)`, n.ID, tg); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(`DELETE FROM note_days WHERE note_id = ?`, n.ID); err != nil {
			return err
		}
		// note.ActivityDays owns which days a note surfaces on (journals none, created-day fallback), so the
		// index and the static-site export apply the same rule.
		for _, d := range note.ActivityDays(kind, n.Meta) {
			if d == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO note_days (note_id, day) VALUES (?, ?)`, n.ID, d); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(`DELETE FROM props WHERE note_id = ?`, n.ID); err != nil {
			return err
		}
		// note.CollectProps owns property flattening and typing (sidecar props plus inline body fields), so
		// the index, the web note view, and doctor all see the same values.
		for i, p := range note.CollectProps(n.Meta, n.Body) {
			if _, err := tx.Exec(`INSERT INTO props (note_id, key, value, type, line, ord) VALUES (?, ?, ?, ?, ?, ?)`,
				n.ID, p.Key, p.Value, p.Type, p.Line, i); err != nil {
				return err
			}
		}

		return nil
	})
}

// NoteProps returns a note's flattened properties as indexed: sidecar props first (line 0, sorted by
// key), then inline fields in body order, list items in written order.
func (s *Store) NoteProps(id int64) ([]note.Prop, error) {
	rows, err := s.runner().Query(`SELECT key, value, type, line FROM props WHERE note_id = ? ORDER BY line, key, ord`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []note.Prop
	for rows.Next() {
		var p note.Prop
		if err := rows.Scan(&p.Key, &p.Value, &p.Type, &p.Line); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteNote explicitly removes both FTS rows. Virtual tables cannot cascade.
func (s *Store) DeleteNote(id int64) error {
	return s.atomic(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM notes_fts WHERE rowid=?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM notes_bigrams WHERE rowid=?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM notes WHERE id=?`, id)
		return err
	})
}

// ReplaceLinks sets the outgoing links for srcID, ignoring self-links.
func (s *Store) ReplaceLinks(srcID int64, dstIDs []int64) error {
	return s.atomic(func(tx *sql.Tx) error {

		if _, err := tx.Exec(`DELETE FROM links WHERE src_id = ?`, srcID); err != nil {
			return err
		}
		for _, dst := range dstIDs {
			if dst == srcID {
				continue
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO links (src_id, dst_id) VALUES (?, ?)`, srcID, dst); err != nil {
				return err
			}
		}
		return nil
	})
}

// ExtRef is one outgoing cross-vault reference: the registered name of the target vault and the
// legacy title or explicit ID. TargetID is always scoped by Vault, never global.
type ExtRef struct {
	Vault    string `json:"vault"`
	Title    string `json:"title,omitempty"`
	TargetID int64  `json:"target_id,omitempty"`
}

// NewExtRef classifies a cross-vault key under the source vault's grammar once,
// at indexing time. A malformed explicit ID is unresolved, never a legacy title.
func NewExtRef(vault, key, format string) (ExtRef, bool) {
	id, explicit := link.ExplicitID(key, format)
	if explicit {
		if id == 0 {
			return ExtRef{}, false
		}
		return ExtRef{Vault: vault, TargetID: id}, true
	}
	return ExtRef{Vault: vault, Title: key}, true
}

// ReplaceExtLinks sets the outgoing cross-vault references for srcID.
func (s *Store) ReplaceExtLinks(srcID int64, refs []ExtRef) error {
	return s.atomic(func(tx *sql.Tx) error {

		if _, err := tx.Exec(`DELETE FROM ext_links WHERE src_id = ?`, srcID); err != nil {
			return err
		}
		for _, ref := range refs {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO ext_links (src_id, vault, title, target_id) VALUES (?, ?, ?, ?)`, srcID, ref.Vault, ref.Title, ref.TargetID); err != nil {
				return err
			}
		}
		return nil
	})
}

// ExtBacklinks returns the notes in THIS store that reference (one of vaultNames, title) across
// vaults, most recently updated first — the same ordering as Backlinks. A vault may be registered
// under exactly one name; the slice shape lets a caller pass none (no registration, no matches).
func (s *Store) ExtBacklinks(vaultNames []string, title string) ([]NoteRef, error) {
	return s.ExtBacklinksTo(vaultNames, title, 0)
}

// ExtBacklinksTo unions title and typed-ID backlinks without reinterpreting stored
// title keys. The target's ID is always paired with its registered vault name.
func (s *Store) ExtBacklinksTo(vaultNames []string, title string, targetID int64) ([]NoteRef, error) {
	if len(vaultNames) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(vaultNames)), ",")
	args := make([]any, 0, len(vaultNames)+3)
	for _, name := range vaultNames {
		args = append(args, name)
	}
	args = append(args, title, targetID, targetID)
	rows, err := s.runner().Query(
		`SELECT DISTINCT n.id, n.kind, n.title, n.flags
		 FROM ext_links e JOIN notes n ON n.id = e.src_id
		 WHERE e.vault IN (`+placeholders+`) AND ((e.title = ? AND e.target_id = 0) OR (? > 0 AND e.target_id = ?))
		 ORDER BY n.mtime DESC, n.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNoteRefs(rows)
}

// Keywords returns the full auto-link dictionary (note titles).
func (s *Store) Keywords() ([]Keyword, error) {
	rows, err := s.runner().Query(
		`SELECT k.term, k.note_id, n.kind, k.kind
		 FROM keywords k JOIN notes n ON n.id = k.note_id
		 WHERE n.kind IN ('note', 'journal') ORDER BY n.id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Keyword
	for rows.Next() {
		var k Keyword
		if err := rows.Scan(&k.Term, &k.NoteID, &k.FileKind, &k.Kind); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// LinkKeywords returns the read dictionary for body links. Generated ID keys
// are separate from titles; callers should keep using Keywords for title completion.
func (s *Store) LinkKeywords(format string) ([]Keyword, error) {
	kws, err := s.Keywords()
	if err != nil || format != link.IDFormat {
		return kws, err
	}
	notes, err := s.AllNotes()
	if err != nil {
		return nil, err
	}
	// Reject namespace collisions even in long-lived processes whose config was
	// loaded before a sidecar edit. Never let a title override an explicit ID.
	for _, k := range kws {
		if _, explicit := link.ExplicitID(k.Term, format); explicit || strings.Contains(k.Term, ":id:") {
			return nil, fmt.Errorf("link_format id-v1 reserves id: targets; rename title %q", k.Term)
		}
	}
	for _, n := range notes {
		if n.FileKind == "note" || n.FileKind == "journal" {
			kws = append(kws, Keyword{Term: link.IDKey(n.NoteID), NoteID: n.NoteID, FileKind: n.FileKind, Kind: "id"})
		}
	}
	return kws, nil
}

// ResolveLink resolves a body-link key using the SOURCE vault's link format.
// An explicit missing/malformed ID never falls back to a title lookup.
func (s *Store) ResolveLink(key, format string) (NoteRef, bool, error) {
	id, explicit := link.ExplicitID(key, format)
	if !explicit {
		return s.ResolveTerm(key)
	}
	// A source opting in must not hijack a pre-existing remote literal title
	// such as [[work:id:123]]. Report the ambiguity at point of use instead of
	// requiring every registered vault to be online during local configuration.
	if literal, found, err := s.ResolveTerm(key); err != nil {
		return NoteRef{}, false, err
	} else if found {
		return NoteRef{}, false, fmt.Errorf("ambiguous explicit ID %q: target vault also has literal title %q on note %d; rename that title before using this ID link", key, literal.Title, literal.NoteID)
	}
	if id == 0 {
		return NoteRef{}, false, nil
	}
	return s.NoteByID(id)
}

// NoteByID looks up an identity independently of the wiki target namespace.
func (s *Store) NoteByID(id int64) (NoteRef, bool, error) {
	var ref NoteRef
	err := s.runner().QueryRow(`SELECT id, kind, title FROM notes WHERE id = ? AND kind IN ('note', 'journal')`, id).Scan(&ref.NoteID, &ref.FileKind, &ref.Title)
	if isNoRows(err) {
		return NoteRef{}, false, nil
	}
	if err != nil {
		return NoteRef{}, false, err
	}
	return ref, true, nil
}

// ResolveTerm finds the note a title points to. Duplicate titles resolve to the lowest id — the one
// doctor's duplicate-title repair keeps — so resolution is deterministic across rebuilds instead of
// riding on SQLite's unordered LIMIT 1.
func (s *Store) ResolveTerm(term string) (NoteRef, bool, error) {
	var ref NoteRef
	err := s.runner().QueryRow(
		`SELECT k.note_id, n.kind, n.title
		 FROM keywords k JOIN notes n ON n.id = k.note_id
		 WHERE k.term = ? AND n.kind IN ('note', 'journal')
		 ORDER BY n.id LIMIT 1`,
		term,
	).Scan(&ref.NoteID, &ref.FileKind, &ref.Title)
	if err != nil {
		if isNoRows(err) {
			return NoteRef{}, false, nil
		}
		return NoteRef{}, false, err
	}
	return ref, true, nil
}

// Backlinks returns notes that link to the given note id, most recently updated first — the one
// ordering every note-list surface shares (see sortRefs in webui and the static bundle).
func (s *Store) Backlinks(id int64) ([]NoteRef, error) {
	return s.BacklinksPage(id, -1, 0)
}

// BacklinksPage limits incoming links in the same stable order as Backlinks.
// SQLite treats a negative limit as unbounded.
func (s *Store) BacklinksPage(id int64, limit, offset int) ([]NoteRef, error) {
	rows, err := s.runner().Query(
		`SELECT n.id, n.kind, n.title, n.flags
		 FROM links l JOIN notes n ON n.id = l.src_id
		 WHERE l.dst_id = ? ORDER BY n.mtime DESC, n.id LIMIT ? OFFSET ?`,
		id, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNoteRefs(rows)
}

// NotesOnDay returns the notes active (created or updated) on the given local calendar day, most
// recently updated first — the shared note-list order, so a calendar cell's visible titles and the day
// page it opens read identically.
func (s *Store) NotesOnDay(day string) ([]NoteRef, error) {
	rows, err := s.runner().Query(
		`SELECT n.id, n.kind, n.title, n.flags
		 FROM note_days d JOIN notes n ON n.id = d.note_id
		 WHERE d.day = ? ORDER BY n.mtime DESC, n.id`,
		day,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNoteRefs(rows)
}

// AllNotes returns every note as a NoteRef, ordered by id.
func (s *Store) AllNotes() ([]NoteRef, error) {
	rows, err := s.runner().Query(`SELECT id, kind, title, flags FROM notes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNoteRefs(rows)
}

// NoteVersions reads the body and metadata versions from the same snapshot.
func (s *Store) NoteVersions() (map[int64]note.FileVersions, error) {
	rows, err := s.runner().Query(`SELECT id, body_version, meta_version FROM notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := map[int64]note.FileVersions{}
	for rows.Next() {
		var id int64
		var v note.FileVersions
		if err := rows.Scan(&id, &v.Body, &v.Metadata); err != nil {
			return nil, err
		}
		versions[id] = v
	}
	return versions, rows.Err()
}

// NoteMtimes maps note ids to body timestamps in Unix seconds.
func (s *Store) NoteMtimes() (map[int64]int64, error) {
	return s.mtimeColumn("mtime")
}

// NoteMetaMtimes maps note id to the stored sidecar mtime (0 when the note had no sidecar), used by
// the indexer to detect sidecar-only changes such as a synced tag edit.
func (s *Store) NoteMetaMtimes() (map[int64]int64, error) {
	return s.mtimeColumn("meta_mtime")
}

func (s *Store) mtimeColumn(column string) (map[int64]int64, error) {
	rows, err := s.runner().Query(`SELECT id, ` + column + ` FROM notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[int64]int64)
	for rows.Next() {
		var id, mtime int64
		if err := rows.Scan(&id, &mtime); err != nil {
			return nil, err
		}
		out[id] = mtime
	}
	return out, rows.Err()
}

// IndexedLinkFormat is the body-link grammar used by the last complete rebuild.
func (s *Store) IndexedLinkFormat() (string, error) {
	var format string
	err := s.runner().QueryRow(`SELECT value FROM index_state WHERE key = 'link_format'`).Scan(&format)
	if isNoRows(err) {
		return "", nil
	}
	return format, err
}

func (s *Store) SetIndexedLinkFormat(format string) error {
	_, err := s.runner().Exec(`INSERT INTO index_state (key,value) VALUES ('link_format',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, format)
	return err
}
