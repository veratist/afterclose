---
name: Afterclose
description: Local IBKR statement reports, kept by the hearth.
colors:
  bg: "#242019"
  panel: "#2C2820"
  groove: "#211D16"
  inset: "#1A1710"
  cut: "#12100A"
  raise: "#474035"
  hov: "#302C22"
  sink: "#232018"
  edge: "#3F3A30"
  text-1: "#EDE6D7"
  text-2: "#A89E8B"
  accent: "#3FC7B8"
  ok: "#5ECFC2"
  warn: "#D9A15C"
  bad: "#F28B82"
  fill-ok: "rgba(94,207,194,.14)"
  fill-warn: "rgba(217,161,92,.14)"
  fill-bad: "rgba(242,139,130,.14)"
  carve: "rgba(255,255,255,.12)"
  hue-home: "#5289F4"
  hue-positions: "#52F4C3"
  hue-perf: "#52D9F4"
  hue-income: "#B0F452"
  hue-trades: "#F4C352"
  hue-data: "#F452C3"
typography:
  display:
    fontFamily: "'IBM Plex Sans','Segoe UI','Noto Sans',sans-serif"
    fontSize: "1.72rem"
    fontWeight: 400
    lineHeight: 1.1
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "'IBM Plex Sans','Segoe UI','Noto Sans',sans-serif"
    fontSize: "1.34rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  title:
    fontFamily: "'Barlow Semi Condensed','Segoe UI','Noto Sans',sans-serif"
    fontSize: "1.06rem"
    fontWeight: 600
    lineHeight: 1.3
    letterSpacing: "-0.01em"
  body:
    fontFamily: "'IBM Plex Sans','Segoe UI','Noto Sans',sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "'Barlow Semi Condensed','Segoe UI','Noto Sans',sans-serif"
    fontSize: "0.82rem"
    fontWeight: 650
    letterSpacing: "0.05em"
rounded:
  bar: "2px"
  chip: "5px"
  control: "8px"
  slab: "14px"
spacing:
  xs: "6px"
  sm: "12px"
  md: "18px"
  lg: "30px"
  xl: "34px"
  ctl: "36px"
components:
  panel:
    backgroundColor: "{colors.panel}"
    rounded: "{rounded.control}"
    padding: "16px 18px"
  select-tile:
    backgroundColor: "{colors.raise}"
    rounded: "{rounded.control}"
    height: "{spacing.ctl}"
    padding: "0 24px 0 10px"
  select-tile-hover:
    backgroundColor: "{colors.hov}"
  icon-button:
    rounded: "{rounded.control}"
    size: "{spacing.ctl}"
  icon-button-hover:
    backgroundColor: "{colors.hov}"
  button:
    backgroundColor: "{colors.raise}"
    textColor: "{colors.text-1}"
    rounded: "{rounded.control}"
    height: "{spacing.ctl}"
    padding: "0 14px"
  button-primary:
    backgroundColor: "color-mix(in srgb, {colors.accent} 16%, {colors.panel})"
    textColor: "{colors.accent}"
  button-danger:
    backgroundColor: "color-mix(in srgb, {colors.bad} 16%, {colors.panel})"
    textColor: "{colors.bad}"
  flag-ok:
    backgroundColor: "{colors.fill-ok}"
    textColor: "{colors.ok}"
    rounded: "{rounded.chip}"
    height: "20px"
    padding: "0 6px"
  flag-warn:
    backgroundColor: "{colors.fill-warn}"
    textColor: "{colors.warn}"
    rounded: "{rounded.chip}"
    height: "20px"
    padding: "0 6px"
  flag-bad:
    backgroundColor: "{colors.fill-bad}"
    textColor: "{colors.bad}"
    rounded: "{rounded.chip}"
    height: "20px"
    padding: "0 6px"
  bar:
    backgroundColor: "{colors.accent}"
    rounded: "{rounded.bar}"
    height: "7px"
  slab:
    textColor: "#181410"
    rounded: "{rounded.slab}"
    padding: "20px 24px"
  nav-item:
    rounded: "{rounded.control}"
    padding: "9px 12px"
---

# Design System: Afterclose

## Overview

**Creative North Star: "The Hearth Ledger"**

Afterclose is the accounting desk set by the fire. The ground is a warm,
near-black sand; panels sit on it like fitted tiles, raised just enough
to catch lamplight along their top lip. Light falls from above — a
select is a tile lifted out of the surface, never a hole pressed into
it, and pressing one pushes it back down flush with the material. The
quiet warmth of the ground keeps long number columns humane; the
lamplight teal of the accent is the single cool voice, reserved for
what is interactive, what is measured, and what was fetched.

Every destination in the app owns one bright section hue — cobalt for
Summary, mint for Holdings, cyan for Performance, lime for Income, costs
& tax, gold for Trading, magenta for Data — inherited
from the navigation hues into the anchor card and the slab (funnel band). A
screen wears exactly one hue; the hue is the wayfinding,
not the decoration. Depth is a physical vocabulary (see Elevation & Depth).
Nothing floats that hasn't earned it.

**Key Characteristics:**
- Warm sand ground with cool teal lamplight accent; two named editions — Hearth (dark, default) and Sand (light).
- One destination hue per screen, inherited via `[data-v]` from the deck/page; the Contents board is the one surface where destination hues sit side by side, one per group.
- Carved depth: everything is the same material, worked to different heights.
- Barlow Semi Condensed labels above IBM Plex Sans figures; all numerals lining tabular.
- One loud thing is allowed: the shimmer slab, and only at a funnel moment.

## Colors

The palette is a worked piece of warm material plus a small set of
signals: one teal accent, three state inks, and six destination hues
borrowed from navigation for the duration of a page.

### Primary
- **Kiln Teal** (`{colors.accent}`): the only permanent cool color. Focus
  outlines, the left-zero allocation measure bar in table cells, the dashed
  outline of a fetched figure. Sand edition rides
  its deep twin, **Forge Teal**, for contrast on paper.

### State signals
- **Ember** (`{colors.warn}`): watch states, note bullets, warnings.
- **Coral** (`{colors.bad}`): errors and failed checks — never a default,
  never a brand voice. Loss marks and bars share it.
- **Verdigris Light / deep twin** (`{colors.ok}`): passes and positive
  state. Gain marks and bars share it — one gain/loss scheme on every
  indicator. Gain/loss indicators (▲▼ marks,
  diverging bars, chart columns) wear the vivid siblings
  `--ok-vivid`/`--bad-vivid` — Sand's brighter deep twins, Verdigris
  `#0A9E76` / Coral `#E5443C`; Hearth, the inks. `--ok`/`--bad` stay
  status/error text ink.

### Destination hues (navigation, via `[data-v]`)
`{colors.hue-home}` · `{colors.hue-positions}` · `{colors.hue-perf}` ·
`{colors.hue-income}` · `{colors.hue-trades}` · `{colors.hue-data}`.
The hue rides the Summary trigger underline, the Contents group marks,
the cards' shadow bleed, the lead's kicker/underline and the slab; the
active Contents group wears a 10% hue wash with a hairline inset ring
(see Navigation). Sand wears a derived
ink (≈40% hue + 60% warm black) wherever
hue colors text, so a vivid hue never costs readability.

### The categorical ramp (class identity, `--cx-s*`)
`{colors.cx-s1}`…`{colors.cx-s6}` — the six chart-series inks (allocation
bands, concentration). They name instrument CLASS, not destinations: Futures
s1, ETFs s2, Stocks s3, Futures Options s4, Options s5; Treasury Bills and
unclassified take s6 and keep their own uppercase names. No-identity rows stay
Driftwood. Where a ramp ink colors small text on Sand it deepens toward warm
black (≈85%), the same readability law the destination hues follow.

### The hearth series (Hearth edition; the Sand pairing in parens)
- **Hearth Ground** (`{colors.bg}`; Sand `#F3EEE2`): the worked surface.
- **Tile** (`{colors.panel}`; Sand `#F5F0E4`, a warm cream stock): the resting surface for content.
- **Groove** (`{colors.groove}`; Sand `#F7F2E6`): the deck band's base on Hearth, and table row hover.
- **Plate** (`--cap`; Hearth `#192D26`, Sand `#D0DCD1`): the cooled caption and colophon band — 16% accent worked into the cut (Sand: into the tile stock). Flat, no grain.
- **Strip** (`--strip`; Hearth `#211D16`, Sand `#F3EDDF`): the leaf deck band that hangs under the plate; wears the grain.
- **Plane** (`--plane`; Hearth `#26221B`, Sand `#EDE6D5`): the content ground under the cards — tile lifted out of the hearth (Sand: cut sunk 38% into the ground); wears the grain.
- **Well** (`{colors.inset}`; Sand `#EFE7D6`): the pressed-down surface — bar tracks, input fills.
- **Cut** (`{colors.cut}`; Sand `#E4D9C1`): the color of newly cut material — the deepest step, a control under a press.
- **Raise** (`{colors.raise}`; Sand `#F4EBDA`): the lifted tile a control rests on; the scrollbar thumb. Sand's rest face is warm buttermilk, never paper-white.
- **Hover** (`{colors.hov}`, Sand `#F0E7D7`): the half-step face a resting control dips to; tinted controls dip from `--sink`, the same half-step under a hue wash. A dip, never a plunge.
- **Seam** (`{colors.edge}`; Sand `#E3D9C6`): every 1px border and rule.
- **Carve** (`{colors.carve}`; Sand `rgba(66,54,34,.16)`): the table row seam only — an alpha line that composites with whatever surface lies under it (white-based on the dark hearth, warm-brown on Sand), so it keeps its depth on hue-washed panes where an opaque seam would go foreign.
- **Bone** (`{colors.text-1}`; Sand `#292724`) / **Driftwood** (`{colors.text-2}`; Sand `#6B675E`).

### Named Rules
**The One Room One Hue Rule.** A screen carries exactly one destination
hue, inherited from the deck/main `[data-v]` context. Hues never mix inside
one view; the open Contents board is the exception, with one hue per group.

**The State Is A Tint Rule.** A state flag is tinted micro-caps with no
border; a border would make it read as a field name, and no state is a
field name.

**The Class Is A Ramp Rule.** Instrument class wears only the categorical
ramp (`--cx-s*`), in the flag recipe; destination hues belong to views and
never name a class.

**The Fetched Figure Rule.** A posted figure wears no badge. A fetched
figure is dashed-outlined in the accent and names its source — and never
sums into a posted total.

## Typography

**Display Font:** IBM Plex Sans (with Segoe UI / Noto Sans fallback)
**Body Font:** IBM Plex Sans
**Label Font:** Barlow Semi Condensed (600/700 only)

**Character:** Plex is the honest clerk — open, neutral, its numerals set
lining-tabular so columns behave like a ledger. Barlow Semi Condensed is
the brass plate: condensed, slightly proud, reserved for headers,
captions, and uppercase labels. Both are self-hosted latin-subset woff2;
no CDN is ever contacted.

### Hierarchy
- **Display** (400, 1.72rem, line-height 1.1, −0.02em): the hero figure of a card — net assets, big stats. Light of weight at large size; the number is the statement.
- **Headline** (600, 1.34rem, −0.01em): retired with the page caption; the deck shell sets no page heading — the deck trigger names the page.
- **Title** (Barlow 600, 1.06rem, −0.01em): card and section heads.
- **Body** (400, 1rem/1.5): prose, notes, cells at 0.9rem.
- **Label** (Barlow 650, 0.82rem, +0.05em, uppercase): table headers only. State flags are Plex 650 at 0.78rem, uppercase.
- **Scale control:** root font-size 16px, 18px under the "A" toggle (`html[data-scale=lg]`); everything rem-sized, including the wordmark, rides the control.

### Named Rules
**The Tabular Truth Rule.** Every numeral everywhere is lining
tabular (`font-variant-numeric` on the body). Columns must stack
without jitter; no figures render old-style or proportional.

**The Label Face Rule.** Barlow never runs in body copy; Plex never
sets uppercase micro-labels. The two faces never swap jobs.

## Layout

The shell is a single column: a full-width sticky 56px desk bar, a sticky
56px leaf deck under it, centred main, and a colophon footer at the bottom.
The desk bar sits on the cooled plate behind a 1px accent
thread; the deck sits on the grained strip behind a cut hairline with a 12px
cast shading the card edge at its foot, and the cards ride a grained plane one
step off the ground; the colophon is the plate again.
The plate carries no grain — grain belongs to the strip and the plane. It carries,
left to right: the wordmark; the scope controls (the account select, the
report period beside it on report and job pages, and the Data link); a 1px
divider; and the flat utility tools (theme, scale, privacy). Scope selects
and tool buttons are flat: transparent, no tile face, border or shadow;
hover is a 7% ink wash with the ink stepping up. Data is a bare hue glyph
+ word. The deck carries the current destination as an unboxed Barlow
trigger (hue underline, bare 16px chevron) and one quiet section link per
card on the page (numbered, 26px gaps, no leaders; active is a 2px × 18px bone
bar and ink label). Opening the trigger drops the Contents board as a
full-bleed strip-face sheet flush under the deck seam: headerless four-column
groups on the 1180 measure, destination icon/number/name/count heads and
their card lists indented 32px under a hairline guide — marked cards as
glyph-tiled rows, the remaining cards as compact inline links. The open
sheet casts a two-layer warm drawer shadow. `Data` is a top-bar link, not
a board group; on Data the deck shows the Data page's sections and the
board has no active group. Pages set no caption: the deck trigger names
the page, and an off-screen `<h1>` keeps the document outline.

Main content is centred at 1180px with 30px side padding, a 22px top inset
and 46px bottom. Sections stack full-width (34px apart); each section is
headed by a Baseline-aligned title plus provenance source line. Card
grids fit two columns at ≥480px, 14px gaps; rows top-align and cards take
their own heights. A two-card row may opt into `.split` (tracks 1fr 2fr,
leading card 1/3, trailing 2/3) where one card needs the width — Summary's
lead + NAV bridge; it collapses to one column at ≤960px with the shell flip. A row of compact stat/short-table cards (Income's
Dividends, Dividend symbols, Cash sweep yield and Borrow fees) runs two-up;
tables wider than half-width, tall ledgers and Interest render as
full-width `.span` cards. Layout economy is a standing requirement: never
half-width cards that must scroll; when two row-mates differ strongly in
content height, one goes full-width or the cards are reordered so pairs
match, and no card shows a dead half. Stat tiles pack the densest column count
that fits every figure on a 112px per-column floor and leaves no
singleton row: half-width cards usually run four across, a 3-up card
folds to 2×2. Full-width tables carry a tighter 7px cell gutter. Tables
bleed inside panels; right-aligned numeric columns, last column flush to
the panel edge. A highlighted (wash) card's tint extends into its table:
the sticky header, pinned first column and totals foot paint the same hue
mix as the card (`--pane`), and row hover deepens the same hue — a table
never becomes a foreign rectangle inside a tinted card.

At ≤960px the shell flips to top mode: the desk bar un-sticks and wraps
(wordmark + tools first, scope selects on their own row below), the deck
sticks to the top at 52px with 20px section gaps and horizontal scroll
(mask-faded at the right edge), and the Contents board becomes a single
column sheet with 14px × 16px inner padding and a max-height that keeps
the bar and deck visible. Table bodies scroll inside capped boxes (sticky
head, sticky first column, sticky totals foot); wide cards span the grid.
Below 900px the Data page's two columns stack. Print mode is a real
edition: grounds flip to white for both themes, desk bar, deck and
colophon vanish, all sections print, no split cards.

## Elevation & Depth

Carved, not drawn. The whole UI is one material worked at different
heights, and shadows only ever state elevation — they are never
decorative. Three moves: the surface (tile), the material cut down into
it (groove/well/cut), and the tile lifted out of it (raise). A lifted
control wears the standard tile recipe: a 1px cast rim, a soft 3px
drop, and a bright inset catch-lip along the top edge — lamplight from
above. Hover lifts the drop and dips the face a half-step toward the
well; the press gives the depth back by painting the control in the cut
color, settling it 1px into the surface. The Contents drawer is the one
sheet that hangs over the page: a full-bleed strip face (grained like the
deck) flush under the deck seam, casting a two-layer warm shadow over the scrim.

### Shadow Vocabulary
- **Tile rest / Tile hover** (`--tile`, `--tile-hi`): the control recipe, 1px rim + 3–5px cast + inset catch-lip; the whole control family wears it — buttons, selects, icon buttons.
- **Panel cast** (`0 1px 3px` in `--cast`): a card resting on the ground; barely-there.
- **Slab glow** (hue-tinted, `0 12px 30px −10px`): the slab's drop; the only colored shadow, and it only appears on the slab.
- **Drawer cast** (`0 10px 22px −4px` + `0 34px 68px −20px`): the Contents sheet's two-layer drop; Hearth `rgba(0,0,0,.86)`, Sand a 52% warm-ink mix.

### Named Rules
**The Carved Not Drawn Rule.** Depth comes from the five-step ground→cut
scale and the tile recipe. Never invent a new shadow; pick a step in the
vocabulary above (the Contents sheet uses its drawer cast).

**The Press Gives Back Rule.** Every raised control has a pressed
state that returns it to the material (`--cut`). Elevation is a promise
you can cancel; flat desk-bar utilities skip the lift and wash on hover
instead.

## Shapes

Gently squared, never pillowy. Controls and panels share an
8px corner; state flags take 5px; table measure-bars 2px. Folio deck
links are unboxed typography; Contents rows sit on 6–7px corners. The
14px slab is the one soft radius, reserved for the slab — if it isn't
asking you to start, it doesn't get to be soft. Borders are 1px seams in the
edge token — except table row seams, which ride the carve token (alpha,
composited rather than drawn); the anchor card thickens its
left seam to a 4px hue lip.
The drop-target state is a dashed landing ring inset 6px inside the
slab. Icons are stroke-based lucide glyphs inlined at build — no icon
scripts, no CDN — sized in em and colored by inherited `currentColor`,
so an icon never adds a new ink to a line of text.

## Components

### Buttons & controls
- **The control family:** every content button, select, and icon button wears the same recipe — raised tile at rest, half-step dip on hover, press painted in the cut color with a 1px settle. One family, one geometry: 36px, 8px corner, Plex 550. Desk-bar utility controls are the deliberate exception: flat utility chrome — transparent, no border/shadow, 6px corner, 36px tall, rest ink `--text-2`, hover a 7% ink wash with ink stepping to `--text-1`.
- **Neutral control:** the plain raised tile in the raise token; bone ink.
- **Intent controls (primary, danger):** intent is a tint, not a slab — the flag law on controls. A 14–16% hue wash over the resting surface (20–24% on hover). Hearth keeps the wash dark and lets the raw hue ink glow; Sand rides a pale wash with a derived dark ink (≈55% hue + 45% warm black) — the same law as the navigation hues.
- **Select tile:** native chrome switched off; own chevron masked into the muted ink. Hover: face dips to the hover token, cast brightens. Desk-bar scope selects flatten per the utility exception: transparent face, 12px carets at the right edge, scope glyph at left, hover wash.
- **Flat top-bar utilities:** Data link = bare hue glyph + word (no capsule/tile); theme, scale and privacy controls = ghost 36px icon buttons; account/period selects = plain text + caret. They wear no tile, border or shadow, so the bar reads quieter than the deck.
- **Field wells:** inputs are the family's wells — `--inset` fill with an inset shadow, the same corner and height as their raised siblings. Fields are wells, controls ride raised.
- **Icon button:** same tile at 36×36. The text-size control is an "A" glyph, not an icon.
- **Focus:** 2px accent outline, 2px offset, everywhere.

### State flags (ok / warn / bad / fetch)
- **Style:** 20px micro-caps, no border, 14%-alpha fill of the state ink over the surface.
- **Fetch variant:** the only dashed border in the system; accent ink; names its source.

### Picker popover (symbol pick)
- **Face:** the panel token with the 1px seam, 8px corner, the panels' pool cast and top catch-lip; an 11px rotated-square notch points at its trigger. Anchored top-right, 8px below the trigger.
- **Trigger:** the control family's well (`--inset`), micro-caps count badge.
- **Internals:** instrument-type groups as flab micro-caps headers; rows hover to the groove; a carved popfoot carries the picked count and a `tiny` clear control (26px, the family's geometry at one step down).
- **Selection law:** the pick lives in `?syms=` + `localStorage['afterclose.syms']`, never component-private state.

### Panels (cards)
- **Corner style:** 8px. **Background:** panel token. **Border:** 1px seam.
- **Pool:** each card floats on a deep black cast (`0 14px 24px -12px`; Sand rides the warm brown cast), plus a catch-lip on the top edge.
- **Figures (seal grammar):** kind rides face, ink, mark and trailing unit. A unit seal — a destination-hue chip drawing a stroke `$` for money or `#` for counts — sits on the field name (label text shares the seal's ink), never inside the numeral; the lead's hero has no field name, so its seal stands beside the number. Balances: Barlow Semi Condensed 600, bone ink, bare number. Signed flows and returns: gain/loss pair ink with ▲▼ and a leading `+`/`−`. Per cents trail as a raised `%` (never italic, never leading). Counts: IBM Plex Sans 600. A name is never set as a figure. Minus is the typographic U+2212 everywhere a figure or table cell prints one. Tiles stack label over figure on shared subgrid rows: a band's label row is as tall as its tallest label (so a wrap grows the band, never a phantom reserve), labels sit 5px above their own figure, bands are 16px apart, 16×20 grid gap, 112px column floor, and no single-figure spreads.
- **Lead variant (broadsheet law):** the decision section of each view steps OUT of its card — no face, border or pool; a 1px edge hairline above, a condensed uppercase kicker with a 22px hue dash, and its headline figure carries the card's only underline — a 6px rule in the destination ink (`--ink` on Sand, the hue in Hearth) under the hero. A lead that opens its grid drops the top hairline — the desk bar's seam is the page's top rule, never two lines. Wide leads ride the headline in a left rail with meta flush right. One lead per view.
- **Internals:** title + provenance `src` line; statementkit notes render as a list with small ember squares.

### Tables
- **Character:** the ledger itself. Barlow uppercase headers over carved row seams (`--carve` — alpha, so the line rides any hue wash under the table); row hover paints the groove; totals stand under a 2px rule in the same carve.
- **Measure bars:** allocation-style columns (weights, shares, exposures) draw a 7px accent bar normalized to the column max over a 2px well — no per-card opt-in. The track centres on 0 when the column can go negative (centre rule + diverging fill wearing the state pair — Verdigris gain, Coral loss, the calendar's scheme); otherwise the leftmost position is 0, the centre rule is gone, and the fill keeps the accent.
- **Number states:** P&L-direction numbers carry a tinted ▲/▼ mark by key law (the number itself keeps text ink); a printed zero dims one step, `n/a` dims further, and the previous figure of a prev-vs-current pair (opening/closing NAV, cost vs value) dims while both share the table.
- **Class grouping (Instruments vocabulary):** while unsorted, rows run by
class under a tint band — the class ink at 20% into the pane (Sand 6%), the
uppercase flab label lightened toward Bone (deepened on Sand) to hold 4.5:1,
the count in Driftwood. Sorting flattens the bands and each symbol's class
returns as a chip (the flag recipe at 16px) on the first column; a third click
on the sorted column releases the sort and the bands return. The card head
carries the class legend (`.cstrip`) as the card's static tell.
- **Sort + search chrome:** header labels are bare `.sortbtn` buttons — the caret is invisible at rest, ghosted at hover, lit on the sorted column (`↕` idle, `▲`/`▼` sorted; three states: none → asc → desc → none); search is one field in the card head (`.hfind`), magnifier glyph in the well, activation a tinted well with a hue ring — never the pressed tile; hits highlight with `mark.hl`, a 30% destination-hue wash (42% on Sand, where pale wash swallows 30) — never a foreign yellow. Filterable text columns add a funnel `.fbtn` beside the caret (ghosted, lit in the destination hue while the column carries terms); its `.fmenu` menu is the panel face at 260px with the popover cast and 8px corner, a value-search well, a Select all / Clear foot, and count-desc `value · count` checkbox rows hovering to the groove — checks rewrite `col:"value"` tokens into the card-head box, the only filter state.

### Navigation — the Folio (quiet deck + Contents drawer)
- **Flat desk bar:** 56px cooled plate (accent thread at its foot); wordmark, account/period selects, Data link and ghost tool buttons. Scope controls are transparent, borderless, shadowless 36px targets; rest ink `--text-2`, hover 7% ink wash and `--text-1`; focus ring accent. Data's glyph is the only hue in the bar.
- **Quiet deck:** sticky 56px strip under the bar. Unboxed current-destination trigger: Barlow 700 1.02rem + 3px hue underline scaling .42→1 on hover/open, bare 16px chevron rotating 180° (no ring); 40px target. One section link per card on the current page follows at 26px gaps, no leaders: 0.66rem tabular number + 0.9rem Barlow 600 label, 36px height, active = 2px × 18px bone bar + ink label; hover ink + 2px ink underline sweep.
- **Contents board (Drawer):** trigger opens a full-bleed strip-face sheet flush under the deck seam (0px gap), with the two-layer drawer cast over the scrim. Content sits on the 1180 measure; four columns (`columns:4`, 30px gaps) at desktop, one column at ≤960px. Headerless destination groups: 2-digit index, 13px destination glyph, Barlow group name, plain card total; marked child cards sit 32px indented under a 1px hairline guide with 23px hue icon tiles and 31px rows, followed by the remaining cards as wrapped 0.78rem secondary links (22px column gaps, 6px row gaps) on the same indent; long card titles print shortened labels. No "current" tag; the active destination group takes a 10% hue wash and hairline inset ring. Data is a top-bar link, not a group.
- **Interaction:** the trigger is a button with `aria-expanded`/`aria-controls`; Escape, scrim click, link click, header click or route change closes. Section/card links resolve to panel anchors (128px scroll-margin on desktop, 72px top mode). The deck lists every card on the current page; on Data it lists the Data page's sections and the board has no active group.
- **Top mode (≤960px):** deck 52px, 20px section gaps with a right-edge mask fade and horizontal scroll; trigger 36px; board one column, 14px × 16px inner padding, max-height leaves the bar and deck visible; top bar un-sticks and wraps.

### Shimmer slab (signature)
Full-width slab on the destination hue: 100° gradient toward
gold, dark ink on top, a light pass sweeping the band every 3.4s
(transform-only, quantized to ~30fps, killed under reduced motion).
Used exactly twice: the empty-tab first-upload CTA and the Data drop
zone. Ink on the band is always the warm near-black `#181410`; the
"Start / Choose CSVs" affordance is a translucent dark chip.

### Coverage footer
Colophon strip at the page bottom: files read / accounts / through-date,
uppercase Barlow labels at 0.74rem with 700-weight bone facts at 1.05rem
over driftwood captions; the re-parse progress strip sits on its top edge
while a backfill runs.

## Do's and Don'ts

### Do:
- **Do** inherit the destination hue via `[data-v]`; set it once on the deck/page and let the lead card and slab pick it up (each Contents group sets its own).
- **Do** reuse the tile recipe (`--tile`) for content controls, and give them a press in the cut color; desk-bar utilities stay flat by the navigation law.
- **Do** keep both editions working off the same rules: theme-dependent values are token swaps on `html[data-theme]`, never duplicated selectors.
- **Do** wear the derived `--ink` for hue-colored text in the Sand edition; washes may keep the vivid hue.
- **Do** test anything new against: light/dark/system, regular/large scale, ≤960px top mode, menu open/closed, and print.
- **Do** honor `prefers-reduced-motion`: the sweep is the only ambient motion and it must die quietly; nav hover/underline transitions also go to 0s.

### Don't:
- **Don't** invent a shadow; there are exactly four (tile, panel pool, slab glow, drawer cast for the Contents sheet).
- **Don't** use coral for anything but error/failure — never as a brand accent or a default tag.
- **Don't** border state flags, and never mix two destination hues in one page view (the open Contents board is the one navigation surface allowed one hue per group).
- **Don't** press controls into the surface (no inset shadows as the resting state); content controls ride raised, desk-bar utilities are deliberately flat.
- **Don't** add a CDN font, icon script, or external asset of any kind; every byte ships from the single binary; the grain tile is inline base64 in `app.css`.
- **Don't** grain the caption or colophon plate; grain belongs to the strip and the content plane (the frame bands stay clean).
- **Don't** round-trip a number that reaches the page through a float — display values keep exact decimals.
- **Don't** light a sort caret on an unsorted column or paint filter highlights with an off-palette yellow; the caret ladder is rest→ghost→lit and the wash is the destination hue. Don't give the column filter menu a private face or a foreign accent — it wears the panel face and the destination hue like every popover.
