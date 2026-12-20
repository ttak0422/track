# 0046. Home dashboard widgets and note icons

Status: Accepted

## Context

A home note can show recently changed notes, a journal link and pinned links.
Both local reading and static publishing should present the same dashboard and icons.

## Decision

- **Dashboard widgets resolve to Markdown, not a bespoke component.** A `dashboard` fence carries a
  tiny YAML config (`recent: N`, `journal: true`, `pinned: [titles]`). The engine
  (`internal/track/dashboard`) rewrites it to ordinary Markdown — a heading and a bulleted list of
  `[[wiki links]]` per widget. The reader renders these links using ordinary note navigation.
- **Use the configured home note.** Set `web.home` to the title or ID of the landing note.
- **Icons are resolved on the engine, shipped as a field.** `config.NoteIcon(kind, tags, override)`
  resolves an icon with fixed precedence: a per-note sidecar override (`Metadata.Icon`, a new v5
  field, editable via `track meta --icon` and the same validated `MetaEdit` write path) beats the
  first matching tag mapping, which beats the kind mapping. The override is indexed as a `notes.icon`
  column so lists can resolve it without per-note sidecar reads.

## Consequences

The dashboard reflects the snapshot that contains it. Reload the local reader to
refresh it or rebuild a published site to update its links.
