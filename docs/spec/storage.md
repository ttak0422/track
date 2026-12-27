# Storage Specification

This document describes the current on-disk data model.

## Vault

Track defaults to `$HOME/track`. To select a different directory, use the platform user configuration file.

```yaml
vault_dir: ~/track
```

The default location is `~/.config/track/config.yml` on XDG-style systems, `~/Library/Application Support/track/config.yml` on macOS, or the platform user config equivalent. `TRACK_CONFIG` may point at another config file for tests and one-off runs. `TRACK_VAULT` overrides `vault_dir` only for tests and one-off commands.

With a `vaults:` registry, the active vault is named rather than pathed: `default_vault: <name>` picks one of the registered vaults, and `vault_dir` is refused — the path is written once, under `vaults:`. Without a registry there are no names, so `vault_dir` gives the path directly and must be absolute (or start with `~/`). When neither sets a vault, track defaults to `$HOME/track` (ADR 0015). Precedence is `TRACK_VAULT` > `default_vault`/`vault_dir` > `$HOME/track`. The fixed, conventional default is low-risk; tests must still set `TRACK_VAULT` (or `HOME`) to a temp path so they never write to a real `$HOME/track`.

Only `track init` creates the vault skeleton. The normal vault-opening path refuses a missing directory and refuses a populated directory that is not a vault (ADR 0063), so a typo or an unmounted path is not scaffolded implicitly. `track init` creates `page/`, `record/`, `journal/`, `assets/`, `template/`, `data/`, and `.track/notes/`; it is idempotent. Other kind directories are created lazily inside an existing vault as notes are written.

Notes are markdown files under managed vault directories and are named by note id:

```text
<vault>/page/<id>.md
<vault>/record/<id>.md
```

The first supported extension is `.md`; newly created notes use that extension.

Regular note ids are `Unix seconds * 1000 + same-second sequence`, preserving chronological sort order while allowing multiple notes per second. Journal notes use `yyyyMMdd` ids:

```text
<vault>/journal/yyyyMMdd.md
```

A day with note activity always has a journal, unless the vault turns journals off (`journal: false`, see below): indexing a note (creating or editing it through the CLI or editor LSP) ensures that day's journal exists, so the journal is the day's aggregation hub. The auto-created journal uses the configured journal template (`journal_template`, builtin `journal` when unset). Journals roll up into `journal/<yyyyMM>.md` and `journal/<yyyy>.md` summaries, and are excluded from activity tracking (see `note_days` below).

Template files live under `template/` and use a template-specific extension:

```text
<vault>/template/<id>.template.md
```

A file path is derived from its kind and id, so paths are not stored in the SQLite cache. Pages and records share the logical file kind `note`. Their directories distinguish them. Legacy vaults continue to use `note/` until migrated with `track migrate-v1`. Mixing layouts is invalid. See [ADR 0087](../adr/0087-v1-documents-and-workspace.md).

Media for every note kind lives in a single top-level `assets/` directory, and a note references it with the document-relative path `../assets/<file>`. Metadata uses `assets/<file>`. Readable aliases have a sibling assets link to the same directory. The canonical layout is

```text
<vault>/assets/<file>
```

Assets are part of the authoritative vault (back them up like note bodies), but they are not notes: the note scanner walks only the document directories and `journal/`, so the sibling `assets/` directory is never indexed or flagged by `track doctor`. `track asset import`/`track asset dir` and the `internal/track/asset` engine package manage this storage; see ADR 0016.

Templates are not notes and must not appear in note search or link resolution. When template expansion gains executable substitutions, track will validate the template content and require a first-use trust step keyed by the template content hash, similar to `mise trust`.

Template files begin with a template directive and then contain the markdown body to render:

```markdown
<!-- track-template
name: daily
-->
# {{ title }}
```

The directive names the template for `track template open --name <name>` and `track new/open/journal --template <name>`.
It is stripped from generated notes. Current substitutions are safe built-ins only: `{{ title }}`, `{{ id }}`, `{{ date }}`, and `{{ kind }}`.
See [templates.md](templates.md) for the current template behavior.

## Track Directory

Authoritative track-owned vault data lives under:

```text
<vault>/.track/
```

Current contents:

```text
<vault>/.track/config.yml
<vault>/.track/notes/<id>.yaml
<vault>/.track/comments/<id>.json
<vault>/.track/sources/<id>/<version>/
<vault>/.track/trash/
```

The optional `.track/config.yml` carries document settings such as `properties`, `icons`, date formats,
default templates, `capture_inbox`, `archive_note`, `web.home`, `link_format` and `extensions`.
Indexing creates daily journals by default. Use `journal: false` when a vault should have no
daily journals, for example a public documentation repository.

`.track/notes/` contains versioned sidecar metadata. Passage threads live in `.track/comments/`.
New source selections record `repeated_context: true` when the quote and its bounded context
occur more than once in the saved body. Original offsets still identify the selected copy in
that version. After an edit, a single surviving copy cannot prove which copy it was. Older
selections lack this evidence and keep the previous unique-match behavior until reattached.

Source versions have their own immutable records in `.track/sources/`. Only an explicit deletion
with `track rm` moves a document to `.track/trash/`. Index reconciliation leaves a missing body's
sidecar in place so `track doctor` can report it as an orphan.

The rebuildable SQLite index is a cache outside the vault. By default it lives under the platform user cache directory:

```text
<user-cache>/track/<vault-key>/index-v<schema>.db
```

`TRACK_CACHE_DIR` overrides the `track` cache directory for tests and one-off runs. The CLI is the only resolver of the cache location: the Neovim plugin delegates the database location to the CLI, so processes with the same index schema share one physical database. The filename includes the SQLite schema version (currently `index-v16.db`): an older CLI rebuilding its unversioned `index.db` or another schema version cannot replace a newer CLI's cache. Older cache files are left untouched; the new version builds its own index from the authoritative vault files.

Environment overrides use the `TRACK_` prefix. `TRACK_CACHE_DIR` sets `cache_dir`, `TRACK_CAPTURE_INBOX` sets `capture_inbox`, and `TRACK_VAULTS_<NAME>` sets one entry of the `vaults:` registry. Each variable sets exactly the thing it names — a `TRACK_VAULTS_` entry adds one vault, or replaces the same-named one, and never displaces the rest of the registry. The rule spans both config files, which works because their key namespaces are disjoint by construction: a key in the wrong file is a hard error (ADR 0050).

An environment vault name comes from the suffix, lowercased with `_` mapped to the dash a vault name uses — `TRACK_VAULTS_TRACK_HELP` registers `track-help`. The mapping round-trips because an environment variable name cannot hold a dash and a vault name cannot hold an underscore. Everything else about the entry is validated exactly as a configured one: the path must be absolute, and a vault still gets exactly one name.

This is how a checkout carries a vault. The registry is machine state and a synced or cloned vault must never introduce vault paths (ADR 0051), so a repository cannot register itself — but the shell entering that checkout can, on the user's behalf: a devshell hook, a Makefile, or a direnv `.envrc` the user allowed. Registering is not selecting: the active vault is untouched, so commands still read and write the user's own vault while the checkout's is reachable by name (`--vault`, `[[name:title]]`, cross-vault search, and a per-vault LSP client).

Two variables sit outside the rule because neither names a key: `TRACK_CONFIG` is the config file itself, and `TRACK_VAULT` selects the active vault by path.

There is no key for the database path itself. The index is derived from the vault path (`<cache-dir>/<vault-key>/index-v<schema>.db`), so relocating it means moving the whole cache with `cache_dir`/`TRACK_CACHE_DIR` — a single named file could not serve the vaults a registry holds.

Cross-vault references live in each source vault's own index as `ext_links` rows. Legacy title targets use `(vault name, title)`; explicit ID targets in `id-v1` use `(vault name, target_id)` with an empty title. An ID is never treated as globally unique: its vault namespace remains part of every external edge. Inbound cross-vault backlinks scan the other registered vaults' databases for rows naming this vault and either its note title or its typed ID.

Configuration ownership is split (ADR 0050): the machine config file can also set `cache_dir` and accepts the ignored legacy keys `web.theme` and `web.colors_path`; everything about note semantics — `extensions`, `date_format`, `journal_date_format`, and the rest — lives in the vault config `<vault>/.track/config.yml`. Both files reject keys that belong to the other, so a synced vault can never redirect where this machine reads and writes. Environment values override the matching file values, but normal configuration should live in the files.

The vault path is canonicalized (symlinks resolved, made absolute) before use. A symlinked vault — for example `~/track` pointing at a cloud-synced `~/OneDrive/track` — therefore resolves to one stable path, so the `<vault-key>` cache key stays the same no matter which path the CLI is invoked through.

## Note Metadata

### Editor views are not vault storage

On Linux and macOS the Neovim plugin defaults `TRACK_EDITOR_VIEW` to
`stdpath("cache")/track/editor`. An explicit environment value takes precedence.
The root must be absolute and outside known vault and sync roots. `track editor-view` builds readable symlinks there; `track editor-path`
returns a canonical `path` and separate `editor_path`. A versioned private manifest owns
the mapping. On rename the publisher validates the old symlink and its target,
publishes the new title, then retires the old spelling. A same-ID Page/Record move
can retarget an intact symlink once the previous file is gone. The plugin keeps the
buffer and reconnects its LSP identity. Never sync or snapshot aliases, copy their
contents back, or use the aliases as durable link targets. See the
Searching notes help page for setup, save guards and unsupported-writer limitations.

Naming version 1 preserves authored Unicode without normalization. It replaces control
characters, Unicode format characters and `/\<>:"|?*` with `_`, trims surrounding
whitespace and trailing dots/spaces, substitutes `Untitled` when empty, and prefixes
leading-dot or Windows device names with `_`. Only the title is truncated, at a UTF-8
boundary, to keep the full `--<id><extension>` suffix within a 240-byte component and
3,800-byte complete-path budget. Vault and kind directories separate namespaces;
manifest ownership and filesystem checks reject unexpected occupants rather than
shortening IDs or overwriting paths. Known sync-directory components are rejected,
but choosing a genuinely nonsynced location remains the operator's responsibility.

`link_format: id-v1` is a separate vault-owned opt-in for stable-ID body references;
the default remains title-based. It does not change the canonical filename or sidecar
identity. See [links.md](links.md) for the namespace and compatibility contract.

Metadata is separate from the markdown note body. Paths are derived from file kind and id rather than stored in the SQLite cache. A regular note, a journal, and a template use these forms:

```text
<vault>/page/1000.md
<vault>/journal/20260811.md
<vault>/template/1000.template.md
```

The sidecar for the regular note is:

```text
<vault>/.track/notes/1000.yaml
```

Metadata example:

```yaml
version: 3
title: リンク
tags:
  - zettel
created: 2026-05-24
days:
  - 2026-05-24
  - 2026-06-22
```

Fields:

- `version` records the metadata format. Readers accept versions 1 through 12. Editing preserves the existing version or raises it to support new fields. For example, `days` needs version 3 and `flags` needs version 10.
- `title`: note title and the link keyword. This sidecar field is authoritative.
- `tags`: note tags.
- `created`: creation date string. The current format is `YYYY-MM-DD`.
- `slug`: pins this note's published address. The static export normally derives a slug from the note id, so a note that already has a public URL under a different id — one imported from a published directory — would move; setting `slug` freezes the address it is already reachable at. Empty (the usual case) derives it as before.
- `days`: sorted, deduplicated set of local calendar days the note was created or updated on (`YYYY-MM-DD`). A day is stamped whenever the note is touched: a track mutation command stamps it via single-note reindex, and a direct editor/external edit is stamped during the mtime-divergence scan in `RefreshIfStale`. This is the authoritative activity record used by `track agenda` to answer "which notes were worked on that day". Sidecars predating the field have no `days`; the index then falls back to `created` so the note still appears on the day it was made.
- `flags`: author-assigned markers from the implementation-defined closed set (ADR 0074), stored normalized — trimmed, uppercased, deduplicated, and sorted. The set is strictly closed; an unknown value is rejected at write time. `DEPRECATED` adds a stamp, a list badge and a search-rank demotion. `CONFIDENTIAL` labels a note without changing its publication scope. The [optional site export check](export.md#publication-scope-and-flag-checks) can reject a selection containing that label.

Readers reject unsupported metadata versions.
If a sidecar is missing, the current parser can still read the legacy trailing `<!--track ... -->` metadata block for compatibility, but new writes must use sidecar metadata.

The markdown body is plain content. It may be empty or contain any headings, including a leading H1. Parsing and reindexing never derive or reconcile the title from the body; title changes must go through create/open/journal/append metadata writes, `track rename`, or LSP rename.

A rename rewrites every `[[old title]]` in the vault as part of the operation, so no record of past titles is kept. A link the rewrite could not reach — one in another vault, or one written by hand afterwards — surfaces as an ordinary unresolved-link diagnostic; the old title is not stored anywhere, so it is also free for a new note immediately.

## SQLite Index

The SQLite index is derived state.
It can be rebuilt from markdown note files and sidecar metadata.
The indexer scans the top-level document directories and `journal/` directories only, matching the file-kind rules above.
Bulk indexing skips invalid note filenames (including sync conflict copies), malformed sidecar or
legacy metadata, and unsupported metadata versions while continuing with valid files. Each skipped
file emits a warning to stderr with its path and reason; `track reindex` also includes a `skipped`
count when nonzero. Conflict copies are never imported automatically. A present note that fails to
parse keeps any previously indexed row and links until it can be read again; a fresh index omits it.
Skipped files are not rewritten. `track doctor` provides read-only diagnosis of stray files and
unreadable sidecars. Filesystem access, directory, database, and metadata write failures remain fatal;
the lazy absence of a document directory or `journal/` is still allowed. The CLI applies this policy
through `Full` and `RefreshIfStale`; an explicit single-note read or update still returns parse errors.
SQLite `PRAGMA user_version` stores the database schema version and is independent from sidecar metadata versions.

Version 15 adds a bigram index and an index on descending modification time and ID. It stores each document's ID, file kind, title, creation date, body `mtime`,
sidecar `meta_mtime`, icon and normalized `flags` in `notes`. Search uses the flags to demote
`DEPRECATED` notes. Both mtimes stay in Unix seconds. `RefreshIfStale` compares separate `body_version` and `meta_version` values derived from each file's parent directory, nanosecond modification time, size, device and inode. This detects same-second changes and atomic replacements without reading every body on an unchanged vault. A same-size in-place edit that preserves the exact timestamp can still require `track reindex --full`.

`tags` stores the note's tags, `links` stores computed directed links between notes, and `ext_links` stores outgoing cross-vault references with a vault namespace and separate title/typed-ID target fields. `index_state` records the source link format, so changing `link_format` invalidates computed edges even if body mtimes are unchanged. The `body_keywords` view adds typed keys only in `id-v1`; title uniqueness checks continue to use the unchanged title dictionary.

`note_days` stores the local activity days for each non-journal note, mirrored from sidecar `days` and falling back to `created` for older sidecars. `props` stores flattened typed properties from sidecars and inline `key::` body fields; list values retain their order.

The `keywords` view exposes non-empty note titles for keyword resolution and link highlighting.

`notes_fts` stores the parsed text once and indexes overlapping trigrams.
`notes_bigrams` is a contentless FTS5 index with delete support. Go lowercases
the text and hex-encodes each adjacent pair of Unicode code points as a
separate token, preserving spaces and punctuation inside the pairs. A phrase
of consecutive tokens represents one longer term. Both indexes use the note
ID as rowid and change in the same transaction as the note.

One search uses a single index for comparable BM25 scores across its OR
groups. A two-character term selects bigrams, otherwise trigrams suffice.
A one-character term anywhere in the query forces a scan of `notes_fts`
content ordered by `mtime` and ID, both descending. The additional index
increases cache size and build cost. Older caches are left intact.

The exact columns, indexes, foreign keys, and virtual-table definition live in [`internal/track/store/schema.go`](../../internal/track/store/schema.go). Keeping the specification at the model level avoids duplicating that DDL here.

Ordinary connections use WAL mode, foreign keys and a five-second busy timeout.
`search --cached` opens an existing database read-only with a 500 ms busy
timeout. It holds a read transaction across ranking, snippet extraction and
read status. It does not rebuild the schema or audit every sidecar. Paths
are derived from the vault layout, file kind and note ID.

Because the index is a rebuildable cache, a schema bump normally selects a fresh versioned filename and needs no migration. For a directly opened older database, when `Open` finds an older `user_version`, it drops the existing tables and views and re-applies the schema in place. Before an index-dependent CLI or LSP operation uses a fresh cache, initialization checks for the completed `index_state.link_format` row and performs a full rebuild when it is absent. Cold builders serialize through a schema-scoped initialization lock. This also finishes an interrupted initial build without stamping historical notes as newly edited. Later `RefreshIfStale` calls reconcile changes normally.

## Deletion

During a full reindex, notes missing from the filesystem are removed from the SQLite index only. Their sidecar metadata remains at `.track/notes/<id>.yaml`; with no matching markdown file, `track doctor` reports it as an `orphan_sidecar`. Reconciliation does not move the sidecar or write a file in `.track/trash/`; file moves are reserved for explicit commands such as `track rm` and `doctor --fix`.

When the scan finds no note files at all while the index still lists several notes, the reindex refuses to reconcile: an unmounted or unreadable vault must fail loudly rather than silently empty the index. A small floor keeps legitimate cases working — emptying a tiny vault (down to `track rm` of its last file) still reconciles — so the refusal fires only when a populated index would be wiped wholesale. If the notes really are gone, `track reindex` resets the database and rebuilds from what is on disk.

Run `track doctor` when a vault may be only partially synced: it reports orphan sidecars (and other divergence) read-only, so a sync gap is not silently treated as a deletion. See [agent-workflows.md](agent-workflows.md) and ADR 0014.

## Local backup archives

[`track backup`](backup.md) writes canonical vault files as a checked tar.gz archive,
including bodies, sidecars, assets, data, configuration and retained history.
Use an independent destination outside the vault; this does not verify remote sync
completion or provide an atomic filesystem snapshot.

## Durability: do not delete `.track/notes/`

The vault and cache hold two very different kinds of data:

- `.track/notes/<id>.yaml` are the **authoritative** per-note metadata sidecars. The markdown body is content only; `title`, `tags`, `created`, `days` and properties live in the sidecar and cannot be reconstructed from the `.md` file.
- The SQLite index under the cache directory is **rebuildable**. The notes on disk are the source of truth; `track reindex --full` resets the schema in a SQLite write transaction and regenerates its rows from them. It never unlinks the database, WAL or SHM while other processes may hold connections open. Existing readers retain their WAL snapshot and see the new schema after their transaction ends. A newer-than-supported schema is refused rather than downgraded. Manual cache removal requires first stopping every Track process using that cache; never remove `.track/` from the vault.

Deleting `.track/notes/` is therefore irrecoverable data loss. Treat it like `.git`: keep it under version control and back it up alongside the note bodies.

track does **not** reconstruct lost metadata from the note body, because rebuilding a sidecar from the `.md` alone would silently drop tags and properties while appearing to succeed. The `track doctor --fix` repair is deliberately limited to restoring *structure and identity*, never inventing content: a missing sidecar is recreated with a placeholder `Untitled N` title, an orphan sidecar's markdown is recreated empty, a duplicate title is renumbered, and a stray conflict copy is imported as a new note. It never recovers the original title, tags, or properties — a backup of `.track/notes/` is still the only way to get those back. See ADR 0014 for the health-check and repair model.

## Preserved source versions

`.track/sources/<note-id>/<sha256>/record.json` stores an immutable UTF-8 body and
its source or derivation metadata (schema 1). If an original file was supplied,
`original` in that directory stores its exact bytes, with its filename and SHA-256
in the record. This is authoritative data, independent of SQLite.
Back it up with the vault. Existing notes require no migration.

Version paths retain a stable owning note ID; deduplication spans the vault. Source
identity includes the original location, media type, body hash and optional original hash; derived identity includes
the sorted unique input `(note_id, version)` references, method, exact settings
identifier, format and explicit regeneration key. Repeating an identity reuses the
existing record and its owning note ID, without modifying the requested working note.
Legacy duplicate paths remain readable; saves validate all matching copies and return
the smallest owner ID. Missing owners, missing record files and corrupt matching records
fail explicitly. Entirely removed version directories cannot be detected by the scan.
The `.save.lock` advisory process lock serializes the owner scan and publication;
do not remove or replace this file while writers run. Each version directory is
published atomically after verification.
Unfinished `.pending-*` directories are ignored, and corrupt versions return errors.
No retention limit or automatic cleanup is applied. See ADR 0077.

## Compatibility with earlier vaults

Track accepts the inactive vault settings `gen`, `gen_keep` and `queries` and the machine setting
`agents`. Metadata edits preserve unrecognized sidecar fields as extension data. Rebuilding the
cache leaves those fields and any private history files in the vault intact. [Backups](backup.md)
include that history. The Web reader and published snapshots exclude the history directories.

A document's Markdown remains searchable and exportable, including old code blocks. See
[code fence export](export.md#code-fences) before sharing and
[Upgrading older workflows](../help/note/1785024003000.md#upgrading-older-workflows) for migration steps.
