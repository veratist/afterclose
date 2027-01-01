# Dev frontend architecture

SvelteKit 2 + Svelte 5 (runes) built by `@sveltejs/adapter-static` into a
pure SPA (`ssr = false`, `prerender = false` in `+layout.js`): the Go
binary embeds `web/frontend_dist` and answers unknown paths with
`index.html`. The frontend only ever talks to `/api` over `fetch` — no
server-side rendering, no server hooks. The one runtime dependency is
`lightweight-charts`; everything else (charts, tables, formatting) is
hand-rolled in `$lib`.

Related docs: [dev-backend-architecture.md](dev-backend-architecture.md)
(API + data flow), [dev-database.md](dev-database.md).

## Dev loop and delivery

- `npm run dev2` (the ONLY dev entry): concurrently runs `dev:go` (air
  hot-reload backend on 127.0.0.1:8172, `data-dev/`) and `vite dev` on
  8171 (`host: 0.0.0.0`, `strictPort`, `/api` proxied to 8172 — see
  `vite.config.js`).
- `npm run build` writes `frontend_dist` (its `.placeholder` must be
  restored after a build so `//go:embed all:frontend_dist` still
  compiles); `make build` then compiles it into the binary. Port 8172
  therefore also serves the LAST built frontend — during a UI discrepancy
  compare 8171 (source) vs 8172 (build).

## Boot and theming

`src/app.html` carries an inline script that applies saved prefs before
first paint (keep it when editing): theme and type scale.
`src/app.css` holds every design token, the `[data-v]` hue tables, and
all shared CSS recipes (grid, panels, lead layout rules, skeletons, `.cx-*` chart
classes). Fonts are self-hosted from `static/fonts/` (Barlow Semi
Condensed + IBM Plex Sans, absolute `/fonts/…` `@font-face` srcs).

| localStorage key | Written by | Effect |
|---|---|---|
| `afterclose.theme` | `Controls.svelte` | `html[data-theme]` = `light` (Sand) / `dark` (Hearth); unset follows OS |
| `afterclose.scale` | `Controls.svelte` | `html[data-scale=lg]` large type |
| `afterclose.acct` | `account.svelte.js` | selected account (desk-bar scope select) |
| `afterclose.analysis` | `settings.svelte.js` | analysis knobs fed to every import |

## Routes

| Route | Purpose |
|---|---|
| `/` | 307-redirects to `/data` (`+page.js`) |
| `/data` | operator page: Upload, Analysis settings + Consolidated, Accounts, Jobs (undo-first delete), Flex reports |
| `/jobs/[id]` | the AUDIT page: one job's stored reports through the shared `ReportGrid`, caption `audit · job #N · statementkit X` (`?tab=`, `?period=` ride the URL) |
| `/view/[tab]` | the account page: the selected account's overlay (`GET /api/accounts/{id}/report`) rendered by `ReportGrid`; no-statements slab CTA when the overlay is empty; the `instruments` tab swaps in `Instruments.svelte`, the `lab` tab swaps in `WhatIf.svelte` |
| `/spike` | dev-only scratch page exercising the lightweight-charts control set; reads the real `/api/series` |
| `+error.svelte` | catches bad `/view/<tab>` params |

The shell (`+layout.svelte`) has three parts: the caption bar, the menu strip,
and the main content. The caption bar (`CaptionBar.svelte`) is a full-width
sticky 56px flat strip carrying the wordmark (`Logo.svelte` inlines
`logo.svg?raw`), the scope selects (the account `<select>`, the page-published
report period, and the Data link), a 1px divider and the page tools
(`Controls`). The menu strip (`MenuStrip.svelte`) is the sticky strip under
it: the current destination trigger and one section link per card mounted on
the page (title + panel anchor, from `nav.js` `pageSections`), opening the
full-bleed contents menu (four-column groups of every card — marked rows plus
secondary links; `Data` stays a caption-bar link, not a menu group). The main
content is `<main class="content" data-v>`: the centred card column that
inherits the section hue into every card. The colophon at the page bottom
carries `files read / accounts / through` from `/api/coverage` and the
re-parse progress strip. Pages set no caption — the menu strip trigger names
the page. `navHref` carries `?period=` across `/view/` links; the report and
job pages publish their period to the caption bar through
`lib/captionbar.svelte.js`.

## Pages × components

Direct imports per route (derived from the `import … from '$lib/…'`
statements; nesting listed under "composition"):

| | data | jobs/[id] | view/[tab] | layout | error | spike |
|---|---|---|---|---|---|---|
| `Panel.svelte` | ✓ | ✓ | ✓ | | | |
| `Table.svelte` | | ✓ | (via ReportGrid) | | | |
| `Term.svelte` | | (via ReportGrid) | (via ReportGrid) | | | |
| `ReportGrid.svelte` | | ✓ | ✓ | | | |
| `Instruments.svelte` | | (via ReportGrid) | (via ReportGrid) | | | |
| `WhatIf.svelte` | | | ✓ | | | |
| `Skeleton.svelte` | | ✓ | ✓ | | | |
| `Skel.svelte` | ✓ | (via Skeleton) | (via Skeleton) | | | |
| `Upload.svelte` | ✓ | | | | | |
| `Settings.svelte` | ✓ | | | | | |
| `Consolidated.svelte` | ✓ | | | | | |
| `FlexSettings.svelte` | ✓ | | | | | |
| `AnalysisCharts.svelte` | | (via ReportGrid) | (via ReportGrid) | | | |
| `CaptionBar.svelte` | | | | ✓ | | |
| `MenuStrip.svelte` | | | | ✓ | | |
| `Logo.svelte` | | | | (via CaptionBar) | | |
| `PeriodPicker.svelte` | | | | (via CaptionBar) | | |
| `Icon.svelte` | | | | (via CaptionBar/MenuStrip) | | |
| `Controls.svelte` | | | | (via CaptionBar) | | |
| `views.js` | | ✓ | ✓ | ✓ | | |
| `api.js` | ✓ | ✓ | ✓ | (via account) | | |
| `backfill.svelte.js` | | ✓ | ✓ | ✓ | | |
| `fmt.js` | ✓ | ✓ | (via ReportGrid) | | | |
| `period.js` | | ✓ | ✓ | | | |
| `instruments.js` | | ✓ | ✓ | | | |
| `series.js` | | (via ReportGrid) | (via ReportGrid) | | | ✓ |
| `charts.js` | | (via ReportGrid) | (via ReportGrid) | | | |
| `laws.js` | | | | ✓ | | |
| `account.svelte.js` | ✓ | | ✓ | ✓ | | |
| `captionbar.svelte.js` | (via CaptionBar) | ✓ | ✓ | | | |
| `settings.svelte.js` | (via Settings/Upload) | | | | | |

Composition edges: the layout caption bar → `Logo` + `PeriodPicker` +
`Controls` + `Icon`; the layout menu strip → `Icon` + `nav.js`; `Skeleton` →
`Panel` + `Skel`; `ReportGrid` → `Panel`/`Table`/`Term`/`AnalysisCharts`
+ `fmt`/`period`/`series`/`charts`; both report pages → `ReportGrid`;
`WhatIf` → `PnlCalendar` + `fmt`/`period`/`series`/`api`;
`Upload` → `api.importFiles` + `settings`;
`Settings`/`Consolidated`/`FlexSettings` → `api`. `/spike` is scratch,
not a consumer of the shared modules.

## Component inventory ($lib)

| Module | Role |
|---|---|
| `Panel.svelte` | the card: `.panel` with title/src head and `notes` (statementkit's own provenance lines, rendered once per tab by `ReportGrid`'s pick/drop filter); optional `tag` snippet printed after the title (the Instruments card uses it for the class legend); provides the `panel-head` context — the card's single head-search field + count, claimed by the card's Table |
| `CaptionBar.svelte` | the caption bar: wordmark link, scope selects (account, page-published period, Data link), divider, page tools; picking an account re-enters the current view so it resolves that account's newest import |
| `MenuStrip.svelte` | the menu strip: destination trigger (opens the contents menu, toggles `aria-expanded`) + one section link per card on the page; owns `menuOpen`, the Escape/outside-click close and the scrim |
| `PeriodPicker.svelte` | the report-period select rendered in the caption bar (All periods / Reports YTD·MTD·Day / Months by year / Years, calendar glyph, skeleton while pending); fed from the page's published `captionbar.period` |
| `captionbar.svelte.js` | shared `$state` for what pages publish to the caption bar: `period` (report + job pages); each effect's cleanup clears only its own object |
| `Table.svelte` | the report table, two modes: LOCAL (`rows` prop — filter/sort/windowed render in the browser) and SERVER (`fetchRows` fn — the `/rows` endpoint filters, sorts and pages; skeleton `<tr>`s hold the window while pages land). Virtualization both modes: measured fixed row height + spacer `<tr>`s, so one `.tbody` box never mounts more than ~a page of DOM. Click-to-sort headers cycle three states per column (none → asc → desc → none; money columns enter descending; a `banded` class table returns to bands on release); `classOf`/`banded` props carry instrument-class identity (`instruments.js` classOf): a banded local table runs unsorted rows by class under tint bands, a flat one prints the class chip on the first column — no other page passes either; one search field per card, printed in the card head via `panel-head`, parsed by `query.js`: bare terms AND (folded substring across the non-masked columns' display or raw text, marked with `<mark>`), `col:"value"` terms exact folded equality on the column's displayed cell text (same column OR, columns AND, `(blank)` for missing; column terms never paint marks) — account/members never take part, so a masked id cannot be probed; `search={false}` opts a table out (two visible tables in one card keep one field, one driver); the row count (`M of N rows matched`) prints in the head too. Filterable columns (text-kind `kind()`, unmasked, not synthesized, with a string value seen) print a funnel `.fbtn` beside the sort caret: a fixed checklist menu `.fmenu` of the column's distinct displayed values (value search input, Select all / Clear, `value · count` rows sorted count-desc then name, live-apply) whose checks rewrite `col:"value"` tokens into the card-head box — the box is the only filter state, so reopening derives the checkmarks from it. Number decoration is by key rules from `fmt.js`: allocation-style keys (`isAlloc`: weights, `*_pct` exposures, share, coverage) draw a bar with no column flag — the track centres on 0 when the key `negable` or the column's data shows a negative, else the leftmost position is 0; P&L keys (`isPnl`) get the ▲/▼ mark by default (expense/income components stay unmarked); `PREV` pairs (opening/closing NAV, open/close price, cost basis vs market value, statement cost vs window avg fill) dim the previous cell when both keys share the table; cells printing a zero dim one step, `n/a` further |
| `query.js` | the search-box grammar shared by `Table` (local filter), `rows.js` (server wire) and its Go twin `store/rows.go` (`parseQ`/`colText`): `foldQ`, `parseQ(text, resolve)` (bare terms AND, `col:"value"` terms, `(blank)`, quotes/escapes; a name that resolves to no filterable column stays bare text), `formatQ` (box text uses display labels, the wire uses column keys) |
| `fmt.js` | `money/pct/count/cell/human`, the dollar rule behind `money()` (`|v|` < 10,000 → 2dp; from 10,000 → whole dollars; from 1,000,000 → K/M/B/T suffix so the numeral never carries a second thousands separator; counts never scale), the `NAMES` human-header dict behind `label()` (every rendered field key needs a NAMES entry), the display-role key rules (`kind`, `isAlloc`, `isPnl`, `negable`, `PREV`), `CHECKS`/`checkSentence` |
| `views.js` | the eight destinations (seven nav groups + `data`): hue key `v`, tab key, href |
| `nav.js` | the contents-menu metadata: section lists and card marks per destination, `pageSections` (menu strip links mirror the mounted cards' titles and anchors) and `slugTitle` (panel anchor ids) |
| `laws.js` | `packLeads()`: measures lead cards and figure grids, writes inline `grid-template-columns` (the packing law cannot live in CSS) |
| `Skel.svelte` / `Skeleton.svelte` | shimmer placeholders sized to the real controls (no drop-in shift when data mounts) |
| `Upload.svelte` | `label.slab` drop/pick zone; starts the import itself and routes to the new job |
| `ReportGrid.svelte` | the seven report tabs as one component: renders a fragment dict (`{target: report}` — identical shape from the account overlay or a job view) as Panel cards; the eighth `instruments` tab-delegate renders `Instruments.svelte`; props `{tab, period, frag, sources, seriesAccount, strict, jobID}` |
| `WhatIf.svelte` | the history lab (`/view/lab`): server-scoped presets from `/api/accounts/{id}/lab/facets` + `/lab/sweeps`, answer cards from `/lab/query` (question, scope, baseline/counterfactual/delta, status/pending presets, unanswerable path, sticky preset dock), affected-trade rows, leave-one-out findings, and the period-scoped comparison report cards; the P&L calendar card passes exit-day what-if deltas into `PnlCalendar` and leaves when no annotation exists |
| `Instruments.svelte` | the instruments tab: the server-paged symbol vocabulary; reads `instrumentsPage(account/job)` with `counts`/`all_total`/`as_of`, passes a `fetchRows` that also stores the roster meta for the lead count and class legend, and feeds Table's filter menu through `instrumentValues` |
| `instruments.js` | shared report-fragment row adapters (`tradeFlat`, `openFlagIf`, `spRow`, `perfFlat`) and the instrument-class descriptor `classOf` used by Instruments and Table chips |
| `rows.js` | the client mirror of `store/rows.go` `rowsLaw`: `ROWS_LAW` (list key + nested-path map, e.g. `bought_proceeds → bought.proceeds_base`) and `fetchFor(target, acct, map)`, which builds `Table`'s `fetchRows` prop over `api.rows()` (column terms ride the law to stored paths; `.values(col, q, from, to)` feeds the filter menu via `api.rowValues()`) |
| `Settings.svelte` | analysis knobs (rf/alpha/horizon/tickers/account) persisted to localStorage, applied silently to every import |
| `Consolidated.svelte` | the `consolidated` account setting (`GET/POST /api/settings`) |
| `FlexSettings.svelte` | Flex report setups CRUD + pull-now; self-refreshes only while a pull is in flight |
| `Icon.svelte` / `Logo.svelte` | Lucide glyphs; the wordmark SVG inlined via `?raw` so `currentColor` follows the theme |
| `Controls.svelte` | large-type toggle, theme cycle System→Sand→Hearth |
| `Term.svelte` | CSS-only glossary tooltip |

## Data access and literal preservation

- `api.js`: `jget` (throws on `!ok`), `jsend`, `jbody` (keeps a
  `r.text()` fallback so a non-JSON error body still surfaces), `say(e)`
  (one human sentence per known failure), `importFiles` (multipart
  `files[]`). Two report caches, both module-global: `jview(id)` holds
  each job's `{job, view}` (immutable per import), `areport(acct)` holds
  the account's light overlay promise shared by every tab. `rows(acct,
  target, p)` fetches one page from the `/rows` endpoint (reply
  `{list, total, matched}`), `instrumentsPage(acct, jobID, p)` fetches
  one Instruments roster page (`{rows, total, matched, counts, all_total,
  as_of}`), both cached by request URL in the same bounded 64-page map
  busted with the report caches; `rowValues(acct, target, p)` and
  `instrumentValues(acct, jobID, p)` fetch one column filter menu page
  (reply `{values:[{v,n}], distinct}`). Every mutation busts them:
  `dropReport(id)` on delete, `dropReportAll()` after an import (any
  import can move any overlay), `clearReports()` when a backfill swaps
  report generations.
- `backfill.svelte.js`: polls `/api/backfill` once on mount, fast while
  `running`, hourly when idle, with a wake on visibility/focus; a change in
  `{run,done,failed,version}` clears cached reports, bumps `backfill.gen`
  and refreshes the account metadata.
- `account.svelte.js`: shared `$state` for the desk-bar account picker + coverage.
  The selection names WHICH account overlay to render — no job
  resolution, no redirects. Refreshed on layout mount, after upload/delete,
  and on backfill status changes rather than every navigation.
- `series.js`: `series()` (account pages) vs `ownSeries()` (job pages,
  refuses the fallback by checking `account_used`) — the fallback rules
  are in dev-database.md "Account space"; `lit(rec, key)` regexes a
  numeric literal out of the stored record TEXT (labels print the exact
  stored decimal), `num()` floats it for geometry only. Both read through
  `api.js` `fetchSeries()`, a module cache keyed account|target busted
  with the report caches.

## The report pages (`/view/[tab]` + `/jobs/[id]`)

One component renders both: `ReportGrid.svelte` draws the five report tabs
(`summary | holdings | perf | income | trading`, URL-driven
so the menu strip deep-links) from a fragment dict. Rules that shape them:

- `/view/[tab]` feeds it the overlay's `targets` + `sources`; a card
  whose source is a whole window aggregate prints that window in the
  panel `.sub` (the flag comes from the server merge rules, not a JS
  re-derivation).
  `period.js` `windowSub(sources, name, wide)` is the one helper; `wide`
  cards (the undated aggregates: window-performance, risk-measures,
  financing-legs) state their
  coverage regardless of the whole flag.
  Charts use `series()`; `ReportGrid` fetches only the active tab's series
  targets and accumulates them per account space across tab switches.
  A cached report variant (`areportPeek`) paints without blanking, so
  light-tab switches keep `ReportGrid` mounted instead of re-fetching rows.
- `/jobs/[id]` feeds it the job's stored `view` with `strict`; charts
  then use `ownSeries()` (audit only), window `.sub`s never print, and
  the caption reads `audit · job #N · statementkit X`. Both pages fetch
  again when `backfill.gen` bumps (a report generation swapped
  underneath). The audit page's own `data` tab is the job audit listing
  (Files, Ticker map, Family stated): it NEVER responds to the period
  period pick — only the report tabs share `?period=`.
- Tables read the fragment slices; `period.js` filters rows to the
  `?period=` window (`per()`): dated rows by span overlap (the span-key
  list mirrors `store/rows.go` `spanOf()`), undated rows stay,
  and the DAY pick drops everything — monthly files only, the page
  prints that note. Server tables take the same window through `Table`'s
  `win` prop (`from`/`to`; day → empty), so local and server paths agree.
- On `/view/` pages the heavy targets (symbol-pnl, holdings,
  window-performance) are SERVER tables: the light
  report strips them to `rows_count` (mechanism: dev-backend-architecture.md
  "Account overlay"), which seeds the head count; pages, filters and sorts
  go to `/rows` — one `q` carrying the query.js grammar (server twin
  `store/rows.go` `parseQ`/`rowMatchesTerms`; the wire maps column terms
  to stored paths through `ROWS_LAW`), loaded pages cover overlapping
  offset/page-size requests (a settled page size never refetches page 0),
  a gen counter dropping responses superseded by a newer sort/filter. The
  filter menu's distinct values come from `/rows/{target}/values` (window
  applied, top 300 by count + `distinct` total, `q` searches the list;
  masked col → 400).
  `/jobs/[id]` (strict)
  keeps every card local: a job's own view payload ships full lists.
- The `instruments` tab is a RE-SLICE, never consumer math: the same
  fragments plus the `holdings`/`weights` series (per-`dim`).
  The header instrument picker was removed; the tab renders the
  vocabulary view.
  Sums run over additive rows only —
  non-additive values (weights, ratios, returns) are group-summed only
  when the fragment's own rows add up, otherwise nothing prints; a
  picked symbol missing from a family prints the book rows with a `.sub`
  stating the gap, instead of invented numbers.
- Analysis time-series use `AnalysisCharts.svelte` (lightweight-charts,
  canvas): modes `bars / lines / navgrowth / nav` plus a generic
  `mode='value'`; points sorted chronologically page-side; null-bearing
  records dropped, never `?? 0`; colors/fonts read from the app's CSS
  tokens and re-applied when `data-theme`/`data-scale` flip; tooltips
  print stored literals.
- SVG builders in `charts.js` (`waterfall`, `sankeyBridge`, `hbars`,
  `hourHist`, `stackArea`) return markup strings injected via `{@html}`; they
  must wear the global `.cx-*` token classes (parent-scoped rules never reach
  injected nodes) and carry no font-size attributes.
- Card ownership: Summary is the quick-look tab (Net asset value lead,
  NAV bridge, Trading calendar, NAV over time — brief repeats of detail
  tabs are intended). Holdings owns positions and exposure: Allocation
  (absorbs Position weights), Holdings, Concentration, Cash books,
  Leverage, FX exposure, Symbol P&L; Concentration is one flat table with
  an explicit Dimension column so columns align, sub = as_of. Instruments
  is the single All instruments card. Performance owns time series and
  risk: Cumulative TWR (sole lead), Money-weighted return (XIRR), Deposit
  & withdrawal timing, Dated flows, Period returns, Monthly returns vs
  benchmarks, Risk & return (ratios, series and tail risk merged), Risk
  measures vs benchmark, Window performance, Attribution vs benchmark and
  Contribution to return by symbol. The NAV bridge (opening NAV to closing
  NAV) spans the picked window's NAV lead: attribution blocks inside the
  window and the perf-summary rollup (only when the pick contains its whole
  span) feed the buckets, and the residual closes the gap they leave.
  It draws as a one-pool Sankey: Opening and positive buckets flow into
  the pool bar (`Bridge total` = either column's sum, not a statement NAV),
  Closing and negative buckets flow out, ribbon width = |v|.
  Side nodes sit with padding gaps so ribbons bow into the flush pool bar;
  negative anchors or an empty pool fall back to the waterfall. The residual
  always prints (a zero residual labels 0.00 with no band).
  The Summary lead + bridge row carries `.split` (tracks 1fr 2fr, so the
  Sankey gets 2/3 of the row above 960px and stacks below the bridge at
  ≤960px).
  Consolidated/family windows carrying several accounts' records render no
  bridge.
  Income owns income, costs and tax: Dividends (sole lead), Dividend
  symbols, Cash sweep yield, Borrow fees, Interest (absorbs Financing
  legs), Income & cost lines by account-year, Wash sales, Realized
  short/long term and Account-year ratios; Trading owns Fill structure,
  Holding period, Fills by hour, Trade summary, Futures roll cost and Cost
  basis check. Retired `/view/costs` and `/view/tax` slugs redirect to
  `/view/income`.
  Realized short/long term prints the selected account's year rows as tiles
  (realized_total headline, ST/LT gain/loss buckets, unrealized block when
  the record carries it); the consolidated `all` space keeps the table.
- Cards with no data self-hide — an empty card is a pass, not a bug;
  null-valued records display `—` verbatim. Gates key on windowed/merged
  rows or, for heavy `/view/` targets, `rows_count` from the light payload
  (which ships `records: []`); a server table mounts when `rows_count > 0`.
