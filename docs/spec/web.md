# Read-only Web reader

Track uses one Web reader for local browsing and static publishing. The Go engine resolves
links and includes, sanitizes Markdown, builds the search index and graph, and copies the
referenced attachments. The browser reads those files. Use the CLI and Neovim to edit documents, import attachments,
change metadata and add passage comments.

## Local

Run `track web` or `:Track web`. The default listener is `127.0.0.1:8765`. Only loopback
addresses are supported. `--root ID` overrides the landing page. Without a designated home
note the reader starts on the first indexed document. An empty vault gets an empty page.

The local snapshot includes the current vault's indexed documents, including journals.
It uses a temporary index and a separate document root. A browser reload rebuilds the
snapshot from saved files. Navigating within the page reuses the current snapshot.
No vault directory, SQLite index, directory listing, app launch handler or `/api` routes
are served. Requests are restricted to GET and HEAD. Stop with Ctrl-C or use
`:Track webStop` for the process started by that Neovim session.

The Nix package references the root-mounted Web build. A source build can supply one
with `track web --frontend web/dist` after running `npm ci && npm run build` in `web/`.
With no frontend a plain Go build serves standalone HTML.

## External publication

See [Static site export](export.md#static-site-export). Serve only the generated files
from a static host with directory indexes. Public snapshots contain the selected content,
including search data and attachments. The data format provides no access control.
Changing the source vault has no effect on a deployed snapshot until the site is rebuilt
and deployed again. No Track process needs to run on the public host.

## Reader navigation

The URL identifies the current view. Following a link updates the page and the browser’s
navigation history. Back and Forward revisit previous routes. A floating preview leaves
the route unchanged. **Recently opened notes** lists notes once each, most recent first.
Opening a missing note removes it from that list and leaves the navigation controls
available. The reader keeps preferences and recent notes in the browser.

The desktop rail keeps navigation and Settings available while the page scrolls.
On narrow screens and devices without hover, tap the draggable site mark for the menu.
When enabled, [Calendar](design.md#activity-calendar) groups notes by creation and edit dates.

### Search results

Selecting a full-text result by click, tap or keyboard adds the one-based Markdown
line number to the note URL, for example `/notes/guide#L24`. The reader waits for
the body, then scrolls to and briefly highlights the innermost rendered block
covering that line. Source spans belong to the main note. Includes and floating
previews have their own line numbers. A generated title leaves line numbers intact.

Opening the URL directly or revisiting it with Back or Forward resolves the line
against the current snapshot. Edits can move a passage to a different line.
Title and file-name matches, results without a line number and lines with no
rendered block open at the top.

### Graph references

The local graph, enlarged graph, whole graph and floating panel share the same
navigation. A node opens its note. A line opens the source of a directed edge
at `#L<line>`, using the same passage targeting as search. Multiple lines or
reciprocal edges on the same stroke open a chooser with source and target
titles and excerpts. **Browse graph references** lists the directions in the
displayed graph and filters them by title. Dragging pans or moves a node.

The builder annotates existing in-set edges with optional `source_lines`.
These are sorted, distinct one-based lines in the published Markdown. Wiki
links, includes and relative note paths count. Generated content can change
line numbers between snapshots. An edge without a locatable reference stays
visible and has no passage action. The graph carries no excerpts. The chooser
reads the relevant source notes only after a direction or stroke is selected.

## Reading a note

Breadcrumbs and properties appear above the title. If the first Markdown block is a
plain-text level-one heading identical to the note title, the reader displays it once.
Its anchor, source lines and title copy button remain available. All other headings
retain their original rendering. This rule leaves the Markdown source untouched.

For notes with at least two ATX headings, **Contents** links to each heading and
highlights the current section as the page scrolls. On wide screens it sits beside the
article with related links and the local graph. The links can scroll independently of
the article. On narrow screens these sections follow the note. See the
[reader layout](design.md#sidebar-and-rail) for breakpoints and focus behavior.

## Floating previews

Hover over a resolved wiki link to preview the note. Move or resize a wiki-link
preview to keep it open, or pin it to keep it across page changes. Floating notes
show the complete body under their own title bar.

Click ordinary text or empty space in the main note to move kept or pinned note and
media windows aside. Each window leaves a handle on the left or right edge. Activate
a handle to restore that window to its previous position. Links, text selection and
controls keep their usual behavior. Hover-only previews still close when the pointer
leaves both the link and the preview.

## Read-only content

Checkboxes are read-only. Track displays unrecognized code fences as source and resolves
[ViewSpec charts](visualization.md) and [metrics dashboards](metrics-dashboards.md) when
it builds the snapshot.
Copying text stays in the browser.
[ADR 0088](../adr/0088-markdown-in-neovim.md)
describes the editing workflow.
