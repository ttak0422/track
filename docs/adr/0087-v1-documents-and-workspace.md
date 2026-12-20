# 0087. Store pages and records separately and keep workspace state local

## Status

The client decision is superseded by [ADR 0088](0088-markdown-in-neovim.md).

Accepted for v1, following [ADR 0086](0086-v1-editor-and-feature-decisions.md).

## Documents

Store pages in `page/<id>.md` and records in `record/<id>.md`. The directory determines
the type. Both use the note index and share IDs, unique titles and sidecar metadata.
A record can capture an observation or a work log. Create a page linking to the records
when writing a conclusion. Journals retain their own directory and kind.

Keep existing `note/` vaults readable. Create a separate v1 copy with `track migrate-v1`.
Treat legacy notes as pages unless selected with `--records` or marked with the legacy
`track_kind: record` property. Keep IDs and wiki keys stable. Rewrite local Markdown file
destinations and migrate generation snapshots along with current documents. Compare source
and copy hashes before conversion, verify the expected transformed tree after strict indexing,
and recheck the source before publishing the copy. The source stays available for rollback.
The operator chooses when to change the vault registration. Later v1 writes stay in the new copy.

## Attachment paths

Keep the shared vault asset directory from [ADR 0023](0023-single-assets-directory.md).
Write Markdown destinations relative to the containing document. A page and a record can
both use `../assets/chart.png` in any file-based Markdown viewer. The migration converts
legacy `assets/` and `./assets/` destinations in the copy, including generation snapshots.
Retain vault-relative paths in metadata. The Web viewer accepts both document layouts.

## Comments

Keep threads in `.track/comments/<id>.json`. Each document has a single revision and an atomic
replacement under a local writer lock. A creation or reattachment checks the saved note hash.
A repeated operation ID with an identical request returns the current revision. Reusing the ID with a
different payload fails. These checks do not serialize writes on different machines via cloud sync.

The original quote and adjacent context are retained. A literal selection can carry a half-open UTF-8
source span. A rendered selection also carries its UTF-16 offset in the visible text stream. After a
change, require a unique context match or let the reader reattach the thread. A reply has an ID,
timestamp and Markdown body. No account is required. Comments stay outside the static export.

## Clients and features

Use the existing AppKit and WKWebView client for native reading shortcuts. External browsers keep
their plain letter keys. Keep the existing desktop-app packaging and navigation for v1.

Retain diagrams, ViewSpec, task history, Babel, external capture commands, metrics, calendar,
static apps and the diagnostic CLI for this change. Low use in one vault is insufficient evidence
that a command has no callers. The two removals in ADR 0086 remain in effect. Keep new workspace
geometry in the local browser, outside the exported vault and outside the Markdown editor.
