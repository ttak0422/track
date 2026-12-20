# LSP navigation and document moves

Track negotiates UTF-8 positions. Line and byte offsets start at zero. Text
ranges exclude the end position. All document requests use the contents of
the open buffer when available, including unsaved edits.

## Document identity

A note has one ID within its vault. The server resolves relative Markdown
paths from the physical file in the vault, even when Neovim opens a readable
symlink in the local editor cache. Locations and workspace edits use the
client's existing URI for an open document. Closed documents use the verified
editor path when enabled, with the physical path as fallback. The manifest
identifies each alias. A numeric suffix alone grants no access.

## Tags and highlights

- `textDocument/completion` after `#` suggests inline-compatible names from
  indexed metadata, indexed prose and other occurrences in open notes.
  Prefix matching ignores case. Accepting a suggestion replaces the complete
  token, including the leading marker. For example, completing `#project/`
  can insert `#project/track`. An open wiki link keeps its heading completion.
- `textDocument/references` on a tag returns every matching inline occurrence
  in the current vault. Tag identity preserves case and hierarchy. Searching
  for references to `#project` omits `#project/track`. A metadata-only tag has
  no location in the Markdown body. The index selects candidate notes and
  the server scans current text for positions, including newly typed tags.
- `textDocument/documentHighlight` on a tag restricts those occurrences to the
  current buffer. On a link it highlights all links to the same note, including
  title, explicit ID, and relative Markdown spellings. Labels and section
  anchors do not change the note's identity. Registered vaults have separate
  ID spaces. Unresolved wiki links match by their target text.

Fenced blocks and inline code spans are excluded. Link labels and fragments
inside wiki links and relative Markdown destinations do not create tag symbols.

## Folding

`textDocument/foldingRange` returns line-based regions. An ATX heading folds
through its subsections, stopping before the next heading of the same or a
higher rank. A fenced block folds through its closing marker or the end of
the buffer. Trailing blank lines and single-line regions are omitted.

## Resolving code actions

A client that advertises both `textDocument.codeAction.dataSupport` and
`command` in `textDocument.codeAction.resolveSupport.properties` can fetch a
create-note command with `codeAction/resolve`. Send the selected action back
with its `data` intact. Other clients receive the command immediately. Rename
commands are always available immediately for the Neovim rename binding.

Resolution recomputes the action against the current document and index.
The server checks the version, range, title, kind, and rename target ID.
A stale choice returns `ContentModified` (-32801). Request actions again in
that case. Resolving a command never executes it.

## Moving a page or record

Clients that implement file operations can move a canonical Markdown file
between `page/` and `record/` while keeping its numeric ID. The client owns the
filesystem move. Track leaves the metadata sidecar in place.

1. Send `workspace/willRenameFiles` with all old and new file URIs before the
   move. Apply the returned workspace edit to the pre-move URIs. A null
   result means no edits are needed.
2. Move the files and send `workspace/didRenameFiles` with the same pairs.
   Track verifies the new locations, rebuilds the index even when mtimes
   stayed unchanged, and refreshes the affected editor aliases.

For example, moving `page/100.md` to `record/100.md` changes an incoming
`[read](100.md#Top)` in `page/200.md` to `[read](../record/100.md#Top)`.
Inside the moved file, `[back](200.md)` becomes `[back](../page/200.md)`.
Moving both notes together keeps the original relative links valid.

Only paths to indexed vault documents are rewritten. Labels, query strings,
fragments and optional Markdown titles stay intact. Both directories are one
level below the vault root, so shared asset paths stay valid. File operations
ignore aliases, ID changes, journals as move targets, and other vaults.
