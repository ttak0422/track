> Apply the reader styles to local and published pages. Editing controls are historical. See [ADR 0088](../adr/0088-markdown-in-neovim.md).

# Web Design Master

The reference for styling web UI (`web/src/styles.css`). When adding or
restyling a control, pick exactly one variant below and follow its recipe. If
none fits, extend this document first — do not invent a one-off treatment.

## Principles

- **One reading surface.** The desktop rail occupies a fixed strip of `--bg`
  along the left edge. A hairline separates it from the full-height reader on
  `--panel`. The note and its related links share that surface.
- **Use one accent for orientation.** Use `--mark` for the current page,
  the active heading in Contents, keyboard focus, the search cursor and the
  graph's centre node. Charts and diagrams use color to distinguish their data.
- **Heading hierarchy by size and space.** Body headings share one ink and
  weight, with descending sizes and leading space. They carry no rules or
  decorative prefixes, and every rank is larger than bold body text.
- **Two measures by default.** Prose reads at `--measure` (40em ≈ 42–48 Japanese
  characters); charts, tables, and code blocks run the full column; SVG diagrams stay within prose. The
  Content width setting may widen the prose measure through `--content-measure`,
  while the default difference keeps visualizations reading as content rather than chrome.
- **Keep boundaries light.** Hairlines separate navigation from the article.
  Use a soft fill to reveal an icon button's target and a quiet chip to keep a
  control legible over content. Reserve shadows for floating layers and the
  mobile menu buttons.
- **Tokens only, defined once.** Every color and corner radius comes from the
  custom properties at the top of `web/src/styles.css`; components never
  hardcode hex values or raw radii. Font sizes in chrome scale via
  `calc(...px * var(--font-scale, 1))`.
- **Keep previews predictable.** Hover can reveal controls over media and
  preview a resolved wiki link, graph node or external URL. Delay link
  previews so moving across several links does not open each one in turn.
  Leave pending and unresolved links alone. Keep controls visible on devices
  without hover, where tapping a link follows it directly.
- **Give touch a single action.** History, Hierarchy and Settings open on
  hover and toggle on click. Use `hoverOpen` to ignore touch pointer entry
  before a tap. When a panel also opens on focus, check `:focus-visible` so
  the focus event from a tap does not compete with the click. Search opens on
  an explicit action.

## Tokens

Ten carry the whole interface. Light and dark are the same design with the
values swapped; nothing else branches on theme.

| Token | Role | Light | Dark |
| --- | --- | --- | --- |
| `--bg` | Navigation rail and page ground | `#fbfaf8` | `#141618` |
| `--panel` | Reading surface and floating layers | `#ffffff` | `#191c1e` |
| `--panel-soft` | Sunk ground: code blocks, inputs, and quiet controls | `#f3f2ee` | `#212528` |
| `--text` | Body ink | `#1a1a18` | `#e9e9e4` |
| `--muted` | Secondary ink: chrome at rest, inline code, table cells | `#5e5d58` | `#a2a29b` |
| `--faint` | Tertiary ink: meta, labels, and captions' sources | `#6f6e68` | `#8c8c84` |
| `--line` | Hairline | `#e6e4de` | `#282c2f` |
| `--line-strong` | Stated rule: link underlines, table headers, and scrollbar thumbs | `#c7c5bd` | `#3e4347` |
| `--line-node` | Graph node outlines | `#8e8c84` | `#6e7478` |
| `--mark` | Current page, active heading, focus ring and central graph node | `#c13a1e` | `#f4785e` |

`--mark` is the only colored token the chrome carries, and it colors text and
fills as well as rules — the keyboard cursor's bars, a filled `.primary-button`
with a white label — so both values clear AA on every ground they land on
(5.4:1 on the sheet in light, 6.3:1 in dark). It never shares a declaration with
`--text`: re-branding the salient must not reach body ink.

The three inks are a contrast ladder, not a fade: `--faint` is the quietest
step that still clears WCAG AA (4.5:1) on both the sheet and the sunk ground,
because everything it carries — labels, meta, and caption sources —
source — is text someone has to read. A quieter tertiary is not available; if
something needs to recede further than `--faint`, it is a rule or a shape, not
smaller greyer type.

Visualizations keep their own palette — the only place on the page where several
colors meet: `--chart-1..6` and `--chart-ramp-*` (series and heatmap ramp, read
by `echartsTheme.ts`), plus `--danger` for destructive intent and unresolved
links. A control in the chrome never reaches into this palette; it has `--mark`
and nothing else. `--danger` is the near neighbour of that vermilion, so the two
are told apart by shape rather than hue: danger is a dotted underline or a
filled destructive button, the mark is a solid rule, ring, or node.
Categorical charts start with ink and vermilion, then supporting colors. Reader line/area series
also use six pattern/point combinations and a plain-text key, so color does not carry identity alone.
The default categorical strokes must clear 3:1 on `--bg`, `--panel`, and `--panel-soft` in both themes;
custom palettes remain the author's responsibility.

Non-color tokens: `--font-sans` (IBM Plex Sans JP for the reading surface),
`--font-mono` (the one mono stack: code, the editor, section labels),
`--measure` (the prose column), `--radius-sm` (4px, badges and inline chips),
`--radius` (6px, controls and inputs), `--radius-lg` (8px, panels and
floating layers). Those three are the whole radius scale — a control that
wants a corner takes one of them, not a new number. Drawn shapes are not on
the scale and keep their own geometry: icon glyphs, heatmap cells, pills
(`999px`), circles (`50%`).

### One definition per value

Each token is declared **once**, as `light-dark(<light>, <dark>)` on `:root`.
The manual override works through `color-scheme` (`:root[data-theme="dark"]`
sets it to `dark`, `[data-theme="light"]` to `light`), so there is no second
copy of the dark palette to drift out of step with the first.

Every color token is registered with `@property … syntax: "<color>"`. That is
not decoration: `getComputedStyle().getPropertyValue()` on an *unregistered*
property hands back the literal text `light-dark(#fbfaf8, #141618)`, and the
ECharts theme, the Mermaid config, and the graph canvas all read their colors
that way. Registered, the same call returns the resolved `rgb(...)` for
whichever mode is live. A new color token is registered with the rest or it
breaks those three surfaces silently.

## Type

Body headings use one descending scale, relative to the prose size.

| Role | Size | Weight |
| --- | --- | --- |
| Body | 16px / 1.85 | 400 |
| Body `h1` | 26px / 1.5 | 700 |
| Body `h2` | 23px / 1.5 | 700 |
| Body `h3` | 21px / 1.5 | 700 |
| Body `h4` | 19px / 1.5 | 700 |
| Body `h5` | 18px / 1.5 | 700 |
| Note title (`.note-title`) | 28–40px / 1.3 | 700 |
| Meta, captions, tables, the aside | 13–14px | 400 |
| `.label` (section label) | 11px, `.12em`, uppercase, `--faint` | 500 |

The note title uses `clamp(28px, 2.8vw, 40px)` multiplied by the reader’s font
scale, with `-0.025em` letter spacing and `0.75em` below it. On a full page, a
plain-text `h1` that exactly matches the title and opens the Markdown body
serves as the title. Keep its anchor, source lines and position in the outline,
including the numbering of later headings with the same text. The title still
offers its copy button. Preserve distinct, formatted or later headings. A
floating note has its own title bar and renders the complete Markdown body.

Body `h1`–`h5` all use `--text`, weight 700, and line-height 1.5, with no
border or generated symbol. Their sizes descend from 26px to 18px at the default
16px prose size and follow the font-size setting. Even `h5` stays larger than
inline bold. Leading space descends with rank: 44px for `h1` and `h2`, 32px for
`h3`, 26px for `h4`, and 22px for `h5`. Paragraphs and lists lead with 13px,
list items with 7px.

## The reading surface

- The reader column is `--content-width` (880px by default, and a setting).
  Charts, tables, and code blocks fill it; inline diagrams keep the prose cap.
- The optional `.note-context` row places breadcrumbs and properties above
  the title. It wraps within the main column. When enabled, sharing actions
  follow the body in the same column.
- Prose, including the title, defaults to `--measure` and follows the Content
  width setting through `--content-measure`. The cap applies to
  `.markdown-view > *`. Full-width blocks opt out by name.
- Body copy carries no color and no background. Links are ink with a
  `--line-strong` underline (see variant 8); inline code is mono and `--muted`
  with no chip, because a filled chip in a Japanese line makes the line ripple.
- An inline SVG diagram and its control bar share the surrounding prose measure. First paint and
  Reset fit the whole diagram width inside that local frame, even when a very wide diagram needs
  small text. Its popup and zoom controls remain available for detail. Explicit pan/zoom clips
  inside the frame without widening the page. Resizing refits an untouched view; an explicit pan
  or zoom stays put until Reset, whose target follows the latest width.
- At 1100px and wider the main column is centered in the space beside the
  note's aside. Below 1100px the aside follows the article. The reader scrolls
  the whole page, including the title and breadcrumbs.

### Note flag watermarks

Author-assigned note flags are content annotations, not chrome accents. Behind the
note body, `DEPRECATED` uses `--note-flag-deprecated` (red) and `CONFIDENTIAL` uses
`--note-flag-confidential` (blue). Their distinct uppercase words and separate lines
carry identity without relying on color alone. Both tokens are registered theme pairs;
`--note-watermark-opacity` controls their shared strength without fading the prose.
The masks stay below content and take no selection or pointer events. List badges
retain their existing treatment. A confidentiality marker is not access control.

### Scrollbars

Visible overflow uses the same quiet scrollbar everywhere: an 8px thumb,
transparent track, and a rounded `--line-strong` thumb with a transparent
inset. Hover moves the thumb to `--muted`. Scrollers whose chrome would compete
with the content — code blocks, the rail and preview panes — may
keep their bars hidden.

The ordinary read-only note uses the reader's visible scrollbar; its thumb
belongs to the reading surface rather than to the surrounding workspace chrome.

### Search matches

Search results use a semantic `<mark>` around the matching text only. The mark
inherits the surrounding ink, uses `--panel-soft` with `--radius-sm`, and takes
`font-weight: 500`; the result row itself stays flat, with the keyboard cursor
remaining an inked edge.

### Source-line marker

The left gutter shows a faint label such as `~400` beside the first rendered
block in each hundred-line band of the source. The marks use the source lines
stamped on each block and scroll with the prose. Skip the first band and hide
the gutter at 540px and below. The labels ignore pointer events and carry
`aria-hidden`.

## Variants

### 1. Text control — the default for chrome

Toggles and segmented modes use plain text directly on the app surface.
Leave off borders, fills and corner radii.

- Rest: `color: var(--muted)`.
- Hover / `:focus-visible`: `color: var(--text)`.
- Active/selected: `color: var(--text)` plus `font-weight: 500`, or `--mark`
  when a mode is active.
- Use `.graph-reset` as an example. Rail buttons use variant 7.

### 2. Quiet chip — a control resting on content

Controls that sit on top of media, diagrams, or canvases and need separation
from what is beneath them.

- `background: var(--panel-soft)` (or a translucent `--panel` mix over
  images/video), `border: 1px solid var(--line)`, `border-radius: var(--radius)`.
  No shadow.
- Usually hover-revealed: `opacity: 0`, switched to `1` on the container's
  `:hover` / `:focus-within`.
- Canonical: `.media-control`, `.pdf-deck-nav`.

Diagram controls do not rest on content at all: an inline diagram gathers every control it has —
the fold chip at the left, the rest at the right — into one strip on the frame's own ground above the
drawing (`.mermaid-bar`). The strip uses the sunk `--panel-soft` ground, `--radius`, and a small
padding inset; its glyphs take variant 7, whose hover/focus surface is `--panel` so it remains legible
against the strip. A chip floating in the drawing's corner lands on whatever the diagram put there,
and a control a reader has to look *past* is worse than one they have to look for. Off the drawing
there is nothing to obscure, so the strip waits for no hover either — which is also the only
way a touch pointer ever reaches it. A popup keeps its floating cluster:
its drawing is fitted inside the window's own padding, so the corner is already clear.

Media and deck controls remain quiet chips when their underlying content needs a separating surface.

### 3. Floating layer — the only layer that floats

Menus, previews, the search popup and modal dialogs sit above the page. A
soft shadow separates each floating surface from the content below.

- `background: var(--panel)`, `border: 1px solid var(--line)`, soft
  `box-shadow`. Items inside are text controls (muted rows that ink on hover).
- Canonical: `.menu-panel`, `.note-menu-panel`, `.modal-card`.
- A selection action popover is this same floating-layer variant: it is anchored just
  outside an explicit text selection, never opened by hover, and its press preserves
  the selection it acts on. Its actions sit inside the panel as variant 1 text
  controls, and one selection may offer several — the note's copy popover pairs an
  agent-facing range reference with the selected lines' markdown source.
- A click on ordinary text or blank space in the main note moves kept and
  pinned floating notes and media to the edges. Each window leaves a handle
  on the left or right. Activating a handle restores just that window to its
  previous position. Links, controls and text selection keep their own behavior.
  Hover-only previews follow their usual dismissal rules.
- **A lightbox carries its own way out.** Esc and a click past the modal close
  it, and a modal sized to fill the window leaves neither: the backdrop is a few
  pixels wide, and a phone has no Esc. So each one takes a `.lightbox-close` in
  its top-right corner — placement only, the button keeping its own surface's
  icon-button treatment (`.mermaid-control`, `.graph-reset`).

### 4. Filled action — modal decisions only

Bordered/filled buttons are reserved for a modal's action row, where a
destructive choice needs weight the flat idiom cannot give.

- Neutral: hairline border, transparent fill. Destructive: `.danger-button`
  filled.
- Canonical: `.modal-actions button`, `.modal-actions .danger-button`.

### 5. Underline input — text entry

Single-line fields carry editability with a bottom hairline, not a box.

- `border: 0; border-bottom: 1px solid var(--line);` transparent background;
  focus moves the line to `--mark`.
- Canonical: `.home-hero .searchbox input`, `input.modal-input`.
- A numeric setting is the same field with `type="number"` and `min`/`max`/`step`,
  so the native spinner and the arrow keys do the stepping and nothing has to be
  drawn for them. It is sized to the digits it holds rather than to its container,
  and its unit stands beside it as plain text — a field with no box has nowhere to
  put a suffix. Canonical: `.size-input` (Settings > Text size).
- Exception: the multi-line editor textarea keeps a boxed `--panel-soft` field.

### 6. Section label — the caption naming a region

Small caps that title a chrome region or annotate content (CONTENTS,
BACKLINKS, a code block's language, an OGP card's site name).

- `font-family: var(--font-mono)`, `calc(11px * var(--font-scale, 1))`,
  `font-weight: 500`, `letter-spacing: 0.12em`, `text-transform: uppercase`,
  `color: var(--faint)`.
- One shared rule near the top of `styles.css` carries the typography; each
  site keeps only its own margins. Add new labels to that rule rather than
  restating the recipe.

### 7. Icon button — a glyph whose target is invisible

An icon button, such as the wiki preview's expander, looks like a text
control (variant 1) at rest. Its glyph is smaller than the area that responds
to a click. Hover and keyboard focus reveal the full target.

- Rest: `color: var(--muted)`, transparent background, no border.
- Hover / `:focus-visible`: `color: var(--text)` plus
  `background: var(--panel-soft)` and `border-radius: var(--radius-sm)`. The
  fill is `--panel-soft` — a surface — never `--line`, which is a hairline.
- The hit target stays at least 24px even when the glyph is half that; the fill
  is what makes the target legible.
- Rail buttons (`.rail-button`) have 40px square targets. An expanded panel
  keeps its button's hover fill. A link with `aria-current="page"` uses
  `--mark` for its glyph and a 3px by 20px indicator at the left edge of the
  rail. The site image retains its own colors.
- Other examples include `.wiki-preview-toggle` and `.mermaid-control`.
- A glyph button resting on media or a deck remains a quiet chip when that
  content needs separation; diagram chrome is the documented exception above.

### 8. Link — ink and an underline

Body links, wiki links, backlinks, breadcrumbs. No color: a paragraph with six
links in it turns mottled the moment they carry one.

- `color: var(--text)`, `text-decoration: underline`,
  `text-decoration-color: var(--line-strong)`, `text-underline-offset: 3px`,
  `text-decoration-thickness: 1px`. Hover moves the underline to `--muted`.
- In the aside and other chrome lists the underline goes away and the link is
  a text control (variant 1): `--muted` at rest, `--text` for the active or
  hovered row. Tags use `--mark` on hover and keyboard focus. The current
  Contents entry keeps the accent described below.
- Unresolved wiki links keep `--danger` with a dotted underline — that is a
  warning, not decoration. A pending one is `--muted`.

### 9. Ink disc — a thumb's target floating over prose

A round control that sits on the reading surface with nothing behind it to
rest on: the phone's floating mark and the buttons it fans. Variant 3's panel
surface is a hair from the page's own, which left a muted glyph on a disc you
had to find among the words behind it, so this one inverts — the fill is ink
and the glyph is the page. The pair swaps itself between themes: a black disc
with a white glyph in light, white with a black glyph in dark.

- `background: var(--text)`, `color: var(--bg)`, no border,
  `border-radius: 50%`, soft shadow. At least 44px: it is aimed at with a thumb.
- Hover / `:focus-visible`: `outline: 2px solid var(--mark)` with a 2px
  offset. The glyph cannot ink further — it is already the page's colour on
  ink — so the aimed-at state rings the disc rather than recolouring it.
- A disc carrying the brand mark shows the letter alone. The mark is a tile —
  it draws its own ground, near-black in light and white in dark — and a square
  inside the circle is a second shape, not a mark, so the tile is blended into
  the disc: `mix-blend-mode: lighten` resolves the light tile's darker ground
  to the disc it sits on, `darken` does the same for the dark tile's lighter
  one, and the letter survives both. A configured site icon is left alone; a
  supplied image keeps its own colors, tile and all.
- Canonical: `.mobile-dock-fab`, `.mobile-dock-fan-btn`.

## Visualization blocks

Charts and diagrams are content blocks, not numbered figures or cards. They
are separated from surrounding prose by whitespace only; no generated figure
number, left gutter rule, gray bed, or outer decoration is added by the
frontend. Their own nodes, series, and annotations carry the visual hierarchy.

Interaction controls remain quiet chips on top of the content and appear on
hover or focus where possible. A control may still be permanently visible
when it is the only way to discover a collapsed or pannable visualization.

## Table

Rules run horizontally only, and only where they separate something.

- `th`: body sans, `font-weight: 500`, the author's casing and normal tracking,
  `text-align: left`, no fill, one `--line-strong` rule beneath the header row.
- `td`: `--muted`, `vertical-align: top`, a `--line` rule beneath each row.
  The first column stays `--text` — it is what you scan.
- No column rules, no striping, no header fill. A table bleeds to the column
  like a visualization.

## Navigation

The current page fills the height of the reading pane. Use the browser’s Back
and Forward controls for navigation and the History panel to revisit notes by
title. Show the list of recent notes only when the panel opens. Keep the rail
and mobile menu accessible on missing pages so readers can find their way back.

## Activity calendar

The month grid groups notes by creation and edit dates. A day with activity links to
the corresponding list of notes. Keep long lists compact by showing the first few
titles and a count of the remaining notes. Highlight today independently of activity.
Dates written inside a checkbox line stay in the body and never create calendar entries.

## Sidebar and rail

### Note aside

- At 1100px and wider the aside sticks to the top of the reader. Its width is
  `clamp(244px, 22vw, 328px)` with a hairline on the left. The gap from the
  main column is `clamp(32px, 5vw, 88px)`. The aside fills the viewport between
  the page insets. Below this breakpoint its sections follow the article.
- Show Contents for two or more ATX headings. Indent each level by 14px.
  The current entry has `aria-current="location"`, weight 500, `--mark` ink
  and a 2px accent on the left rule. Track only headings in the main article.
  On scroll or resize, use the last heading to cross the upper quarter of the
  reader, capped at 120px from the top. Start with the first heading and select
  the last at the bottom of a scrollable page. Reveal an offscreen entry by
  scrolling only its list, unless keyboard focus is already inside it.
- On wide screens at least 600px tall, the links scroll in
  `.note-aside-sections` above a separate graph at the foot of the aside.
  Show a thin scrollbar on hover or focus. A hairline separates the graph,
  whose height is `clamp(175px, 24dvh, 266px)`. In a shorter window the
  sections and graph scroll together within the aside.
- Each list starts with a 320px height cap. Share spare height among clipped
  lists in proportion to their item counts. When a list fits, divide any
  remaining space among the others. Measure the actual rows and reserve room
  for the graph so font and width changes preserve the layout.
- The aside's graph draws its centre node filled with `--mark`, its other
  nodes filled with `--bg` and outlined 1px in `--line-node`, and its edges in
  `--line-strong`. Node size carries outgoing-link count relative to the median
  positive count across the authorized vault, computed before authenticated view
  filters or caps. Published sites instead use only published nodes and in-set
  links; they never inherit private-vault counts or statistics. For count `c`
  and median `m`, the engine adds `area_score = 1 + 4q/(1+q)`, where
  `q = (c/(2m))²`; calling that score `s`, the canvas draws
  `r = sqrt(4² + (s-1)/4 * (17²-4²))` CSS pixels. Zero links stay at 4px;
  twice the median gets half the available area above the minimum dot area.
  The squared ratio adds contrast while the median resists extreme outliers;
  near-equal counts stay near-equal rather than stretching ranks to fill the range.
  These are bounded visual weights, not proportional link-count areas. The same
  radius drives rendering, picking, and label offsets, independent of zoom.
  The existing integer `size` field retains the fixed grades 0 / 1 / 2–3 /
  4–7 / 8+ (levels 1–5). Older clients ignore `area_score`; new clients fall
  back to the original 4 / 6 / 8.5 / 12 / 17px grade radii when it is absent
  or invalid. Neither client/server update order changes that legacy contract.
  The centre keeps its focal minimum of 10px. Hover
  and search highlighting are ink
  (`--text`), not the salient: the match and its edges strengthen while
  everything else dims in
  place. Only the centre node stays `--mark`, highlighted or not — a frame
  frozen mid-hover must still say which note you are on, and it cannot if
  "where I am" and "what I am pointing at" wear the same colour. The graph
  therefore has no palette of its own: emphasis is contrast, and the one colour
  means one thing.

### Navigation rail and mobile menu

- The desktop rail is 68px wide and spans the viewport. A 30px site mark links
  to the start page. A short rule separates it from Search, History, Calendar
  when enabled, Hierarchy and Full graph. The group scrolls vertically on short
  screens. Settings stays at the bottom, outside the scrolling group.
- On devices without hover or at widths up to 540px, the rail gives way to a
  draggable menu button. Tapping it fans out Search, History, Calendar when
  enabled, Full graph and Settings. The fan opens away from nearby edges and
  its radius grows with the number of buttons. The mark and actions use ink
  discs (variant 9). The menu reserves no space at the bottom of the reader.
- Search opens the same palette as on desktop. History and Settings open in
  panels anchored to the viewport so dragging the menu button leaves their
  position predictable. Keep the hidden rail mounted for keyboard search.
- **A rail panel names itself.** A flyout opens away from the glyph that
  summoned it, and a panel of rows says nothing about which glyph that was, so
  each carries a `.rail-panel-title` — the section label recipe again (variant
  6). It sits above the panel's body, outside any scroller and outside any
  `role="menu"`: a panel that scrolls must not carry its own name off the top,
  and a heading is not a menu item.
- **A bare glyph says its name on hover; no rail control says it twice.** The
  rail's icon-only controls that open no panel of their own — Start page,
  Calendar and Full graph — float a
  `.rail-tip` on hover and on `:focus-visible`: variant 3 cut down to a single
  line, anchored beside the rail like any other flyout. It is inert —
  `aria-hidden` and no pointer events — because the control it names already
  carries an `aria-label` for a screen reader, and a label nobody can click
  covers nothing that can be aimed at. It goes away with the rest of the
  hover-only surfaces on a pointer that cannot hover.
  No rail control carries the browser's native `title` besides. One that opens
  a panel is named by that panel's own heading, so a second name — arriving
  seconds later, at the pointer, over the panel it had just opened — is the
  redundancy the panel was already spending its top line to avoid. One that
  opens nothing takes the `.rail-tip`, which reads at once instead of after the
  browser's wait. `title` stays only where it reveals what the layout clips: a
  truncated row inside an open panel, which is an affordance rather than a
  repetition.
- **One icon family.** Every rail glyph is drawn the same way: a 24-unit
  viewBox at 20px, `fill: none`, `stroke: currentColor`, `stroke-width: 1.5`,
  round caps and joins, and **no filled shapes** — a dot is a small stroked
  circle, not a blob. They are outlines so that the one solid shape in the
  column reads as what it is.
  The family is supplied by tabler outline icons (`@tabler/icons-react`,
  re-exported through `web/src/components/icons.tsx`, whose `RailIcon` applies
  these values). Always set `stroke` to 1.5 — tabler's own default is 2 —
  keep the default `size` of 20px, and never reach for a `*-filled` glyph:
  those are filled shapes, which this family forbids. Every icon-bearing
  control draws from the family — no hand-drawn svgs and no unicode
  stand-ins (`×`, `↺`, `‹›`) outside it.
- **Site mark.** Track uses a lowercase t on a rounded square. The built-in
  `track-icon.svg` and `track-icon-dark.svg` follow the selected theme. A
  configured site icon replaces the built-in image and keeps its own colors.

## Adding new UI

- Reuse the canonical class when the markup allows; otherwise copy its recipe
  and name the variant in a comment (`/* quiet chip */`) so the choice is
  greppable.
- Hit targets for icon-sized controls are at least 24px (WCAG 2.2), even when
  the glyph is smaller.
- Window resize handles are frame interaction zones, not icon-sized controls;
  their hit area follows the window edge geometry and may be narrower than
  24px.
- Visible scrollers use the shared quiet scrollbar. A local `scrollbar-width:
  none` plus the WebKit rule is reserved for compact chrome whose bar would
  compete with the content.

## Trying a restyle

A candidate design is a token set, not a branch (ADR 0068):

- Write each candidate as a `[data-theme-variant="…"]` block in
  `web/src/dev/candidates.css` — dev-only, never bundled. Because everything
  reads tokens, charts and diagrams follow automatically.
- Preview on the dev server (`make site-dev`) at `/gallery`: the variants above
  rendered under any candidate, and all candidates side by side. Any dev URL
  accepts `?variant=…&theme=…`.
- `make design-shots` screenshots candidates × light/dark into
  `_design-shots/index.html` for a one-page comparison.
- Adopting a candidate edits **this document first** (tokens, principles), then
  `styles.css` follows. Candidates never merge as-is.

