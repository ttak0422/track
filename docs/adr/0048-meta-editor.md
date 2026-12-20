# 0048. Metadata editor: one canonical YAML document, one validated apply path

Status: Accepted

## Context

Note metadata includes tags, cover images and typed properties. A single editable
document keeps title changes and field validation consistent across clients.

## Decision

- **One canonical editable document.** A note's user-editable metadata — `title`, `tags`,
  `description`, `image`, `props` — is one YAML document (`note.MetaDoc`). Non-editable sidecar
  fields (created, days) never appear in the document and carry over untouched; the
  document is a projection of the sidecar for editing, not a second store.
- **A changed title is a rename, through the existing rename path.** The title is a link keyword,
  so applying a document whose title differs routes through `rename.Do` — the engine rename
  extracted from `track rename` (uniqueness against the index, backlink rewrite in referencing
  notes, full reindex) — never a bare sidecar write. An empty `title:` in the
  document means "leave the title unchanged", so older documents stay valid.
- **Apply order and atomicity.** Everything validates before anything writes: document syntax and
  unknown keys, sidecar-field rules, and the title-uniqueness pre-check. Then the sidecar fields
  are written (one write), then the rename runs (which rewrites backlinks and reindexes; the
  non-title path reindexes the one note instead). A validation failure therefore changes nothing;
  the only window for a partial apply — sidecar fields updated, title not — is an I/O failure
  between the two writes, which the pre-checks cannot cause.
- **One validated apply path.** `note.MetaDocYAML` renders the document — empty keys stay present
  so editors always show every field, as bare `key:` lines rather than flow-style `[]`/`{}`/`""`,
  which are hostile to hand-editing (the parser accepts both forms). `note.ApplyMetaDoc` parses it
  strictly (unknown top-level keys are rejected, not dropped) and hands the parsed document to
  `note.ApplyMetaDocValue`, which validates everything — tag normalization (`note.DedupTags`, the
  same rule as the CLI tag flags), the vault-asset/raster image check, prop keys and prop values
  typed against the configured `properties:` schema — and only then performs the single sidecar
  write. A rejected document changes nothing.
- **CLI is the transport.** `track meta` prints the document under `doc` alongside the existing
  JSON fields; `track meta --edit (FILE|-)` applies a document from a file or stdin. The field
  flags (`--description`, `--image`, `--set`, `--unset`) remain for scripted point edits.

## Consequences

Applying a document replaces its editable fields. Fetch a fresh copy before editing to
avoid overwriting intervening changes. The Web reader displays metadata from the snapshot.
