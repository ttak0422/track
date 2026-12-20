# ADR 0023: Single Top-Level Assets Directory

## Status

Accepted. Supersedes ADR 0016 (per-kind assets directories).

## Context

ADR 0016 stored media under a per-kind `assets/` subdirectory (`note/assets/`,
`journal/assets/`), so a note's `assets/<file>` reference resolved against its
own kind's directory.

In practice the split adds friction without paying for itself: users dropping a
file into the vault have to know which kind's `assets/` to use, the same file
referenced from a note and a journal has to be stored twice, and the `kind`
parameter propagates through both the CLI and the web frontend only to select
between two directories that hold the same sort of content. A single, obvious
place to put attachments is more intuitive.

## Decision

Store media for all document kinds in `<vault>/assets/`. The directory is a sibling
of `page/`, `record/`, `note/` and `journal/`. The indexer skips attachment files.

The CLI uses `track asset import <file>` and `track asset dir [--ensure]` for the shared
directory. Use the document-relative `ref` in Markdown and the vault-relative
`vault_ref` in metadata. See [attachment paths](0087-v1-documents-and-workspace.md#attachment-paths).

## Consequences

A page and a journal can both reference `../assets/photo.png`. Moving a document
between kinds keeps the relative path valid.
