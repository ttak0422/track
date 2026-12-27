# Visualization: Canonical Data Model, View Spec, and Rendering

This document specifies how track represents visualization data and how it draws charts from a
declarative spec. Design rationale is in [ADR 0021](../adr/0021-visualization-canonical-data-model.md)
(Canonical Data Model, renderer registry) and
[ADR 0024](../adr/0024-mark-encoding-view-spec.md) (the mark + encoding View Spec, v2).

[Track Lab](https://github.com/ttak0422/track-lab) provides the optional `track-fetch-*` tools.
They convert external data into the Canonical Data Model below. Track can render any conforming
JSONL file without the tools installed.

## Canonical Data Model

The model is defined in `internal/track/dataset`. Data is stored as **JSONL** — one JSON object per
line, one homogeneous file per kind (e.g. `prices.jsonl`). Every record carries a schema `version`
(current: `1`) so the format can evolve.

These JSONL files are the source of truth; track keeps no separate data store. The vault's `data/`
directory (created by `track init`) is where `track-fetch-*` tools write their output, so the canonical
data sits alongside the notes that reference it. A View Spec points at a file by path, so data may also
live anywhere a spec can reach.

Blank lines are skipped. A malformed line fails the whole read with its line number; data is never
silently dropped.

### Preparing observations

Use [Track Lab's converters](https://github.com/ttak0422/track-lab/blob/main/docs/spec/fetch.md)
to turn external sources into records. Use a producer script or a Lab workflow to
prepare the series that Track will draw. Each converter writes a snapshot of its
input. The producer owns history and any reconciliation between snapshots.
[ADR 0091](../adr/0091-prepare-chart-data-before-rendering.md) defines this boundary.

| Operation | Prepare and save in the producer | Choose in the View Spec |
| --- | --- | --- |
| Aggregation | Count distinct items, total by group, choose a denominator and calculate a rate. | Filter rows, order or limit categories, split series and stack bars. |
| Joins | Match observations and reference data by stable keys. Save the resulting fields or series. | Plot fields side by side or mark events with an overlay. An overlay adds markers without joining rows. |
| Time periods | Choose period boundaries, convert hourly readings to daily totals or select a closing observation. | Label the supplied dates or show a trailing mean over ordered records. |
| Units | Convert units, calculate percentages and store reusable derived columns with their definitions. | Set `axisName`, series titles, axis ranges and assignments such as `y2`. Labels leave values unchanged. |

Before writing JSONL, define the following rules for the source.

1. **Identity and revisions.** Choose keys for an observation and its series.
   Collapse exact duplicates only when the source defines them as the same item.
   Reject conflicting versions or choose a revision explicitly. Check join
   cardinality so repeated lookup keys cannot silently multiply totals. For a
   historical report, use only information available at its cutoff.
2. **Time and order.** Normalize instants to the reporting zone before grouping.
   State the week start and interval bounds, for example `[start, end)`. Keep
   date-only observations on their reporting date. Emit rows in chronological
   order with a deterministic rule for ties.
3. **Coverage.** Start from the expected periods. Decide what incomplete data,
   unmatched rows and zero denominators mean. For an unavailable metric use
   `value: null` and a nonblank `missing_reason`. A zero count requires evidence
   that the source was complete. Track does not insert absent periods.

On supported quantitative y channels, `window: N` averages the last N **rows**
after filtering and before category sorting. It needs N consecutive numeric
values and cannot be combined with a color split. Two rows may be weeks apart.
Compute a calendar-based average or a series shared with a table or alert in the
producer. The [daily bulletin example](../../examples/prepare-chart-data/README.md)
shows both the saved counts and a display-only rolling mean.

### Kinds

| Kind         | Required fields            | Optional fields                  | Meaning                                   |
|--------------|----------------------------|----------------------------------|-------------------------------------------|
| `event`      | `time`, `title`            | `entity`, `url`, `note`          | A point-in-time happening                 |
| `price`      | `entity`, `time`, `open`, `high`, `low`, `close` | `volume`   | One OHLCV bar                             |
| `metric`     | `name`, `time`, `value`    | `entity`, `missing_reason`       | A numeric or explicitly missing sample             |
| `entity`     | `id`, `name`               | `kind` (stock/index/fx/…)        | A thing series refer to                   |
| `annotation` | `time`, `text`             | `target`                         | A label for narrative overlays            |

All records also carry `version`. `time` is an RFC 3339 / date-like string; it is treated as an opaque
category label by the renderer (no time-axis parsing in the MVP).

The kinds above are defined as typed structs in `internal/track/dataset` (the contract that
`track-fetch-*` writers target). The same field schema is derived from those structs (via
`dataset.KindFields`) and printed by `track render --help`, so this table, the help text, and the code
stay in sync from one source.

Example `prices.jsonl`:

```jsonl
{"version":1,"entity":"AAPL","time":"2026-06-01","open":190,"high":195,"low":189,"close":194,"volume":1000}
{"version":1,"entity":"AAPL","time":"2026-06-02","open":194,"high":198,"low":193,"close":197,"volume":1200}
```

Numeric fields are read losslessly (decoded as `json.Number`); numeric strings (`"3.5"`) are also
accepted. The render pipeline reads records generically, so a View Spec may address any **extra** field
present in the data by name, on top of the documented ones.

`kind` is a real schema, not a loose label: rendering validates every record against its kind
(`dataset.Validate`) and **fails with an error rather than drawing a partial chart** if a required
field is missing, a numeric field is non-numeric, or the schema version is newer than supported. Extra
fields are still allowed, so a record may carry custom columns a spec then charts.

### Explicitly missing metrics

A metric's required `value` key may be a finite number (including zero) or an explicit JSON `null`.
A null requires a nonblank string `missing_reason`; a nonblank reason on a numeric value is rejected.
An omitted value, invalid numeric string, `NaN`, or infinity is an error, not a missing observation.
Other required fields and all other kinds retain their validation rules. Existing numeric JSONL needs
no migration; this is an additive metric extension within canonical version 1. Older readers may
reject the new null form and must be upgraded before consuming it.

```jsonl
{"version":1,"name":"news_sources","time":"2026-10-01","value":0}
{"version":1,"name":"news_sources","time":"2026-10-02","value":null,"missing_reason":"source unavailable"}
```

- Line/area charts break at explicit gaps; they do not interpolate or replace them with zero.
- A rolling mean containing a missing observation is also missing.
- Value-sorted rankings put categories with no finite values after observed categories in either
  direction, before applying a limit; a real zero still ranks by its numeric value. Partial multi-series
  categories retain the existing finite-value sum, so producers must assess completeness separately.
- An explicit null at the end of a gauge's filtered input clears its reading, rather than silently
  showing an older value. Input order determines latest; Track does not infer missing dates or freshness.
- Reason/evidence fields can use existing `encoding.detail`, `href`, and `note` channels. Missing marks
  may have no hover target; include an evidence table when every reason must be visible.

See [the synthetic research-observation example](../../examples/research-observations/README.md) for
separate valuation, attention-proxy, and business-series panels plus a reason/evidence table.

## View Spec

Defined in `internal/track/viewspec`. A View Spec is a renderer-independent JSON description of one
chart over a single data source. A **`mark`** names *what* is drawn; an **`encoding`** maps record
fields onto *visual channels* (x, y series, color, size), orthogonally. Unknown fields are rejected.

```json
{
  "version": 2,
  "mark": "line",
  "title": "AAPL close",
  "data": { "source": "prices.jsonl", "kind": "price" },
  "encoding": {
    "x": { "field": "time", "title": "Date" },
    "y": [ { "field": "close", "title": "Close" } ]
  },
  "filter": { "field": "entity", "equals": "AAPL" }
}
```

| Field            | Required | Notes                                                                 |
|------------------|----------|-----------------------------------------------------------------------|
| `version`        | yes      | View Spec schema version (current: `2`).                              |
| `mark`           | yes      | `line`, `bar`, `point`, `area`, `rect`, `candlestick`, or `treemap`.  |
| `title`          | no       | Chart and page title.                                                 |
| `data.source`    | one of   | Path to a JSONL file, resolved **relative to the spec file** (or absolute). |
| `data.records`   | one of   | Inline data: an array of records carried in the spec (mutually exclusive with `source`). |
| `data.kind`      | yes      | One of the canonical kinds.                                           |
| `encoding.x`     | yes      | The x channel: `{ field, type?, title? }`.                           |
| `encoding.y`     | yes*     | One or more y series; each `{ field, type?, title?, axis?, domain? }`. (*optional on `candlestick` — its OHLC fields are implied, and explicit y channels are extra series over the candles; at most one nominal group channel on `treemap`.) |
| `encoding.color` | rect, treemap | On `rect`/`treemap`: the (quantitative) cell value, with an optional `scale: "diverging"` (see below). On every other mark: a **nominal** category that splits records into one colored series per value (see below). |
| `encoding.size`  | no*      | Radius channel for a `point` (bubble radius / timeline dot); the rectangle area for a `treemap` (*required there). |
| `encoding.detail`| no       | `[{ field, title? }]` supplies extra text rows for the web reader's tooltip on any mark. |
| `encoding.href`  | no       | `{ field }` supplies the record's HTTP or HTTPS source URL to open on click. |
| `encoding.note`  | no       | `{ field }` supplies a vault note ID to preview on hover and open on click when there is no usable `href`. |
| `filter`         | no       | Keep matching records. Shorthand `{field, equals}` or `{all: [{field, op, value}]}` (AND). |
| `overlays`       | no       | Reference geometry drawn over the chart: markers, lines, bands (see below). |

A channel's `type` is `quantitative` (default, a measure) or `nominal` (a category). The type is the
hint that lets one mark cover the former chart types, since it names which axis is categorical:

- **`bar`** with a **nominal y** (and the measure on `x`) draws **horizontal** bars (a ranking);
  a nominal x with a numeric y is the usual vertical bar.
- **`point`** is a **scatter** with a nominal x, a **bubble** (linear axes, `{x,y,r}`) with a
  quantitative x, or a **timeline** swimlane with a nominal y.
- **`rect`** is a **heatmap**: nominal x and y form the grid, `color` gives the cell value.

An optional `domain: [min,max]` on a quantitative primary `encoding.y[]` pins that value axis. It is
for semantically stable ranges such as a normalized index centered on 100. Channels sharing the axis
must declare the same domain, and a bar/area domain must include zero. Rendering fails when data or a
reference overlay falls outside the domain, so an old range cannot silently clip a new extreme.
- **`area`** is a line with the region between it and the zero baseline filled (translucently, so
  overlapping series stay readable). It resolves to the same series shape as a line, so every line
  channel — multi-series y, `color` split, `axis: "y2"`, `sort`/`limit` — works unchanged.
- **`candlestick`** draws one OHLC candle per record: a high–low wick behind an open–close body,
  green when the close is at or above the open and red otherwise (a doji keeps a 1px body — the
  international market colors). It requires `data.kind: "price"` and reads the kind's canonical
  `open`/`high`/`low`/`close` fields directly, so the encoding needs only `x`; `color` and `size` are
  rejected. A candle missing any component is skipped (the ECharts renderer draws it as a null gap).
  Explicit `encoding.y` channels are **extra series over the candles** on the same category axis,
  each drawn by its own `mark` (`line` when unset): moving averages via `window`
  (`{"field":"close","window":25,"mark":"line"}`), and volume via
  `{"field":"volume","mark":"bar","axis":"y2"}` — bar-form extras color each bar by its candle's
  direction (green rising, red falling), and when every `y2` series is a bar the ECharts renderer
  pins the secondary axis's max at 4× the data max so the bars hug the bottom band under the
  candles, with the y2 labels and gridlines off.
- **`treemap`** draws one area-proportional rectangle per record (the industry-map view): the
  nominal `x` names each leaf, an optional single **nominal** `y[0]` groups them one level, `size`
  (required) gives the area, and `color` (required) the quantitative cell value. See "Treemap"
  below.

Channels also take per-channel options whose placement is validated (a misplaced option is an error,
not a silent no-op):

- `sort` / `limit` — on the **category-axis channel** only (`x` for line/bar/point; `y[0]` for a
  horizontal bar). See "Sort, top-N, and stacking" below.
- `stack` — on a **bar's measure channel** only (`y[0]`, or `x` for a horizontal bar).
- `mark` — on **y channels** only, and only on `line`/`bar`/`area`/`candlestick` charts: draw that
  series in its own form (`line`, `bar`, or `area`), composing a **combo chart** — e.g. volume bars
  with an index line on `y2`, the shape data articles overlay macro context with. Bars split their
  band among the bar-form series alone and draw behind lines; `stack` piles only the bar-form series.
  With a `color` split, `y[0]` is the split measure (its mark stays the chart's) and `y[1+]` are
  explicit overlay series whose mark is **required** — a total line over color-coded bars, for
  instance. Not combinable with a horizontal bar.
- `opacity` (0..1) / `width` (px) / `dash` (`solid`|`dashed`|`dotted`) — per-series style; see
  "Per-series style" below. `opacity` also sits on `encoding.color` (a shared fade for every split
  series). `width`/`dash` need a quantitative line/area series.
- `axisName` — title a quantitative value axis independently of its series ("Per-series style"
  below).
- `window` — on **quantitative y channels** of the category-x forms (line/area/bar/scatter and
  candlestick's extra series): replace the series with its **rolling mean** over the trailing N
  records (a moving average, `"window": 25` → MA25). The engine computes it in record order, before
  any `sort`; the first N-1 points — and any window containing a missing value — are NaN, so the
  smoothed series starts as a gap. Not combinable with a `color` split (the per-category slotting has
  no stable record order to average over).

`title` overrides the legend/axis text, defaulting to the field name. A y channel may set
`"axis": "y2"` or `"y3"` to plot on right-hand axes (default `"y"`), so series on different scales —
e.g. a price and an index, or two price overlays over a count series — can share one x-axis. `y3`
sits on the right, offset beyond `y2`, so both overlays keep their own scale:

```json
"y": [
  { "field": "close", "title": "Close", "axis": "y" },
  { "field": "index", "title": "Index", "axis": "y2" },
  { "field": "wti", "title": "WTI", "axis": "y3", "mark": "line" }
]
```

The SVG renderer accepts the same schema but keeps all value series on one shared scale; it does not
draw separate right-hand axes for `y2`/`y3`. Its candlestick renderer skips `y2`/`y3` extras because
mixing their magnitude into the price scale would flatten the candles.

### Figure metadata

An optional `figure` object uses the nonblank top-level `title` as its one
heading. All fields in the object are optional. `subtitle` and `guide` are
plain text above the plot. `caption`, `author`, an ordered list of `sources`
and a text `hint` follow it. Each source has a nonblank `label` and an
optional absolute HTTP(S) `href` with a host and no credentials.

`width` (320–2400 px) caps the HTML figure and sets the SVG canvas width.
`height` (300–1600 px) sets the plot height. Zero or omission uses the
renderer default. Explanatory text and the Web reader's extra annotation
rail take additional space. The option carries the metadata as
`_trackFigure` for the reader. The ECharts canvas title is then omitted.

`interaction` defaults to `explore`. `inspect` retains tooltips and data
links but freezes the visible range and series selection. `static` also
disables plot events and animation and rejects nonempty `hint`. Source
links outside the plot are independent of this setting. SVG omits `hint`
and uses a larger viewBox to accommodate wrapped text. Existing specs
without `figure` keep the renderer's own title and layout.

### Color (series split by category)

On every mark except `rect`, `encoding.color` names a **nominal** field whose values split the records
into one series per category — each drawn in its own color and listed in the legend under the category
value. One spec covers "one line per entity", grouped bars per category, or a scatter/bubble colored by
group:

```json
{ "version": 2, "mark": "line", "data": { "source": "metrics.jsonl", "kind": "metric" },
  "encoding": { "x": { "field": "time" },
                "y": [ { "field": "value" } ],
                "color": { "field": "entity", "type": "nominal" } } }
```

- `color` must set `"type": "nominal"` (on `rect` it is instead the quantitative cell value).
- It combines with a **single** `y` channel for the split itself; additional `y[1+]` channels become
  **overlay series** drawn on top of the split (e.g. a total index line over color-coded stacked
  bars). An extra channel must name its own form with `"mark": "line" | "bar" | "area"` — it reads
  its own field from the same records, so the overlay and the split always share the category axis.
- `color.colors` overrides the palette per category: `{ "colors": { "buy": "#2d6a4f", "sell": "#a32820" } }`
  draws each named category in its declared CSS color while every other category keeps its palette
  slot (an override never shifts the other series' colors).
- `color.opacity` (0..1) fades every split series — the "show the data, de-emphasize it" knob for
  charts whose emphasis rides on an overlay line.
- Categories and x labels accumulate in **first-seen order**. Each series
  reserves a palette position even if it has an explicit color. The six
  positions repeat. SVG and standalone HTML use the reader's light colors.
  The dark reader takes the corresponding dark-theme token. Specify
  `color.colors` for a category whose position can change across inputs.
  The reader preserves explicit colors in both themes.
- A category with no record at some x label contributes `NaN` there (a gap, not a zero). A repeated
  `(x, category)` pair keeps the later record's value (and the overlay series' value at that label
  likewise keeps the later record's).
- A timeline (`point` with a nominal y) treats `color` as **per-point category colors**: the lanes
  keep the nominal y, and each dot is drawn in its category's color (explicit `color.colors`
  entries, or the shared palette in first-seen dot order). `color.opacity` fades every dot. This is
  how a sector-by-time bubble chart distinguishes buys from sells, for example.

### Per-series style

A y channel styles its own series; `encoding.color.opacity` styles every split series. Both
renderers apply the same values, so a styled spec reads alike in HTML and SVG:

| Channel field   | Scope                    | Effect                                             |
|-----------------|--------------------------|----------------------------------------------------|
| `y[].opacity`   | That series              | Whole-series fade (bars, lines, area fill), 0..1   |
| `y[].width`     | That line/area series    | Stroke width in px                                 |
| `y[].dash`      | That line/area series    | `solid` (default) / `dashed` / `dotted`            |
| `color.opacity` | Every split series       | Same fade as `y[].opacity`, applied to the split   |
| `color.colors`  | Per category             | Explicit CSS color for named categories            |

```json
{ "version": 2, "mark": "bar", "data": { "source": "metrics.jsonl", "kind": "metric" },
  "encoding": { "x": { "field": "time" },
                "y": [ { "field": "value", "stack": true },
                       { "field": "total", "mark": "line", "width": 2.4 } ],
                "color": { "field": "entity", "type": "nominal",
                           "opacity": 0.42, "colors": { "east": "#cf7a4a" } } } }
```

`y[].axisName` titles a quantitative value axis independently of its series (a chart with three
series on one axis can name that axis `"score"` while the legend keeps the series names); two
channels naming the same axis differently are a validation error.

### Emphasis

The optional top-level `emphasis` list accepts `{"series":"Actual"}` for
a whole series or `{"series":"Actual","x":"W2"}` for one point. Both may
occur in the same chart or on the same series. Both names match the final
display labels exactly, including case. `x` denotes the category even for
horizontal bars. Selections are evaluated after split, filter, sort and
limit. A missing or ambiguous series, missing or ambiguous category or
nonfinite selected value fails rendering. A numeric zero is selectable.

Category-axis lines, areas, bars (including stacked bars) and scatter
charts support this setting. A nonempty list controls opacity, preserving
category colors and dash styles. Whole series draw at full opacity, with
a heavier line, larger scatter point or outlined bar. Other series use
35% opacity and a 12% area fill. A selected point gets a diamond on
lines, areas or scatter plots and an outline on bars. Within a highlighted
bar series an extra marker or value distinguishes the selected bar.
Without `emphasis` the channel styles apply on their own.

### Sort, top-N, and stacking

`sort` orders the category axis. It sits on the channel that supplies the category labels — `x` for
line/bar/point, `y[0]` for a horizontal bar — and takes one of:

| Value                      | Order                                                                    |
|----------------------------|--------------------------------------------------------------------------|
| `ascending` / `descending` | By the category **label** (numeric-aware: `"9"` sorts before `"100"`).  |
| `value` / `-value`         | By the category's **measure**, summed across series (`-value` = biggest first). |

`limit: N` on the same channel keeps only the first N categories (after the sort, when both are set)
— together they express a top-N ranking:

```json
"encoding": {
  "x": { "field": "value" },
  "y": [ { "field": "name", "type": "nominal", "sort": "-value", "limit": 5 } ]
}
```

Sorting is stable (ties keep first-seen order) and happens after series alignment, so it composes
with multi-series encodings and a `color` split. Forms without a category axis (bubble, heatmap,
timeline, treemap) reject `sort`/`limit`.

`stack: true` stacks a bar's series instead of grouping them side by side: positive values pile up
from zero, negative values pile down, per category. It sits on the bar's **measure channel** (`y[0]`
for a vertical bar, `x` for a horizontal one) and is rejected on other marks and channels. It
combines naturally with `color` (one stacked segment per category value) and with multiple y series:

```json
"encoding": {
  "x": { "field": "time", "type": "nominal" },
  "y": [ { "field": "value", "stack": true } ],
  "color": { "field": "entity", "type": "nominal" }
}
```

The ECharts renderer stacks via per-series stack groups; the SVG renderer computes the stacked
segment coordinates and spans the value axis over the stack totals.

### Filter

A `filter` keeps only records matching **all** of its conditions (logical AND). The shorthand
`{ "field": "entity", "equals": "AAPL" }` is a single equality; for multi-field, range, or period
filtering use `all` with comparison operators:

```json
"filter": {
  "all": [
    { "field": "entity", "value": "AAPL" },
    { "field": "time", "op": "ge", "value": "2026-01-01" },
    { "field": "time", "op": "lt", "value": "2026-04-01" }
  ]
}
```

`op` is one of `eq` (default), `ne`, `lt`, `le`, `gt`, `ge`. Ordered comparisons (`lt`/`le`/`gt`/`ge`)
compare numerically when both the record value and `value` parse as numbers, otherwise lexically — so
ISO timestamps and numeric fields both order correctly. Shorthand and `all` combine.

### Cross-filtering category charts

Set `figure.crossFilter` to `{"group":"week","role":"source"}` on one
overview figure and `{"group":"week","role":"target"}` on each linked
detail figure. A group name is a nonblank, trimmed single line. Names and
category labels are case-sensitive. The resolved option carries this same
object inside `_trackFigure`. Participation is explicit and requires the
default `explore` interaction.

Supported forms are line, area, bar, horizontal bar and category scatter.
Multiple aligned series, stacks and color splits keep their per-category
values. Rolling windows span categories and cannot participate. Source
figures reject `encoding.href` and `encoding.note` because clicking a point
selects its category. Targets keep their links but reject overlays anchored
to the full chart. A chart without `crossFilter` retains its usual behavior.

Each web reader Markdown view owns its groups. Other notes, panes, included
documents and previews never share selections. A source keeps its full
axis. Selecting a drawn point or using the keyboard-accessible selector
chooses an exact label. Blank labels and categories without any finite
reading cannot start a selection. Selecting the same point again, choosing
all categories or clearing the filter restores the original options.
Multiple sources in one group disable filtering and display a diagnostic.

An HTML article rendered by `track render` has the same selection behavior
within its own page. Controls appear for groups with a source and at least
one target. The selection lives only in the open page, and the original
options are retained for reset. An individual figure or SVG remains complete.
Source-note previews and navigation between notes belong to the Web reader.

A target looks up matching labels on its own category axis (y for horizontal
bars, x otherwise), after its own filters, ordering and limits. It keeps
all matching positions in order across every series, including gaps and
per-record evidence. It never recomputes totals. No matching category and
an all-missing match are distinct empty states. Zero is a valid match.
The reduced view drops the original zoom offsets and shows symbols even for
an isolated line or area value.

### Evidence on data points

All marks accept `detail`, `href` and `note` on their encoding. The resolver
keeps provenance on the source record through filtering, color splits,
sorting, limits and grouping. A later record replacing a category slot
replaces its evidence too. A rolling mean over multiple records carries no
single-record link or detail. Its raw companion series can still cite a source.

- Bubble, heatmap and timeline items carry their own record. Skipping an
  incomplete point does not shift the next point's evidence. A timeline dot
  without an optional size still represents its record.
- Treemap leaves carry evidence. Group headings have no source record.
- The four OHLC values form one candle with one source. Unsmoothed additional
  measures, such as volume, keep the evidence of the same row.
- A gauge cites the displayed reading. An explicit null clears both the
  reading and its evidence. Gauge items use `_trackDetail` for tooltip rows
  because ECharts uses `detail` for the numeric label on a dial.

In the web reader, `explore` and `inspect` figures display escaped text in
tooltips. Static figures disable point previews and clicks. Resting a hover-capable
pointer on a mark with a `note` opens the same transient note window as a
wiki link, scoped to the chart's vault. Clicking the mark opens its HTTP(S)
source in a separate tab, or navigates to its note when there is no valid URL.
The static site rewrites note IDs to public slugs and drops out-of-scope
references. Explicit detail fields remain public data. Standalone HTML and
SVG exports do not provide the web reader's note preview or navigation.

### Grid charts (heatmap, timeline)

Two drawing forms map records onto a 2D grid of `x` columns × `y[0]` rows (both **nominal**,
accumulated in first-seen order).

- **Heatmap** (`mark: rect`) colors each cell by `encoding.color.field` (light → dark, with a value
  legend); `color` is required. Repeated `(column, row)` cells draw later-record-on-top. A cell with
  no value is gray. Use it for a value-per-pair matrix, e.g. sector × quarter return.

  ```json
  { "version": 2, "mark": "rect", "data": { "source": "returns.jsonl", "kind": "metric" },
    "encoding": { "x": { "field": "time", "type": "nominal", "title": "Quarter" },
                  "y": [ { "field": "entity", "type": "nominal", "title": "Sector" } ],
                  "color": { "field": "value" } } }
  ```

- **Timeline** (`mark: point` with a **nominal y**) places one dot per record at its
  `(x column, y[0] lane)`; an optional `encoding.size.field` scales the dot radius, and each lane gets
  its own color. Use it for a swimlane event strip, e.g. events per entity over time.

  ```json
  { "version": 2, "mark": "point", "data": { "source": "events.jsonl", "kind": "event" },
    "encoding": { "x": { "field": "time", "type": "nominal" },
                  "y": [ { "field": "entity", "type": "nominal" } ] } }
  ```

### Treemap (industry map)

The `treemap` mark (ADR 0030) is the first **axis-less** form: rectangles whose **area** is
proportional to `encoding.size` and whose **color** encodes `encoding.color`, optionally grouped one
level by a nominal `y[0]` — the finviz-style industry map (leaves sized by market cap, colored by
change, grouped by sector). It reuses the existing channels; no new encoding vocabulary:

```json
{ "version": 2, "mark": "treemap", "data": { "source": "caps.jsonl", "kind": "metric" },
  "encoding": { "x": { "field": "name", "type": "nominal" },
                "y": [ { "field": "sector", "type": "nominal" } ],
                "size": { "field": "cap" },
                "color": { "field": "value", "scale": "diverging" } } }
```

- `x` (nominal, required) names each leaf; `y[0]` (nominal, optional, at most one) is the group —
  omit it for a flat treemap. `size` and `color` are required.
- Groups accumulate in **first-seen order** (deterministic, like the grid forms); within the layout,
  sizes place largest-first.
- A record without a **positive, finite size** or a **finite color value** is skipped by both
  renderers: a leaf with no area cannot be drawn, and one with no value has no color.
- The form is axis-less, so `sort`/`limit` and **all overlays** are rejected.

**`scale: "diverging"`** on `encoding.color` selects a zero-centered color ramp for a quantitative
cell value — most-negative red, neutral at zero, most-positive green (the international market
convention, matching the candlestick colors), over a domain symmetric around zero
(`±max(|min|, |max|)`). The default (empty) scale is the sequential light→dark ramp the heatmap
uses. The option is shared with `rect`, so a diverging heatmap works the same way; it is rejected
anywhere else (on other marks `color` is a nominal series split, not a value).

### Gauge (dial)

`mark: "gauge"` draws the **last value** of a quantitative `y[0]` series on a semicircular dial —
a single reading, not a series:

```json
{ "version": 2, "mark": "gauge", "title": "Pressure",
  "data": { "source": "metrics.jsonl", "kind": "metric" },
  "encoding": { "y": [ { "field": "value", "domain": [-9, 18] } ] },
  "overlays": [
    { "yfrom": -9, "yto": 0, "label": "comfort" },
    { "yfrom": 0,  "yto": 5, "label": "low" },
    { "yfrom": 5,  "yto": 10, "label": "medium" },
    { "yfrom": 10, "yto": 18, "label": "high" }
  ] }
```

- The dial's range is `y[0].domain` (`0..100` when absent); the value is the last record's `y[0]`
  field, so a rolling file keeps showing the newest reading. An explicit null clears the dial.
  Records are processed in input order; sort them chronologically in the producer.
- **Vband overlays become the dial's colored zones**: each `{yfrom, yto, label}` span maps onto the
  range and is painted green → yellow → orange → red bottom-up (cycling for more than four zones),
  with neutral gaps between unclaimed spans.
- The gauge takes one quantitative `y` channel on the primary axis and optional provenance.
  It rejects `x`/`color`/`size`, `y2`/`y3` zone axes and overlapping or non-vband overlays.
- ECharts draws the zone axis line, pointer, and the value under the dial; the SVG renderer draws
  the zone arcs, the needle, and the value with its active zone's label.

### Overlays (markers, reference lines, bands)

An overlay draws reference geometry on top of the chart. Each entry in `overlays` is **exactly one**
of five shapes, discriminated by which fields are set (a mixed entry is rejected):

```json
"overlays": [
  { "source": "events.jsonl", "kind": "event", "at": "time", "label": "title" },
  { "y": 100, "axis": "y2", "label": "threshold" },
  { "from": "2026-01-01", "to": "2026-02-01", "label": "earnings window" },
  { "yfrom": 10, "yto": 18, "label": "high zone" },
  { "x": "2026-01-15", "y": 112.5, "label": "peak before the drop" }
]
```

**Markers** — vertical lines read from a second JSONL source or carried inline, e.g. plotting news
events along a metric time series:

| Field     | Required        | Notes                                                                        |
|-----------|-----------------|------------------------------------------------------------------------------|
| `source`  | one of the two  | Path to a JSONL file, resolved relative to the spec file (like `data.source`).|
| `records` | one of the two  | Marker records carried inline (like `data.records`), keeping an annotated chart self-contained. |
| `kind`    | yes             | A canonical kind (typically `event` or `annotation`).                        |
| `at`      | no              | Field giving the marker's x position; defaults to `time`.                    |
| `label`   | no              | Field giving the marker text; defaults to `text`.                            |
| `display` | no              | `"box"` renders the markers as an always-visible **annotation rail** in the web reader (ADR 0028); see below. Category-x series forms only (line/area/bar/scatter/candlestick). |

A record with no `at` value is skipped. The marker is placed at the matching x-axis category, so the
`at` value should equal one of the x-axis labels (the renderer uses a category x-axis). Multiple
overlays accumulate.

With `"display": "box"` each marker additionally becomes a small always-visible box hugging the plot
(boxes alternate above and below it) —
date line, wrapped label, source link — staggered into lanes and anchored to its x position, so the
chart doubles as a scannable index of its evidence. The engine resolves the box content: the date is
the `at` value (an RFC3339 timestamp is trimmed to its day), the source link and its display host
come from the record's `url` (non-`http(s)` URLs are dropped), and boxes are ordered by category.
A marker whose `at` matches no x label has no box. The [Web reader](web.md) packs the rail
into lanes and resolves collisions on local and published snapshots. The standalone renderers
alternate cards above and below the plot. The ECharts page runs a small `convertToPixel`-driven script
(`boxedAnnotations`), and the SVG renderer draws the card natively (bordered rect, wrapped label up
to six lines, date, source host, and a leader to the marker). The composed article keeps the classic
marker rendering.

A marker record's provenance fields ride along automatically — no extra vocabulary: an event's `url`
becomes the marker's click-through source (the web reader opens it; the SVG renderer wraps the marker
in an `<a>`), and its `note` (a vault note id) makes the marker navigate to that note. When a datum or
marker carries both, a click opens the URL and hovering previews the note.
The static export rewrites `note` IDs to published slugs and drops
references to unpublished notes (see ADR 0027).

**Reference line** — a dashed horizontal line at a literal value (a threshold):

| Field   | Required | Notes                                                             |
|---------|----------|-------------------------------------------------------------------|
| `y`     | yes      | The value to draw the line at.                                    |
| `axis`  | no       | `y` (default), `y2`, or `y3` — which value axis the line is pinned to.  |
| `label` | no       | Literal label text drawn on the line.                             |

**Band** — a shaded x-range highlighting a period:

| Field   | Required | Notes                                                              |
|---------|----------|--------------------------------------------------------------------|
| `from`  | yes      | First x category of the range (inclusive; should match an x label).|
| `to`    | yes      | Last x category of the range (inclusive).                          |
| `label` | no       | Literal label text drawn in the band.                              |

**VBand** — a shaded y-range highlighting a value span (e.g. a target range):

| Field   | Required | Notes                                                                        |
|---------|----------|------------------------------------------------------------------------------|
| `yfrom` | yes      | Lower value of the span (must be < `yto`).                                   |
| `yto`   | yes      | Upper value of the span.                                                     |
| `axis`  | no       | `y` (default), `y2`, or `y3` — which value axis the span is pinned to.              |
| `label` | no       | Literal label text drawn in the band.                                        |

The ECharts renderer draws both band kinds as a `markArea` (xAxis for `band`, yAxis for `vband`);
the SVG renderer shades a full-width (x bands) or full-height (y bands) translucent rectangle,
clamped to the plotted value range. Unlike a reference line, a vband shades a span rather than
marking a single value, so stacked zones — high / medium / low — can be drawn behind a series.

**Callout** — a text bubble pointing at one data point, for narrative annotation:

| Field   | Required | Notes                                                               |
|---------|----------|---------------------------------------------------------------------|
| `x`     | yes      | The point's x category (should match an x label). Its presence is what distinguishes a callout from a reference line. |
| `series` | one of the two | Exact displayed series name. Read the value and axis from the selected datum. |
| `y`     | one of the two | A fixed coordinate on the primary axis.                       |
| `label` | yes      | Literal bubble text.                                                |
| `href`  | no       | HTTP(S) URL without credentials. Overrides the selected reading's source. |

An annotation on a rolling mean over multiple records has no single input
link to inherit. Set its own `href` to cite a source for the aggregate.

Series callouts work on category-x line, area, vertical bar, scatter and candlestick
charts. The selector runs after filtering, windows, category splitting, sorting and
limiting. A missing or ambiguous series or category, a gap, or a non-finite reading
is a render error. A stacked bar's label reports the segment value at its cumulative
endpoint. An explicit `href` wins over the datum's `encoding.href`. Links in the
source list must use HTTP(S) without credentials. Literal `x` and `y` coordinates
keep their existing behavior, including skipping unplaceable coordinates in SVG.

The Web reader groups colliding labels in plot pixels. The first label follows
overlay order and `+N` counts the others. Resize, zoom and legend selection update
the groups. A button outside the chart's image role opens the readings, labels and
sources. Static figures expose the list without opening a dialog. Standalone HTML,
composed articles and SVG retain the full text and links below the plot. SVG keeps
secondary candle-axis annotations in the list when that axis is omitted.

Source marker overlays need file IO, so they resolve in the CLI; line/band/vband/callout overlays
(literal values) and inline marker records travel with the spec and resolve in `Spec.Resolve`, which
is why they also work for embedded assets (below).

### Inline data (self-contained specs)

A spec carries its data either by `data.source` (an external JSONL file) **or** by `data.records` (an
inline array), never both. Inline data makes a spec self-contained — a single file is a complete chart
— which is what the embedded-asset path (below) needs. Inline numbers decode as `float64` (not
`json.Number`); `Record.Float` reads them the same way.

```json
{ "version": 2, "mark": "line", "data": { "kind": "metric",
    "records": [ { "name": "PI", "time": "01", "value": 100 }, { "name": "PI", "time": "02", "value": 110 } ] },
  "encoding": { "x": { "field": "time" }, "y": [ { "field": "value" } ] } }
```

### Embedding a chart as an asset

A self-contained spec saved as a `.viewspec.json` **asset** becomes a chart when a note or doc embeds
it as an image:

```markdown
![Close](assets/chart.viewspec.json)
```

`track export-site` (`internal/track/site`) detects a `.viewspec.json` asset reference, resolves it to
its ECharts option (`render.EChartsOptionFromSpecDir`) at build time, writes the option into the
published `assets/`, and rewrites the reference — the frontend embed fetches it and
draws an interactive chart with its bundled ECharts. The option is generated display data, so it is
published locked like the data bundle ([ADR 0069](../adr/0069-the-published-data-bundle-is-locked.md)):
the file is `<slug>.echarts.bin` while the reference keeps saying `.echarts.json`, which is how the embed
knows it is a chart. Embedded charts must use inline `data.records`
(an asset is resolved in isolation, with no spec-relative file to read); source marker overlays and
`data.source` are not supported on this path, but line/band overlays (literal values) and inline
marker records (`overlays[].records`) render. This works in both local and published interactive snapshots.

### Embedding a chart in a note (fenced `viewspec` block)

A View Spec written directly in a note body renders as a chart, the same way a fenced ` ```mermaid `
block renders as a diagram. Fence the block with the language `viewspec` and write a single View Spec
(JSON, as above) as the body:

````markdown
```viewspec
{ "version": 2, "mark": "line", "title": "PI",
  "data": { "kind": "metric", "source": "metrics.jsonl" },
  "encoding": { "x": { "field": "time" }, "y": [ { "field": "value" } ] } }
```
````

The Go engine resolves each `viewspec` block to a fenced `echarts` block when it builds
the [Web reader](web.md) snapshot. The frontend loads ECharts on demand, displays
tooltips and handles legend toggles. The resolved option includes the plotted data.
The reader needs no chart API or direct access to the vault.

Reload `track web` after editing a note or data file. For an interactive static site,
run `track export-site` with `--frontend` and `--out` and deploy the rebuilt snapshot.

Unlike the isolated `.viewspec.json` asset path, a fenced block may use `data.source` (and
`overlays[].source`): paths resolve **inside the vault's `data/` directory**. Absolute paths and `..`
traversal are rejected, so a note cannot read files outside the data directory. Inline `data.records`
works as well and keeps the block self-contained.

An invalid spec or unreadable data produces an inline error blockquote followed by
the source as a JSON code block. The rest of the page remains readable.

### Resolution semantics

Each `track render` invocation reads and decodes a JSONL path on first use. A
chart, its source overlays and every chart and table in the same article share
the decoded rows. Each use still validates the rows against its own declared
kind. Inline records remain local to their spec.

An interactive site build shares these reads across all notes, including
[metrics dashboards](metrics-dashboards.md). Standalone file paths and
vault-relative paths use separate scopes. Embedded sources stay under their
data directory, including when following symlinks. Dashboard targets still
require bare filenames. Equivalent spellings such as `values.jsonl` and
`./values.jsonl` share a normalized path where both are allowed.

The first open or decode error for a path is retained for that operation.
Rerendering or rebuilding starts with no stored reads. Different files are
loaded independently, so there is no common timestamp across paths.

Applying a spec to records (`Spec.Resolve`) first derives the drawing form from the mark and channel
types, then produces the aligned data that form needs (category-axis series, horizontal bars, linear
bubble points, or a grid), recorded on `Resolved.Chart` so a renderer switches over one concrete shape:

- Records failing the filter are dropped.
- For the series forms, each surviving record contributes its `x` (or, for horizontal bars, its nominal
  `y`) as a label and each measure field as a series value.
- With a `color` channel, records are instead grouped by the color field's value: one series per
  category, aligned to the shared label axis with `NaN` gaps (see "Color" above).
- A record **missing a numeric value** contributes `NaN`, which renders as a gap (not a zero).

## Rendering

Renderers live in `internal/track/render` behind a `Renderer` interface and a name registry, so new
output formats can be added without changing the model or the spec.

### Readability checks

`track render --spec chart.json --lint [--renderer echarts|svg]` checks a
single chart. It resolves the data and overlays as for rendering, validates
explicit domains and writes no files. Supplying `--out` or an article is an
error. Invalid input and unknown renderers retain the usual JSON error and
exit status 1. A completed check exits 0 even when it finds warnings.

The JSON report includes `renderer`, resolved `chart`, reference `width` and
`height` in pixels, `background` and a `warnings` array. An empty array means
the checks found no issues within their scope. Each warning has a `code`,
`location`, `evidence` and `suggestion`. Locations such as `series[1]` and
`x.labels[2]` index the resolved chart from zero after filtering, splitting
and sorting, so an index can differ from the source row or encoding channel.

| Warning | What to inspect |
| --- | --- |
| `low-contrast` | The series color has less than 3:1 contrast against white. |
| `duplicate-color` | Two series have the same visible RGB value, including palette wraparound. |
| `unchecked-color` | The color is outside the supported hex syntax. Check it manually. |
| `label-overlap`, `label-overflow` | Estimated category labels collide or extend past the canvas. |
| `legend-overflow`, `legend-scroll` | The SVG legend may extend beyond the plot or the HTML legend may need scrolling. |
| `narrow-data-range` | A nonconstant range uses less than 10% of an explicit primary domain. Keep a shared scale if needed for comparison. |
| `unchecked-chart` | Gauges and treemaps require manual inspection. |

Color checks cover line, area, bar (including horizontal), scatter and bubble
series. They use the series palette or category overrides with configured
opacity applied once in both SVG and ECharts. Areas and bubbles
use their outlines. `#RGB`, `#RGBA`, `#RRGGBB` and `#RRGGBBAA` are composited
on white, rounded to 8-bit channels and compared using linear sRGB luminance.
The 3:1 threshold is a review prompt. The check does not simulate a different
reader theme, marks on top of other marks or color vision differences.

Layout estimates use the figure dimensions when present and an 800 × 480
reference for ordinary charts. An HTML figure without an explicit height uses
360 px. SVG checks respect its tick interval and fixed legend rows. HTML
checks estimate the demand before ECharts can hide ticks or scroll the legend.
The browser may fit a chart to a smaller container. Candlesticks get category
and legend checks. Heatmaps and timelines get category checks only. The check
does not measure fonts, numeric ticks, annotations or surrounding figure text.

The range check covers category-x series with one explicit value axis and
includes zero for bars and areas. It skips gaps, stacks, extra scales,
reference lines, value bands and callouts. See the
[weekly issues example](../../examples/chart-readability/README.md) for a
reproducible check before and after changing a spec.

### `echarts` (default)

Emits a self-contained HTML page that loads **Apache ECharts from a CDN**, pinned to the exact
version the web frontend bundles (`web/package.json`; a render-package test guards the pin — see
ADR 0029), and draws the chart into a full-page container. The page is
interactive — hover tooltips (axis-slice on category charts, per-item on point-shaped ones), legend
toggling, and window-resize tracking come with the library. The Go renderer emits a
**pure-JSON ECharts option** (`render.EChartsOptionJSON`). Standalone charts, composed
articles and the Web snapshot builder all use it.

- `line`/`bar` marks map directly to ECharts series over a category x-axis; an `area` is a `line`
  with an `areaStyle` filled at the same 30% palette opacity as the SVG renderer.
- A `bar` with a nominal y renders with the categories down an inverted y-axis (first label on top),
  for rankings; a stacked bar joins its series into one stack group.
- A `candlestick` maps to the native candlestick series (item order `[open, close, low, high]`), with
  the SVG renderer's rising-green/falling-red colors; a candle missing a component is a null gap.
  Its extra y channels follow as ordinary line/bar/area series (the candles hold palette slot 0, so
  extras pick up the palette from slot 1, matching the SVG renderer); bar datums carry per-item
  rise/fall colors, and an all-bar `y2` gets the label-less, 4×-max bottom-band axis described above.
- A `point` with a nominal x (scatter) uses the category axis; a quantitative x (bubble) plots over
  linear axes with a **per-item `symbolSize`** (2× the resolved radius), so the option stays pure JSON
  — no size callbacks; a nominal y (timeline) is a category-lane scatter sized the same way.
- A `rect` (heatmap) uses the native heatmap series with a `visualMap` spanning the same light→dark
  teal ramp as the SVG renderer. With `scale: "diverging"` the map runs the market red→neutral→green
  over a zero-symmetric domain instead.
- A `treemap` uses the native treemap series: leaves carry `[size, value]` items (nested under
  first-seen-order group items, which label their band via `upperLabel`) and a continuous
  `visualMap` on dimension 1 colors the cells — sequential by default, the diverging market ramp
  with `scale: "diverging"`. Breadcrumb and click-zoom are disabled: the map is a static overview,
  not a drill-down.
- A series with `axis: "y2"` is bound to a right-hand secondary value axis (its gridlines kept off the
  chart area); single-axis charts define one axis.
- Generated series and timeline dots carry `_trackPaletteSlot` for default colors.
  The reader uses this index in the active theme. A timeline uses lane order
  or first-seen category order. Dashboard IDs reserve positions across periods.
  Raw ECharts inputs keep their existing ID/name ordering. Heatmaps and
  treemaps share quantitative scales. Negative and positive endpoints match
  the candle colors. `NaN`/`Inf` values are emitted as JSON `null` (a gap).
- **Interactions are derived mechanically** from the drawing form — no spec vocabulary: every
  category-x chart gets an inside (wheel/pinch/drag) x zoom, one with more than 30 categories also
  gets a range slider, and the axis tooltip's pointer is a band shadow on bar-shaped charts and a
  crosshair on continuous ones.
- **Overlays** map to built-in mark geometry on the first series: markers as vertical `markLine`
  entries at their category, reference lines as dashed horizontal `markLine` entries (a `y2` line
  rides a y2-bound series and is dropped without one, like the SVG renderer), bands as shaded
  `markArea` ranges.
- A `display: "box"` marker's item additionally carries the engine-resolved `"box"` payload (date and
  source host) the web reader's annotation rail draws; the classic label stays on the item, so a bare
  `setOption` consumer — this standalone page, the composed article — renders today's marker look and
  simply ignores the payload (ADR 0028).
- The page requires network access at view time to load ECharts.

### `svg`

Emits a **static, self-contained SVG** — no scripts, no CDN, no network access at view time — so the
output embeds directly in notes, emails, or a static site:

- line/area/bar/scatter are drawn over a category x-axis (bars are grouped per series — or stacked
  with `stack: true` — and a nominal-y bar runs categories down the y-axis for rankings; an area
  fills each series down to the zero baseline at 30% opacity, broken at NaN gaps like its line).
- A candlestick draws a high–low wick and an open–close body per category, green for a rising candle
  and red for a falling one; the OHLC component series are not listed in the legend. Its extra y
  channels draw over the candles on the price scale (moving-average lines, rise/fall-colored bars);
  a `y2`- or `y3`-bound extra is **skipped** — this renderer has a single value scale, and stretching the
  price axis to a volume magnitude would flatten the candles, so dropping the series is the
  documented degradation (like `display: "box"` below) and the legend lists only what is drawn.
- A bubble (quantitative-x point) is drawn over **linear** x and y axes (one circle per `{x, y, r}`
  point, sized by `size`); a point missing x or y is skipped and a missing/non-positive radius falls
  back to a small default, like the ECharts renderer.
- A treemap is laid out with a deterministic **squarified** algorithm (Bruls et al., in Go, no
  dependencies): groups partition the plot by their summed size and get a heading band and frame,
  leaves fill their group's region, and a leaf is labelled only when the text fits its cell. Colors
  interpolate the same sequential or diverging ramp the ECharts `visualMap` gets, so both outputs
  read alike.
- The value axis spans the data range; bars pin the baseline to zero.
- `NaN`/`Inf` values are gaps: a line breaks its segment, a bar/scatter/bubble point is omitted.
- **Overlays** mirror the ECharts mark geometry: markers are vertical lines at the matching category
  label; reference lines are dashed horizontal lines (the SVG renderer has a single value scale, so
  `axis: "y2"`/`"y3"` is treated on that shared scale; a line outside the data's value range is skipped); bands are translucent
  rectangles spanning the `from`..`to` category slots (inclusive), drawn behind the series. A marker
  overlay's `display: "box"` is ignored — the classic marker rendering is the documented degradation
  (ADR 0028), like note references staying inert here.

Select it with `track render --renderer svg --out chart.svg`.

## Article (composed document)

Write an article as Markdown with top-level `viewspec` fences. The first
level-one heading supplies the page title. The renderer parses the whole
document so reference links can cross figures. Each run of prose and
each complete chart becomes one item in `render.Document`. Quoted, nested
and incomplete fences remain code. A malformed chart fails the command
with the chart number before the destination is written.

By default Markdown uses inline records only. `--data-dir DIR` enables
relative chart and overlay paths confined to DIR. One dataset snapshot
serves all charts in the article. Only the chart fences have special
meaning here. Use site export for note navigation and vault embeds.

The JSON article form in `internal/track/article` supplies the same items
from a `blocks` array and also supports filterable data tables.

```json
{
  "version": 1,
  "title": "Market narrative",
  "blocks": [
    { "markdown": "# Overview\n\nNarrative text with **bold** and [links](https://example.com)." },
    { "chart": { "version": 2, "mark": "line", "data": { "source": "metrics.jsonl", "kind": "metric" },
                 "encoding": { "x": { "field": "time" }, "y": [ { "field": "value" } ] } } },
    { "markdown": "Commentary between charts." },
    { "chart": { "version": 2, "mark": "bar", "data": { "source": "ranking.jsonl", "kind": "metric" },
                 "encoding": { "x": { "field": "value" }, "y": [ { "field": "name", "type": "nominal" } ] } } },
    { "table": { "data": { "source": "trades.jsonl", "kind": "event" },
                 "columns": [ { "field": "time", "label": "Date" }, { "field": "entity" } ],
                 "filter": true } }
  ]
}
```

- Each block sets **exactly one** of `markdown` (prose), `chart` (an inline View Spec as above), or
  `table` (a data table over a single source).
- Chart and table data sources (and chart overlays) resolve relative to the article file, like a
  standalone spec.
- A **table** projects its source records onto the named `columns` (one row per record; a missing
  cell renders empty so rows stay aligned). `filter: true` adds a client-side text filter box that
  hides non-matching rows. Tables render as server-side HTML and need no CDN, so they work offline.
- Both forms produce the same HTML page. Goldmark with GFM extensions
  renders prose during export and discards raw HTML. Only charts load
  ECharts. Only filterable tables include the filter script.
- `--layout flow` preserves document order in a single column. With
  `--layout beside`, a prose item immediately followed by a chart shares
  a row at viewport widths of 56 rem and up. Source order stays intact.

## CLI

For a read-only report, use the [readability check](#readability-checks).
To write a document, use the following form.

```
track render --spec <spec.json> --out <file> [--renderer echarts]
track render --spec <article.md> --out <file.html> [--data-dir DIR] [--layout beside]
```

- Writing a document requires `--spec` and `--out`. Rendering resolves JSON
  chart sources relative to the spec file. Markdown uses the explicit data
  directory described above.
- `.md` and `.markdown` files and JSON with a top-level `blocks` array
  produce an **article**. Other JSON describes a single chart. The output
  must be a different file from the input.
- Independent of the note index/store — works on any canonical JSONL, in a vault or not.
- On success prints JSON: `{"path": "...", "renderer": "echarts", "records": N}` for a chart, or
  `{"path": "...", "renderer": "echarts", "blocks": N}` for an article.
- Errors print `{"error": "..."}` with exit code 1, like other track commands.

Examples:

```sh
track render --spec chart.json --out chart.html
track render --spec article.json --out article.html
```

## Map fences

A `map` fence takes body lines and an empty info-string tail. Specify the center with both `lat` and `long` or with `center: @name`. Coordinates are finite numbers in the inclusive ranges −90 to 90 and −180 to 180. `zoom` defaults to 10 (integers 0–19) and `type` defaults to `roadmap`. Repeated `marker` lines carry an icon name, a coordinate pair or `@name`, a wiki link and a plain-text description that may contain commas.

```map
lat: 29.245
long: 50.31
zoom: 11
type: satellite
marker: default, 29.245, 50.31, [[カーグ島]], 石油積出港
```

A `place` names a pair of coordinates. The name is trimmed, case-sensitive, nonempty, comma-free and cannot begin with `@`. References work before or after the declaration, within the same rendered note. Only actual map fences contribute places. Examples in other code blocks, included notes and previews have separate scopes. A local definition takes priority. Repeating a name in one map is invalid. Across maps, equal definitions agree and differing definitions make the name unavailable to maps with no local definition.

```map
place: City Hall, 35.6896, 139.6917
place: Meeting point, 35.6903, 139.6941
marker: building, @City Hall, [[Embeds##Google Maps|City Hall]], Main building
marker: flag, @Meeting point, [[Maps]], Example meeting point
```

Without an explicit center, at least one marker is required. A single marker or an explicit zoom selects the first marker as the center. Otherwise Leaflet fits all markers with padding and a maximum zoom of 16. The first marker supplies the fallback OpenStreetMap link in this case.

Marker icons come from a fixed set of bundled Tabler glyphs. `building`, `cafe`, `camera`, `flag`, `park` and `train` have distinct shapes. `default` and unknown types use the generic pin. Each marker has a keyboard-accessible name including its display label and icon type. Popups use the shared wiki-link component, including display aliases. Descriptions render as text. Marker input never supplies an icon URL, CSS class or HTML.

Leaflet loads on demand. `roadmap` uses OpenStreetMap, `satellite` Esri World Imagery, `hybrid` imagery plus reference labels, and `terrain` Esri World Topo Map. Attribution remains visible. Place resolution stays local. Tile requests disclose the visible area to the tile provider. Invalid input and unresolved references remain code. Initialization or tile failure offers an OpenStreetMap link. External geocoding, query-driven markers, arbitrary icon assets and old `:lat`/`:lon` arguments are unsupported.
