# 0088. Read and edit ordinary Markdown in Neovim

Accepted for v1. Supersedes the browser and desktop client decisions in ADRs 0086 and 0087.

## Decision

Retire the Track HTTP workspace, React client, macOS wrapper and external viewer handoff.
Open the actual Markdown buffer in Neovim. A GUI such as nagi handles Markdown display.
Keep Track's CLI, index, LSP navigation and passage comments. Do not introduce a GUI-specific
protocol, change conceal or wrapping, or require a rendering command to read a note.

## File contract

Pages, records, journals, templates and legacy notes are one directory below the vault root.
Use the document-relative destination returned in `ref`, such as `../assets/photo.png`.
Use `vault_ref` for sidecar fields such as a cover. An optional readable editor view exposes
the same assets via one link per vault. Never replace conflicting entries there.

Use the checked v1 migration to rewrite legacy Markdown destinations in a separate copy.
Opening a document never migrates it. Preserve code examples and wiki keys.

## Consequences

Interactive features of the former reader are not part of the Markdown contract. Use Neovim
windows and search for navigation. Static publication remains a CLI operation for the help vault
and other selected notes. The default output is HTML without a client runtime. Existing external
frontend bundles can still be supplied explicitly. Web capture tools remain independent.
