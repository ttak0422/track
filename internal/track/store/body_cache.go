package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
)

// OpenSearchSnapshot pins one published version of the cache for the whole
// query, including snippets and read_state. A missing or uninitialized cache
// returns (nil, nil). Only the refresh process may create or migrate it.
func OpenSearchSnapshot(path, linkFormat string) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(path)+"?mode=ro&_pragma=busy_timeout(500)")
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, openedPath: path, tx: tx, searchSnapshot: true}
	ready, err := s.matchesSearchCache(linkFormat)
	if err != nil || !ready {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) matchesSearchCache(linkFormat string) (bool, error) {
	var version int
	if err := s.tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return false, err
	}
	if version > schemaVersion {
		return false, fmt.Errorf("index schema %d is newer than supported schema %d", version, schemaVersion)
	}
	if version < schemaVersion {
		return false, nil
	}
	var format string
	err := s.tx.QueryRow("SELECT value FROM index_state WHERE key='link_format'").Scan(&format)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return format == linkFormat, err
}

// IsSearchSnapshot identifies cached reads that must not combine a match
// from the last published index with a newer Markdown body.
func (s *Store) IsSearchSnapshot() bool { return s.searchSnapshot }

func (s *Store) CachedBody(id int64) (string, error) {
	var body string
	err := s.runner().QueryRow("SELECT body FROM notes_fts WHERE rowid=?", id).Scan(&body)
	return body, err
}

// ScanCachedBodies streams the saved Markdown in recency order for terms too
// short for either index. CROSS JOIN keeps notes on the outside of the loop:
// idx_notes_recency can stop at the page boundary without sorting all bodies.
// The Go predicate preserves Unicode case folding across AND/OR groups.
func (s *Store) ScanCachedBodies(limit int, match func(string) bool) ([]SearchResult, error) {
	rows, err := s.runner().Query(`SELECT ` + searchColumns + `, f.body
        FROM notes n CROSS JOIN notes_fts f ON f.rowid=n.id
        WHERE n.kind IN ('note','journal')
        ORDER BY n.mtime DESC, n.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchResult
	for rows.Next() {
		var r SearchResult
		var tags, flags, body string
		if err := rows.Scan(&r.NoteID, &r.FileKind, &r.Title, &r.Mtime, &r.Icon, &flags, &tags, &body); err != nil {
			return nil, err
		}
		if !match(body) {
			continue
		}
		r.Tags = splitTags(tags)
		r.Flags = splitTags(flags)
		out = append(out, r)
		if len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}
