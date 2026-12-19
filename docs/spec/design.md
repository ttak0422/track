> Apply the reader styles to local and published pages. Editing controls are historical. See [ADR 0088](../adr/0088-markdown-in-neovim.md).

# Web Design Master

The reference for styling web UI (`web/src/styles.css`). When adding or
restyling a control, pick exactly one variant below and follow its recipe. If
none fits, extend this document first — do not invent a one-off treatment.

## Principles

- **One sheet, floating rail.** The page (`--bg`) surrounds the reader sheet
  (`--panel`), while navigation floats over the sheet as a compact dock. The
  dock uses the panel surface, a hairline, and a radius, but no shadow: it is a
  stable orientation aid, not a lifted card. The reader itself stays full width.
- **Color belongs to visualizations, and to one salient.** Inside a chart, a
  diagram, or the graph, color carries meaning (series, zones, event lines). So
  the UI around them gives it up: chrome, links, and body text are ink and
  hairlines. The one exception is `--mark`, a vermilion that says *this one* —
  the keyboard cursor, the active tab, the graph's centre node, the focus ring.
  It is the chrome's whole colour budget: there is no second accent, and nothing
  takes the vermilion merely to look alive.
- **Heading hierarchy by size and space.** Body headings share one ink and
  weight, with descending sizes and leading space. They carry no rules or
  decorative prefixes, and every rank is larger than bold body text.
- **Two measures by default.** Prose reads at `--measure` (40em ≈ 42–48 Japanese
  characters); charts, tables, and code blocks run the full column; SVG diagrams stay within prose. The
  Content width setting may widen the prose measure through `--content-measure`,
  while the default difference keeps visualizations reading as content rather than chrome.
- **A box is earned.** A border or fill exists only to separate a control from
  content beneath it (quiet chip) or to lift a genuinely floating layer
  (floating layer). Shadows belong to floating layers alone.
- **Tokens only, defined once.** Every color and corner radius comes from the
  custom properties at the top of `web/src/styles.css`; components never
  hardcode hex values or raw radii. Font sizes in chrome scale via
  `calc(...px * var(--font-scale, 1))`.
- **Hover reveals controls; it does not open surfaces.** A quiet chip fading in
  over media is hover's job. A panel, an expansion, or anything that covers what
  is being read opens from an explicit affordance instead.
  The one exception is the note preview on a resolved `[[wikilink]]`, which is
  the feature rather than an accident: the link *is* the affordance, so the
  preview answers "what is behind this" without spending a navigation. It earns
  the exception by behaving: it waits out a hover-intent delay so a pointer
  crossing a column of links opens nothing, and it opens only for a link that
  resolves — a pending or unresolved one is inert. The same narrow exception applies
  to an external http(s) link's URL popup: the link is the affordance, and the
  floating layer reveals the destination without changing navigation. Nothing else
  on a reading surface may take either exception as precedent.
- **A pointer that cannot hover gets none of it.** Both halves of the rule above
  are a cursor's idiom. On a touch screen there is no resting on anything — the
  tap that would open a preview is the tap that follows the link, and it focuses
  the link besides — and what opens is a window to be dragged, resized, and
  dismissed by pointing somewhere else. So under `(hover: none)` no preview opens
  at all (wiki link, graph node, media), the tab's popup is absent, and the
  controls hover would have revealed stand from the start instead: a reveal that
  never fires leaves a control nobody can find. The published site is where this
  is felt — a phone reads it, while the live workspace is desk-bound.
- **A tap is not a hover.** The rail's flyouts open on hover and toggle on click,
  and a tap fires `pointerenter` on its way down all the same — so the tap opened
  the panel and its own click, finding it open, shut it again. Every rail flyout
  therefore takes its hover handlers from `hoverOpen`, which ignores a touch
  pointer and leaves the click the whole job; a button that also opens on focus
  asks for `:focus-visible`, since the focus a tap gives it has a click on its
  way. A panel a thumb can open is one that opens on a press, not on an arrival.

## Tokens

Ten carry the whole interface. Light and dark are the same design with the
values swapped; nothing else branches on theme.

| Token | Role | Light | Dark |
| --- | --- | --- | --- |
| `--bg` | Page ground: around the sheet and behind the dock | `#fbfaf8` | `#141618` |
| `--panel` | The sheet, dock, tab strip, and floating layers | `#ffffff` | `#191c1e` |
| `--panel-soft` | Sunk ground: code blocks, inputs, and quiet controls | `#f3f2ee` | `#212528` |
| `--text` | Body ink | `#1a1a18` | `#e9e9e4` |
| `--muted` | Secondary ink: chrome at rest, inline code, table cells | `#5e5d58` | `#a2a29b` |
| `--faint` | Tertiary ink: meta, labels, and captions' sources | `#6f6e68` | `#8c8c84` |
| `--line` | Hairline | `#e6e4de` | `#282c2f` |
| `--line-strong` | Stated rule: link underlines, table headers, and scrollbar thumbs | `#c7c5bd` | `#3e4347` |
| `--line-node` | Graph node outlines | `#8e8c84` | `#6e7478` |
| `--mark` | The salient: logo, active tab, the graph's centre node | `#c13a1e` | `#f4785e` |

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
| Note title (`.note-title`) | 26px / 1.4 | 500 |
| Meta, captions, tables, the aside, tabs | 13–14px | 400 |
| `.label` (section label) | 11px, `.12em`, uppercase, `--faint` | 500 |

The note title stays at 1.625× the body: note titles run long (`20260805 表現力ベンチ
ゴールデータでの再現`), and a larger one simply folds to two lines.

Body `h1`–`h5` all use `--text`, weight 700, and line-height 1.5, with no
border or generated symbol. Their sizes descend from 26px to 18px at the default
16px prose size and follow the font-size setting. Even `h5` stays larger than
inline bold. Leading space descends with rank: 44px for `h1` and `h2`, 32px for
`h3`, 26px for `h4`, and 22px for `h5`. Paragraphs and lists lead with 13px,
list items with 7px. A body `h1` still renders when it repeats the chrome note
title (`.note-title`); the chrome title keeps its own weight of 500 and leading.

## The reading surface

- The reader column is `--content-width` (880px by default, and a setting).
  Charts, tables, and code blocks fill it; inline diagrams keep the prose cap.
- Prose — paragraphs, lists, headings, the title, the meta strip — defaults to
  `--measure` inside that column and follows the setting through
  `--content-measure`. The cap lands on `.markdown-view > *`, and the block-level
  elements that bleed opt out by name.
- Body copy carries no color and no background. Links are ink with a
  `--line-strong` underline (see variant 8); inline code is mono and `--muted`
  with no chip, because a filled chip in a Japanese line makes the line ripple.
- An inline SVG diagram and its control bar share the surrounding prose measure. First paint and
  Reset fit the whole diagram width inside that local frame, even when a very wide diagram needs
  small text. Its popup and zoom controls remain available for detail. Explicit pan/zoom clips
  inside the frame without widening the page. Resizing refits an untouched view; an explicit pan
  or zoom stays put until Reset, whose target follows the latest width.
- On wide reading surfaces, the note layout spans the sheet: the aside stays at the right window
  edge with its existing inset, while the main column remains capped and centered in the space
  beside it. Narrow screens and edit/split views stack the aside below the note.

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
with the content — code blocks, the rail, tab overflow, and preview panes — may
keep their bars hidden.

The ordinary read-only note uses the reader's visible scrollbar; its thumb
belongs to the reading surface rather than to the surrounding workspace chrome.

### Search matches

Search results use a semantic `<mark>` around the matching text only. The mark
inherits the surrounding ink, uses `--panel-soft` with `--radius-sm`, and takes
`font-weight: 500`; the result row itself stays flat, with the keyboard cursor
remaining an inked edge.

### Source-line marker

Reading mode carries one quiet orientation aid: a zero-height sticky strip at
the head of the preview whose label — the section-label recipe (variant 6) —
hangs in the gutter left of the column and reports the hundred-line band of the
note's source sitting at the top of the viewport (`~400`). It is inert: no
hover, no fill, `pointer-events: none`, `aria-hidden`; it stays quiet until the
reader passes the first band, and it disappears below 540px, where the column
takes the whole gutter.

## Variants

### 1. Text control — the default for chrome

Anything sitting directly on the app surface: toggles, segmented modes, nav,
tags. Plain text, no border, no fill, no radius.

- Rest: `color: var(--muted)`.
- Hover / `:focus-visible`: `color: var(--text)`.
- Active/selected: `color: var(--text)` plus `font-weight: 500`, or `--mark`
  where the state is a mode being *on* (the note's display mode, follow).
- Canonical: `.rail-button`, `.graph-reset`, `.note-tags button`.
- In the icon rail the same states are carried by the glyph rather than a
  label. Navigation never takes the active treatment: it goes somewhere rather
  than turns something on.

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

Menus, previews, the search popup, and modal dialogs. These legitimately sit
above the page, so they alone carry shadows.

- `background: var(--panel)`, `border: 1px solid var(--line)`, soft
  `box-shadow`. Items inside are text controls (muted rows that ink on hover).
- Canonical: `.menu-panel`, `.note-menu-panel`, `.modal-card`,
  `.tab-overflow-panel`, `.tab-tools`.
- A selection action popover is this same floating-layer variant: it is anchored just
  outside an explicit text selection, never opened by hover, and its press preserves
  the selection it acts on. Its actions sit inside the panel as variant 1 text
  controls, and one selection may offer several — the note's copy popover pairs an
  agent-facing range reference with the selected lines' markdown source.
- Every member is transient. The rail is the exception: it is a permanent
  floating dock with the panel surface, a hairline, and a radius, but no shadow.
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
BACKLINKS, a code block's language, an OGP card's site name, the vault a tab's
note came from).

- `font-family: var(--font-mono)`, `calc(11px * var(--font-scale, 1))`,
  `font-weight: 500`, `letter-spacing: 0.12em`, `text-transform: uppercase`,
  `color: var(--faint)`.
- One shared rule near the top of `styles.css` carries the typography; each
  site keeps only its own margins. Add new labels to that rule rather than
  restating the recipe.

### 7. Icon button — a glyph whose target is invisible

A chrome control with no label: a tab's close and float buttons, the wiki
preview's expander. It is a text control (variant 1) at rest, but its glyph is
smaller than the area that responds to a click, so it shows that area while
being aimed at.

- Rest: `color: var(--muted)`, transparent background, no border.
- Hover / `:focus-visible`: `color: var(--text)` plus
  `background: var(--panel-soft)` and `border-radius: var(--radius-sm)`. The
  fill is `--panel-soft` — a surface — never `--line`, which is a hairline.
- The hit target stays at least 24px even when the glyph is half that; the fill
  is what makes the target legible.
- Canonical: `.tab-close`, `.tab-float` (both inside the tab's own floating
  layer, see Tab strip), `.wiki-preview-toggle`, `.mermaid-control`.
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
  hovered row.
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

## Tab strip

The strip is a line of titles on the sheet, not a bar of chrome.

- The row keeps its title-line height and vertical padding even with no tabs open, including
  before session restore. The working-vault switcher stays at the right edge and the reader starts
  at the same vertical position when the first tab opens or the last one closes. An empty row has
  no placeholder tab or keyboard stop.

- **Most recent first**, so the note being read is the leftmost tab and the
  strip behind it is the order you visited things in. The tab you are on is
  therefore always in the same place, and never in the overflow.
- **Every tab that fits is shown.** The count is measured, not fixed: a wide
  window with short titles keeps them all, and only what genuinely has no room
  goes to the `+N` button at the right end, which lists the rest in a floating
  layer. Every tab is the same 168px, so no title crowds the others out and the
  close button lands in the same place on each; a longer title clips to the
  frame with an ellipsis. **The active tab takes twice the frame (336px)** — the
  title being read is the one that gets room — and the invariant still holds:
  closing the active tab hands the wide frame to the next one, so the close
  button keeps landing where the last one was. A phone gives the active tab
  nothing extra, because every tab already fills the strip there. The strip
  never scrolls sideways — a title you cannot see is in the menu, not off the
  edge. **A tab sent to the `+N` menu can be closed in the menu itself**: each
  row pairs its open action with a close button (variant 7), so dismissing an
  overflowed tab costs no page switch — which on a phone, where the strip holds
  one tab, would be the whole trip.
- The active tab is marked by `border-bottom: 2px solid var(--mark)` plus
  `font-weight: 500` — never a fill or a box. Inactive tabs are `--faint` — a
  step further back than chrome usually stands, because the strip is read by
  finding the one title that is not faded — with no border, and a hairline
  under the whole strip separates it from the note. The strip carries only one
  dot, and it belongs to the unsaved-changes state: a second one marking the
  active tab read as "this tab is being edited", which is the one thing the
  tab you are on cannot afford to be ambiguous about.
- **A tab's popup carries what the tab has no room for.** Hovering (or focusing)
  a tab opens a floating layer (variant 3) under the strip: one row holding its
  full title — wrapped rather than clipped — with float beside it. The full title
  used to come from the browser's own `title` tooltip, which opens at the pointer
  and landed on top of that button; a control that has a panel of its own does
  not also carry a native tooltip.
- **Close is the exception, and stands in the tab.** Closing several tabs is one
  gesture repeated, and from the popup each repeat cost a trip down into it and
  back. It sits at the tab's right end, revealed by the tab's own hover. It is
  absolutely positioned and reserves no width: a slot kept clear on every tab
  padded the strip out, and the title it overlays is already clipped there. It
  brings its own ground when it appears — the icon button's `--panel-soft` fill,
  shown with the glyph rather than on the button's own hover, because a glyph
  drawn straight onto the letters underneath leaves both unreadable. The
  unsaved-changes dot holds that same corner until the tab is hovered — it is
  state, not a control, so it says what the corner says while nothing is aimed
  at it.
- The reveal keys off `:hover` and `:has(:focus-visible)` — **not**
  `:focus-within`, which variant 2's hover-revealed chips can afford and this
  cannot: the container here also holds the tab's own title button, so a mouse
  click on the tab left the panel pinned open with the pointer long gone.
- **At phone width the strip is one tab.** The frame fills the strip rather than
  taking its 168px, so the same measuring pass settles on the leftmost tab — which
  is always the note being read — and everything behind it waits in the `+N` menu.
  Nothing else about the strip changes: same measure, same overflow, and the tab
  you are on in the same place. Close stands in that tab from the start there,
  since no hover will reveal it, and the popup carrying the full title is gone —
  a tab with the whole strip to itself has room to say what it is.

## Task table

The notation table's cells are their own controls, wearing the text they
show: the state cell is a stripped select, a date cell a stripped button.

- A date cell opens the workspace's own calendar (`TaskDatePicker`), not the
  browser's native one: the native picker shows era years and a foreign
  scheme, and it cannot be restyled. The picker is a floating layer (variant
  3) anchored under the cell, with its own month navigation (text controls),
  a day grid, and a footer of two text controls — `DELETE` and `SAVE`, muted
  and inking, SAVE in full ink. Today wears the mark's ring; the working
  choice is a filled mark.

## Calendar

The month view is a grid of day cells, each leading with the day's tasks and
following with the notes that were active on it — a deadline says what the day
owes, and that outranks where its words went.

- **Today is a filled mark disc**, the number knocked out in `--panel` the way
  a `.primary-button` carries its label. The date picker spends the mark's ring
  on today and its fill on the working choice because it has two states to tell
  apart; a month with nothing selected has one, and the salient goes to it
  whole.
- **A deadline is a bar, and a bar is a visualization**, so it draws from the
  chart palette and not from the chrome's one salient. Length is the countdown:
  full at the due date, running down to nothing at the far edge of a two-week
  window, in `--chart-1` — the series color the activity heatmap already spends
  on *how much*. Past the deadline the whole track goes `--danger`. A task
  carrying only a scheduled date has no deadline to count down to and draws no
  bar at all, which is why the bar's absence has to read as "no due date"
  rather than "plenty of time".

## Sidebar and rail

The note's aside is a quiet column; the rail is a floating dock over the sheet.

- Aside: a viewport-sized column — `clamp(240px, 24vw, 380px)` — 60px from
  the note column. The fixed 186px stub truncated every other title; the rail
  instead drinks the screen's spare width, and the note column gives up width
  before the rail does on a narrow laptop. Section headings take the label
  recipe; a count sits at the right end of the heading row in mono 11px
  `--faint`. Rows are text controls — no pills.
- Docked, the rail is the window's height rather than its content's, and the
  local graph sits at its foot: pushed there when the sections above come up
  short, held there by a sticky bottom when they overflow. The note's
  neighbourhood is on screen whatever else is being scrolled. It keeps the
  rail's ground so rows pass behind it, and takes a rule on top — the only one
  the aside draws, earned by being the edge content disappears under. Under
  600px of window the pin comes off: 280px of graph is the whole rail there,
  so it goes back to being the last section.
- Vertically the aside spends the room it has rather than holding one number.
  Each list keeps its 320px cap as the floor of the arrangement, and only room
  the rail is not using is handed out: by item count, never past a list's own
  rows, and what a short list cannot fill goes back to the ones still cut off.
  The graph keeps its fixed height and takes no part. Nothing shrinks — a rail
  with nothing to spare reads exactly as it always has, and its own scroll
  stays the safety net. The sizes are measured, not computed: the font scale
  and the content width setting move them, and a constant would drift.
- Docked, the aside takes the sheet's own ground (`--panel`) — no rule, no
  radius, nothing that reads as a box. Expanded diagram viewports stop at this
  column's padded left edge, so their fitted overviews and the contents and
  backlink lists all remain visible.
- That ground reaches past the words by the page's usual 16px, because ground
  flush with a glyph is not ground — a stroke arriving from under the column
  stops touching the letter it stopped at. It grows outward only: the padding is
  added to the column's width and taken back off its margins, so neither the
  words nor the row move.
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
- Rail: a compact floating dock 8px from the left edge, vertically centred in
  the full viewport, on `--panel` with a hairline and radius but no shadow.
  Its height is capped with equal clearance above and below, using the measured
  tab strip's bottom plus 8px, so the centred dock never covers tabs even at a
  larger font size or in a short window. The
  Settings control stays pinned at the foot while the workspace views and
  open-note controls above it scroll, so appearance controls never disappear
  into an undiscoverable overflow. Glyphs are text controls; workspace views
  and open-note controls share the dock in order. A menu hung off the dock sits
  on the same centre line (`.rail-menu-panel`) or is anchored to its own
  button's rect (`.mode-menu-panel`, `.hierarchy-panel`).
- **A screen with no cursor, or a window under 540px, trades the rail for a
  floating mark.** Both ask one question — is there reach and room for a rail
  down the side? — and a phone answers no whichever way it is turned, which
  width alone could not say: rotating one is 390px becoming 844px, and the
  dock jumped back to the left edge halfway through the turn. A 64px lane is a
  quarter of a phone besides, and the reader wants that width more than the
  dock wants a margin. A foot rail spanning the window bought the reach with
  a strip of the reading surface, so it is gone: a round track logo floats
  over the reading surface instead (`MobileDock`), draggable anywhere, and a
  tap fans its controls — search, history, the views, settings, and the open
  note's own group — out in the arc facing away from the edges it rests
  against: a half-circle against one edge, the quadrant between them in a
  corner. The arc's radius grows with the number of buttons rather than the
  buttons crowding along a fixed one — an arc too short for them ends with the
  off-screen clamp stacking half the fan on a single point. Each of the
  fan's popups is a rail panel unchanged (variant 3 + `.rail-panel-title`),
  and the note group is the rail's own four controls (follow, display mode,
  Meta, Delete) as one panel; the copy actions stay behind, since a phone's
  own selection copies text. The mark and its fan buttons are ink discs
  (variant 9) — inverted, unbordered, soft shadow — because they sit on the
  prose itself rather than on chrome; the panel surface a rail button rests on
  is a hair from the page's own, and a disc wearing it disappeared into the
  words behind it. The brand tile is blended into the mark's disc so the letter
  alone stands on it. The flyouts those buttons open are ordinary rail panels
  (variant 3 + `.rail-panel-title`), but pinned to the window rather than to
  the button: the mark is dragged wherever the reader likes, and a panel placed
  from its rect opened somewhere new every time. They take the window the way
  the full-page graph takes the reader, and a list too short to fill that box
  leaves the rest of it empty — where a panel opens matters more than how much
  of it is used. The mark floats above them and closes them.
  The rail stays mounted behind it (the `/` search chord and the popups still
  work) but takes no strip of the window: `--foot-dock` stays `0px`, and
  nothing below needs a breakpoint of its own. (What is *only* about width
  stays behind the 540px query: the tab frame filling the strip, the reader's
  tighter margins. A landscape phone and a tablet have the width for several
  tabs, whatever their dock is doing.)
- **A rail panel names itself.** A flyout opens away from the glyph that
  summoned it, and a panel of rows says nothing about which glyph that was, so
  each carries a `.rail-panel-title` — the section label recipe again (variant
  6). It sits above the panel's body, outside any scroller and outside any
  `role="menu"`: a panel that scrolls must not carry its own name off the top,
  and a heading is not a menu item.
- **A bare glyph says its name on hover; no rail control says it twice.** The
  rail's icon-only controls that open no panel of their own — the mark,
  journal, Calendar, Tasks, the full graph, the follow toggle — float a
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
  stand-ins (`×`, `↺`, `‹›`) outside it. The track logo (the
  `track-icon.svg` image) and the filled square mark at the head of the rail
  are custom and stay outside the family.
- **The mark is a filled square** in `--mark`, at the head of the rail. It is
  the app's mark wherever a mark is drawn (the rail, the empty state's
  watermark), and it carries no color of its own: a published site that
  configures its own icon replaces it, and that image keeps its own colors.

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

