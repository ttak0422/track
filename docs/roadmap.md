# Roadmap Discussion TODO

This document tracks candidate features found by comparing track with obsidian.nvim and major Org Mode workflows.
Each item starts as undecided. Before implementation, decide whether track should support it, then record the intended design.

## Decision States

- `TBD`: needs discussion.
- `Adopt`: should be implemented.
- `Defer`: useful, but not soon.
- `Reject`: outside track's intended scope.
- `Done`: shipped; remaining follow-ups are noted inline.

## Scope in v1

[ADR 0089](adr/0089-focus-track-on-notes.md) retires code execution, the table query language, generation management, built-in task tracking and standalone calendar events. Agenda keeps its view of note activity. Metrics, chart rendering and static apps remain supported. Track Lab owns external data acquisition.

[Readable editor filenames](help/note/1785024013000.md#readable-editor-filenames)
are enabled by default for Neovim on macOS and Linux. Quickfix and LSP use
local title aliases and keep the same ID across title changes. See
[ADR 0081](adr/0081-readable-editor-paths-over-stable-note-ids.md) and
[LSP navigation](spec/lsp-navigation.md). Use `track migrate-links` to preview
a conversion to stable IDs. Old titles have no permanent redirect.

The Web reader opens matching passages from search results. Further range
comment work, search engine experiments, and chart extensions are deferred.

## Rejected Scope (Decided)

The following directions are intentionally out of scope. The matching table rows are
marked `Reject`.

- Workspaces: no merged-index workspace and no dynamic-workspace concept. A named vault
  registry with one active vault at a time is the accepted multi-vault direction (ADR 0051).
  Vaults are never merged into one physical index — each keeps its own — but a single
  process may read across several of them: federated search opens each vault's index in
  turn and merges the per-vault results (ADR 0052). The local Web reader serves a
  snapshot of the active vault.
- Obsidian app integration / sync / bookmarks: track does not aim for Obsidian
  compatibility, so there is no app linking, sync, or `.obsidian/bookmarks.json` support.
- Frontmatter / property compatibility: track does not adopt YAML frontmatter, so there
  is nothing to reconcile against Obsidian/Org property models. Metadata stays in
  sidecar files.
- Note IDs: managed by a single fixed unique rule, not user-configurable slugs or
  policies.
- Placement: v1 uses `page/`, `record/`, `journal/` and `template/`. Legacy vaults keep
  `note/` until migration. Track derives the path from the document kind and ID.
- Auto-linking body text: no automatic or suggested linking of plain note text to
  existing notes; links stay explicit `[[...]]`. An LSP code action for this was
  prototyped and reverted (false positives, visual noise, and no clean "do not link"
  decision; Hatena Keyword's auto-link was itself retired).
- Alias keywords: a note resolves only by its title, not by extra alias keywords. The
  sidecar `aliases` field and the store `aliases` table were removed (ADR 0012).
  Display aliases (`[[target|shown]]`) are unaffected.

## Recently Shipped

Items below have landed since this roadmap was drafted. The matching table rows are
marked `Done` with any remaining follow-up called out.

- Scoped search picker with preview (Telescope): `search_title` and `search_body`
  extensions backed by `track search --scope title|body`. Title search lists just the
  title; body search lists the matched line and positions the previewer and cursor on
  it. Remaining: create-on-empty, optional ripgrep-backed body search.
- Markdown export: `track export` renders a single note to Markdown — flattening wiki
  links to plain text, removing template action links and optionally adding metadata
  as frontmatter. Code fences retain their source. See [export](spec/export.md).
- Editor foundations: `:checkhealth track` reports binary/config/attachment status, and
  `:Track links` lists resolved outgoing link occurrences from the current note in quickfix.

## Discussion Template

For each item, answer:

- Need: what user workflow does this unlock?
- Scope: CLI, Go engine, LSP, Neovim frontend, or docs only?
- Storage/index impact: does it change sidecar metadata or SQLite schema?
- UX: command, LSP request/action, completion source, quickfix, picker, or virtual text?
- Compatibility: does it follow Obsidian, Org, Markdown, or track-native semantics?
- First slice: smallest useful implementation.

## Obsidian.nvim Parity Candidates

| Area | Candidate | State | Notes / likely implementation |
| --- | --- | --- | --- |
| Workspace | Merged index across several vaults at once | Reject | Decided out of scope. A named vault registry keeps one active vault at a time (ADR 0051); each vault keeps its own index and they are never merged into one. Reading across vaults in one process is supported instead: federated search queries each index separately and merges the results (ADR 0052). |
| Workspace | Dynamic workspace for markdown outside a vault | Reject | Decided out of scope. No workspace concept beyond configured vaults. |
| Picker UX | Quick switch note picker | TBD | Engine already has notes/search primitives. Neovim can use quickfix first, picker adapters later. |
| Picker UX | Dailies picker | Done | `:Track journals` lists existing journals over an optional inclusive date range. |
| Picker UX | Search picker with preview and create-on-empty | Done | Shipped: Telescope `search_title`/`search_body` pickers with file preview; body search jumps to the matched line via `search --scope`. Remaining: create-on-empty, optional ripgrep-backed body search. |
| Obsidian app | Open note in Obsidian app / advanced URI | Reject | Decided out of scope. track does not target Obsidian compatibility, so no app integration. |
| Sync | Obsidian Sync / obsidian-headless integration | Reject | Decided out of scope. No app sync/integration. |
| Bookmarks | Read `.obsidian/bookmarks.json` | Reject | Decided out of scope. No bookmarks feature. |
| Metadata | YAML frontmatter/properties compatibility | Reject | Decided out of scope. track does not adopt frontmatter, so there is no property-compatibility concern. |
| Metadata | Property editing UI/code action | TBD | Sidecar-native property editor may be useful even without frontmatter. |
| Tags | Inline `#tag` parsing and indexing | Done | The index includes hierarchical inline tags outside code. |
| Tags | Tag completion and tag references | Done | [LSP navigation](spec/lsp-navigation.md) covers tag completion and exact occurrences. |
| Note creation | Configurable note IDs/slugs | Reject | Decided out of scope. Note IDs are managed by a single fixed unique rule, not user-configurable. |
| Note creation | Unique note command and unique link insertion | Reject | Decided out of scope. IDs follow one unique rule by default; no configurable uniqueness policy. |
| Note creation | Typed file directories | Done | v1 stores pages, records, journals and templates in separate directories. |
| Templates | Edit template files | Done | `track template open` and `:Track template` open or create template files under `template/`. |
| Templates | Create note from template | Done | `track new/open/journal --template` and `:Track from_template` render template-backed notes. |
| Templates | Template substitutions | Partial | Safe built-ins exist for `title`, `id`, `date`, and `kind`; executable substitutions still need validation and trust. |
| Links | Markdown link support `[label](target.md)` | Done | [Relative note paths](spec/links.md#relative-note-paths) feed the graph and LSP navigation. |
| Links | Heading/block links | Done | Shipped heading anchors: `[[note#foo]]`/`[[note##bar]]` where the `#` count is the Markdown heading level; first matching heading wins (ADR 0009). Definition jumps to the heading and completion offers headings after `#`. Block-level anchors (Obsidian `#^`) remain out of scope. |
| Links | URI and attachment links | TBD | Decide whether to delegate to `gx`/`vim.ui.open` or integrate into LSP definition. |
| Links | Configurable link style/format | TBD | Needed if supporting path-based links or Obsidian compatibility. |
| Refactor | Rename note and update links | Done | Shipped: `track rename` and LSP `textDocument/rename` update the sidecar title and rewrite backlink keys while preserving display text and anchors. |
| Refactor | React to file rename and update references | Done | Clients can apply LSP edits for same-ID Page/Record moves. |
| Visual actions | Link selection to existing note | Reject | Prototyped as an LSP code action (plain-text mention -> `[[...]]`) then reverted. Auto/semi-auto linking of body text has high false-positive and visual-noise cost with no clean "do not link" decision; Hatena Keyword's auto-link was itself retired. Explicit `[[...]]` only. |
| Visual actions | Create note from selection and link it | Done | Run `:Track extract` on the selection. The source edit stays in the current buffer. |
| Visual actions | Extract selection to new note | Done | Use `:Track extract --copy` to keep the original passage. |
| Checkboxes | Toggle/cycle checkbox state | Reject | Use ordinary Markdown editing or an external tool. |
| Checkboxes | Create checkbox from plain list/paragraph | Reject | Leave list editing to the editor. |
| Navigation | Current-note links list | Done | Shipped: LSP custom request `track/outgoingLinks` and `:Track links` quickfix list resolved outgoing occurrences from the current note. |
| Navigation | Table of contents / document symbols | Reject | Standard Markdown structure, not track-specific; covered by treesitter (aerial/navic/Telescope) or a general Markdown LSP, which track-lsp would only duplicate. Reconsider if track moves off Markdown. |
| Navigation | Workspace symbols | Reject | Covered by the existing `search_title` Telescope picker (`track search --scope title`); a general Markdown LSP can also surface headings. (Note ids are filenames, so `find_files` is not title search, but the picker handles it.) Reconsider if track moves off Markdown. |
| Attachments | Paste image from clipboard | Done | `:Track paste_image` imports an image into vault assets. |
| Attachments | Attachment file management/opening | TBD | Requires attachment path policy and link/open behavior. |
| Status | Footer/statusline data | Done | `require("track.statusline").get(buf)` supplies note and link counts. |
| Health | `:checkhealth track` | Done | Shipped: reports resolved CLI/LSP binaries, vault configuration, and current-buffer LSP attachment. |
| Help | In-plugin help/search | Defer | Use the published help for v1. |
| Smart action | Context-aware `<CR>` action | Done | Follow links, search by tag or select a heading from the outline. |
| LSP | Hover | Done | Shipped: previews the linked note under the cursor, including tags and leading body content. |
| LSP | Diagnostics | Done | Shipped: unresolved-link diagnostics (Severity Warning) reusing documentLinks resolution, with the Lua unresolved highlight removed in favor of them. H1 placement is ordinary Markdown content and not diagnosed. Duplicate titles are prevented at creation. |
| LSP | Code action resolve | Done | Capable clients can resolve create actions on demand. |
| LSP | Document highlight | Done | Highlight matching tags or links to the same note. |
| LSP | Folding range | Done | ATX headings and fenced blocks form foldable regions. |

## Org Mode Parity Candidates

| Area | Candidate | State | Notes / likely implementation |
| --- | --- | --- | --- |
| Structure | Heading hierarchy and structure editing | TBD | Track is Markdown-first; could add document symbols and heading navigation without full Org editing. |
| Structure | Visibility cycling / sparse tree | TBD | Likely Neovim UI feature; overlaps with folding and search. |
| Agenda | Activity by day | Done | `track agenda` lists notes created or updated on the chosen date. |
| Tasks | Scheduling, priorities and progress | Reject | Keep Markdown checkboxes. External task management can build on the document format. |
| Capture | Capture templates | TBD | Could be template-backed note/section append commands. |
| Refile | Refile/move subtree or section | TBD | Requires structural parser and edit operations. |
| Archive | Archive completed items/sections | TBD | Depends on TODO and structure model. |
| Clocking | Clock in/out and clock reports | TBD | Separate time-tracking domain. Likely defer unless requested. |
| Properties | Property drawers / inheritance | TBD | Sidecar metadata is current property model; inheritance would be new. |
| Columns | Column view | TBD | Depends on properties/TODO. Likely defer. |
| Tables | Org table editing | TBD | Could rely on external Markdown table plugins instead. |
| Tables | Spreadsheet formulas | TBD | Large feature; likely reject/defer. |
| Export | Markdown export | Done | `track export` writes one note, preserving fenced source. |
| Publish | Publishing projects | TBD | Depends on export. Likely defer. |
| Markup | Footnotes/citations/macros/includes | TBD | Mostly parser/export concerns; decide if track should understand them. |
| Links | Rich Org link types and custom IDs | TBD | Some overlap with Obsidian link expansion. |
| Babel | Execute or extract code | Reject | Keep examples as text. |
