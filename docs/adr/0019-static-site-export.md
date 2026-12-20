# 0019. Static site export

Status: Accepted

## Context

`track export` writes a single note out as Markdown. The next requested capability is publishing a
chosen set of notes as a browsable, self-contained static site that can be mounted on GitHub Pages
(e.g. to ship usage/help docs alongside the repository). Requirements:

- Rendered HTML content only — no live index, heatmap top page, or preview/edit toggles.
- Links between selected notes are navigable; links to notes outside the selection are inert.
- Referenced assets are published.
- A machine-friendly CLI interface (an explicit set of note ids), since selection is driven by
  automation rather than interactive picking.

The roadmap originally framed batch export as a Markdown bundle first, but the concrete need here is a
ready-to-host HTML site, so we target HTML directly.

## Decision

Publish a selection from one vault with `track export-site`. Reindex first so that
the graph includes backlinks to notes created after their referring documents.
Resolve links within the selection and copy only the referenced assets.

By default the exporter writes standalone HTML. With `--frontend` the exporter
ships the same read-only client used by `track web` and a [versioned data bundle](0070-published-data-lives-at-a-content-addressed-path.md).
The [help site](0059-help-site-is-a-vault-directory-mode-removed.md) uses this path
and prerenders routes for static hosting.

## Consequences

Both local reading and static publication work without a live vault API. The published
graph and link resolver only include selected documents. See the
[export specification](../spec/export.md#static-site-export) for the build steps.
