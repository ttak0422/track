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

The interactive reader supports search, tabs, tags, hierarchy, backlinks, graph navigation,
hover previews, diagrams and optional activity calendars. A calendar groups notes by creation
and edit dates. It excludes independent events and task deadlines. Checkbox lines remain
Markdown. Legacy query and executable fences display their source. View Spec charts and metrics
dashboards are resolved when Track builds the snapshot. Reader preferences, tabs and copying
text stay in the browser. [ADR 0088](../adr/0088-markdown-in-neovim.md)
describes the editing workflow.
