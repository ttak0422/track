# 0092. Write articles as Markdown with chart fences

Accepted

## Context

A chart in a note and a chart in an article have the same inputs.
Maintaining a second JSON copy to publish a Markdown note lets the
explanation, observations and chart drift apart. Since ADR 0022, the
static reader has adopted Goldmark and the chart renderer uses ECharts.

## Decision

Use Markdown with top-level `viewspec` fences as the authoring format.
Keep the JSON article interface for generators and data tables. Convert
both inputs to the same document model and use a single HTML layout,
series renderer and optional side-by-side presentation. Render prose at
build time with the existing Goldmark dependency and GFM extensions.

Like embedded charts, file-backed Markdown charts resolve within an
explicit data directory. Rendering an arbitrary note never grants access
to neighboring files by default. A broken chart fails the standalone
command before it writes the report. The Web reader can continue to show
an inline error in a larger publication.

## Consequences

Prose and tables work without a client-side Markdown dependency. Raw
HTML in legacy JSON prose no longer runs. Authors should use Markdown
links and tables. The standalone page still needs ECharts for charts.
The vault reader retains responsibility for wiki links, assets, search
and navigation. Dashboard definitions have their own import path.
