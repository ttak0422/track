package store

import "github.com/ttak0422/track/internal/track/config"

// schemaVersion is bumped whenever the DDL below changes in a way that requires a rebuild.
// The schema is applied once when the database is fresh.
// 5: both the tasks table (task states) and the embeddings table (similar-notes) are present; each
// landed independently as "4", so any existing v4 database is missing one of them.
// 6: notes.meta_mtime records the sidecar file's mtime so RefreshIfStale also detects sidecar-only
// changes (a tag or title edit synced from another machine never touches the note body's mtime).
// 7: ext_links records outgoing cross-vault references ([[vault:title]]) as (vault, title) string keys.
// 8: the embeddings table is gone with the semantic related-notes feature (ADR 0056); the schema is
// rebuilt rather than migrated, so the bump is what drops it from an existing database.
// 9: notes.seen_at / notes.read_at carry the shared reading milestones (sidecar seen_at/read_at as
// unix seconds), so every listing can draw NEW/read badges from vault metadata instead of per-browser
// localStorage state.
// 10: notes.flags carries the note's normalized flags (sidecar flags joined with char(31)), so search
// can demote DEPRECATED notes and every listing can badge them from vault metadata.
// 11: index_state records link format; ext_links separates typed IDs from legacy titles.
// 12: retire the task table and reading milestones.
// 13: include relative Markdown references in the link graph.
// 14: track body and sidecar file versions independently of ranking timestamps.
// 15: index overlapping character pairs and order cached bodies by recency.
// 16: distinguish page, record and journal bodies before limiting search results.
const schemaVersion = config.IndexSchemaVersion

// schemaSQL defines a rebuildable SQLite index, not the primary source of truth.
// Notes and sidecar metadata on disk are authoritative; this database caches keyword rows and computed links for fast lookup.
// notes.mtime stays in Unix seconds. Cache refreshes compare the file versions.
const schemaSQL = `
CREATE TABLE index_state (key TEXT PRIMARY KEY, value TEXT NOT NULL);

CREATE TABLE notes (
  id         INTEGER PRIMARY KEY,
  kind       TEXT NOT NULL DEFAULT 'note',
  body_dir   TEXT NOT NULL DEFAULT 'note',
  title      TEXT NOT NULL DEFAULT '',
  created    TEXT,
  mtime      INTEGER NOT NULL DEFAULT 0,
  meta_mtime INTEGER NOT NULL DEFAULT 0,
  body_version TEXT NOT NULL DEFAULT '',
  meta_version TEXT NOT NULL DEFAULT '',
  icon       TEXT NOT NULL DEFAULT '',
  flags      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_notes_kind_mtime ON notes(kind, mtime);
CREATE INDEX idx_notes_recency ON notes(mtime DESC, id DESC);

CREATE TABLE tags (
  note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  tag     TEXT NOT NULL,
  PRIMARY KEY (note_id, tag)
);
CREATE INDEX idx_tags_tag ON tags(tag);

CREATE TABLE links (
  src_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  dst_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  PRIMARY KEY (src_id, dst_id)
);
CREATE INDEX idx_links_dst ON links(dst_id);

-- ext_links keeps legacy title keys and explicit target IDs separate. Every target
-- ID is scoped by vault; changing a source config cannot reinterpret an existing row.
CREATE TABLE ext_links (
  src_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  vault  TEXT NOT NULL,
  title  TEXT NOT NULL DEFAULT '',
  target_id INTEGER NOT NULL DEFAULT 0,
  CHECK ((target_id = 0) OR (target_id > 0 AND title = '')),
  PRIMARY KEY (src_id, vault, title, target_id)
);
CREATE INDEX idx_ext_links_target ON ext_links(vault, title, target_id);

CREATE TABLE note_days (
  note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  day     TEXT NOT NULL,
  PRIMARY KEY (note_id, day)
);
CREATE INDEX idx_note_days_day ON note_days(day);

-- props holds a note's flattened typed properties: sidecar props (line = 0) and inline "key:: value"
-- body fields (line = 1-based). A list value is one row per item; ord preserves flattened order so a
-- list reads back in the order it was written.
CREATE TABLE props (
  note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL,
  type    TEXT NOT NULL,
  line    INTEGER NOT NULL DEFAULT 0,
  ord     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_props_note ON props(note_id);
CREATE INDEX idx_props_key ON props(key, value);

CREATE VIEW keywords AS
  SELECT title AS term, id AS note_id, 'title' AS kind FROM notes WHERE title <> '';

-- Typed keys are an additional body-link grammar, not title aliases. Keep the
-- title dictionary unchanged for uniqueness checks, searches and legacy callers.
CREATE VIEW body_keywords AS
  SELECT term, note_id, kind FROM keywords
  UNION ALL
  SELECT 'id:' || id AS term, id AS note_id, 'id' AS kind FROM notes
  WHERE (SELECT value FROM index_state WHERE key = 'link_format') = 'id-v1';

-- A single copy of the parsed Markdown serves trigram search and single-character scans.
CREATE VIRTUAL TABLE notes_fts USING fts5(body, tokenize='trigram');

-- Go encodes adjacent characters as ASCII terms. Keep token positions for phrase
-- matches and document lengths for BM25, with no second copy of the text.
CREATE VIRTUAL TABLE notes_bigrams USING fts5(pairs, tokenize='ascii', content='', contentless_delete=1);
`
