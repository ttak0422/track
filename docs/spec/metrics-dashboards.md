# Reusable metrics dashboards

The `metrics-dashboard` fence persists a Grafana classic subset definition in note content. This
complements ADR 0076's one-time importer without adding a second chart renderer or finance formulas.
The note holds the title and bindings. Producers update the observations in `data/`.

The [Web reader](web.md) resolves each definition when building a local or published
snapshot. The importer validates the supported subset and requires 1–48 panels.
Each panel includes its ECharts option, unit, grid column and width, source filename,
latest observation, data modification time, point and missing counts, and per-series
provenance. Panels with no declared unit use the single record unit without conversion.
The renderer reads data files through `os.OpenInRoot` to prevent symlink escapes. It does
not execute SQL or query functions.

Series discovery, observation selection and the displayed file modification
time use the same open file. Panels reuse the [first read of each JSONL path](visualization.md#resolution-semantics)
for one dashboard import or render. During an interactive site build they share
it with other dashboards and charts across notes. A new operation reads again.

The canonical metric contract remains version/name/entity/time/value; null requires missing_reason.
All optional producer metadata, including nested provenance and source versions, is retained in expandable per-series metadata. Point links accept url or href. The producer may add unit, frequency, publication_frequency, scope, source, url, asof, available_at,
fetched_at and revision. The renderer preserves these in metadata/tooltips and never derives finance
metrics, resamples a publication or turns an absent week into an observed zero. Dates/RFC3339 times
are parsed and normalized for chronological display. Latest observation is independent of the chosen
period; an empty period explicitly reports no observations while retaining that freshness reference.

Date-only observations use UTC midnight as a reference for ordering and the rolling-period cutoff;
this is not an intraday measurement. When every selected observation is date-only, axis labels stay
date-only. Mixed timestamps are ordered as UTC instants. Original supplied timestamps, precision and
timezone metadata remain available in series metadata and point details.

Panel targets must select one data file. Every declared target binding is checked before matching observations, including targets with no current matches; a missing target is never filled from another source. The snapshot renderer accepts multiple folded metric names/labels, and rejects mixed record units. The legacy CLI importer still requires a single folded metric name. Different levels/differences/relative
changes get separate names and panels, with explicit percent versus percentage-point units. Scope
metadata distinguishes market observations from actual sector observations. A collector's fetch rate
is not the observation/publication rate. Unknown financial coverage remains the producer's concern.

EChartsBlock owns chart instances, legend selection, resize observers, provenance clicks and unmount
disposal. `gridPos.x/w` use 24 columns; y orders panels, while fixed y/h geometry and drag editing are
not supported. Narrow surfaces stack panels. Legend selection is transient view state.

The site builder emits a `metrics-snapshot` fence containing resolved options and metadata.
Readers can inspect the included observations without an API or raw JSONL files. Reload
`track web` to rebuild the local snapshot. Rebuild and redeploy published snapshots to update them. Generated note references pass through the existing publication
rewriter. Malformed definitions show an inline error and the source. External Grafana frames remain
stopped until a reader explicitly loads them, including on published pages.

## Actual Grafana boundary

A `grafana` fence contains `{title,url}` for an external HTTPS classic dashboard or panel URL. It is
separate from the local subset renderer. The frontend checks scheme, path, exact app origin,
credentials, fragments, loopback hosts and query keys before offering a one-mount reader admission
for that exact URL/origin. No request/iframe exists before the click. Changing the definition or
navigating away removes admission; disconnect removes the iframe and reconnect replaces it. Admission is keyed by the document/vault identity tree and fence text, so cached note switches and included-note changes cannot carry a live frame into another document.

The iframe sandbox allows scripts and same-origin access for Grafana's own API and storage.
It blocks top navigation, popups, forms and downloads. Same-origin and loopback starting URLs are
rejected. This is an explicit trust boundary to an existing server, not a claim to constrain every
subresource or redirect controlled by an admitted server. No Track proxy, service account, credential
injection, anonymous mode or sharing setting is added.
Grafana X-Frame-Options/frame-ancestors, server permissions and
cookie restrictions can still prevent use. Cross-origin load events cannot prove readiness; a visible
external fallback is always offered. Verifying authenticated access requires a real Grafana server.

Official references: [sharing](https://grafana.com/docs/grafana/latest/visualizations/dashboards/share-dashboards-panels/),
[framing configuration](https://grafana.com/docs/grafana/latest/setup-grafana/configure-grafana/#allow_embedding).

## Reader presentation

The ECharts reader themes generated options marked `_trackTheme: true`; it consumes that internal
marker before calling ECharts. This keeps generated default palettes/hidden vertices distinct from
intentional raw ECharts overrides. Line defaults combine a theme-aware categorical palette, 3px
strokes, three dash styles and six marker shapes, with a visible text key. Explicit series colors
and stroke choices are preserved. Raw options keep explicit palettes and marker visibility.

Dashboard options include stable metric/entity series IDs and `_trackSeriesOrder`, reserved from the full matched identity universe before period filtering. The reader consumes this order to assign both palette slots and line/marker styles, and removes the private metadata before calling ECharts. Period filtering, record/option reordering and observation refresh for the same universe preserve those slots. Other named options sort by `id` or `name`; unnamed series retain their positional fallback. This is not a persisted identity registry: changing the full identity set can reassign defaults; explicit style overrides remain available.

These defaults apply to both local and published snapshots. The six combinations repeat, dense
series can suppress some markers, and a fixed custom color is not automatically contrast-corrected.
Standalone renderers and external Grafana keep their existing presentation contracts.
