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
first paint (keep it when editing): theme, type scale, rail width.
`src/app.css` holds every design token, the `[data-v]` hue tables, and
all shared CSS recipes (grid, panels, lead law, skeletons, `.cx-*` chart
classes). Fonts are self-hosted from `static/fonts/` (Barlow Semi
Condensed + IBM Plex Sans, absolute `/fonts/…` `@font-face` srcs).

| localStorage key | Written by | Effect |
|---|---|---|
| `tapehouse.theme` | `Controls.svelte` | `html[data-theme]` = `light` (Sand) / `dark` (Hearth); unset follows OS |
| `tapehouse.scale` | `Controls.svelte` | `html[data-scale=lg]` large type |
| `tapehouse.railw` | `+layout.svelte` | rail width px (clamped 180–480) |
| `tapehouse.acct` | `account.svelte.js` | selected rail account |
| `tapehouse.analysis` | `settings.svelte.js` | analysis knobs fed to every import |

## Routes

| Route | Purpose |
|---|---|
| `/` | 307-redirects to `/data` (`+page.js`) |
| `/data` | operator page: Upload, Analysis settings + Consolidated, Accounts, Jobs (undo-first delete), Flex reports |
| `/jobs/[id]` | the report page: seven tabs of Panel cards over one job's stored reports (`?tab=`, `?period=` ride the URL) |
| `/view/[tab]` | resolver shim: picks the newest import for the rail-selected account (`pickJob`) and forwards to `/jobs/{id}?tab=…`; with no import, renders the "No statements yet" slab CTA |
| `/spike` | dev-only scratch page that proved the lightweight-charts control set; reads the real `/api/series` |
| `+error.svelte` | catches bad `/view/<tab>` params |

The shell (`+layout.svelte`): resizable rail with the wordmark
(`Logo.svelte` inlines `logo.svg?raw`), the account `<select>`, the eight
rainbow nav links from `views.js` (each `<a data-v>` carries a hue;
`<main data-v>` inherits the section hue into every card), and the
coverage line (`files read / accounts / through` from `/api/coverage`).
`navHref` carries `?period=` across `/view/` links.

## Pages × components

Direct imports per route (derived from the `import … from '$lib/…'`
statements; nesting listed under "composition"):

| | data | jobs/[id] | view/[tab] | layout | error | spike |
|---|---|---|---|---|---|---|
| `Title.svelte` | ✓ | ✓ | ✓ | | ✓ | |
| `Panel.svelte` | ✓ | ✓ | ✓ | | | |
| `Table.svelte` | | ✓ | | | | |
| `Term.svelte` | | ✓ | | | | |
| `Skeleton.svelte` | | ✓ | ✓ | | | |
| `Skel.svelte` | ✓ | (via Skeleton) | (via Skeleton) | | | |
| `Upload.svelte` | ✓ | | | | | |
| `Settings.svelte` | ✓ | | | | | |
| `Consolidated.svelte` | ✓ | | | | | |
| `FlexSettings.svelte` | ✓ | | | | | |
| `AnalysisCharts.svelte` | | ✓ | | | | |
| `Logo.svelte` | | | | ✓ | | |
| `Icon.svelte` | (via Title) | (via Title) | (via Title) | ✓ | | |
| `Controls.svelte` | (via Title) | (via Title) | (via Title) | | | |
| `views.js` | | ✓ | ✓ | ✓ | | |
| `api.js` | ✓ | ✓ | ✓ | (via account) | | |
| `fmt.js` | ✓ | ✓ | | | | |
| `period.js` | | ✓ | | | | |
| `series.js` | | ✓ | | | | ✓ |
| `charts.js` | | ✓ | | | | |
| `laws.js` | | | | ✓ | | |
| `account.svelte.js` | ✓ | | ✓ | ✓ | | |
| `settings.svelte.js` | (via Settings/Upload) | | | | | |

Composition edges: `Title` → `Icon` + `Controls`; `Skeleton` → `Panel` +
`Skel`; `Table` → `fmt`; `AnalysisCharts` → `series`; `Upload` →
`api.importFiles` + `settings`; `Settings`/`Consolidated`/`FlexSettings`
→ `api`. `/spike` is a catalog-quality scratch page, not a consumer —
exclude it from "shared across N pages" reasoning.

## Component inventory ($lib)

| Module | Role |
|---|---|
| `Panel.svelte` | the card: `.panel` with title/src head and `notes` (statementkit's own provenance lines, rendered once per tab by the page's pick/drop filter) |
| `Title.svelte` | page caption (`.top h1`, icon in the section hue) + `.tools` slot + theme/scale `Controls` |
| `Table.svelte` | report table: `label()` headers, diverging `bar` columns, `sign` marks, `foot` totals, `.tbody` scroll box, "show all" rowbar |
| `fmt.js` | `money/pct/cell/human/groupLit`, the `NAMES` human-header dict behind `label()` (every rendered field key needs a NAMES entry), `CHECKS`/`checkSentence` |
| `views.js` | the eight rail destinations: hue key `v`, tab key, href |
| `laws.js` | `packLeads()`: measures lead cards and figure grids, writes inline `grid-template-columns` (the packing law cannot live in CSS) |
| `Skel.svelte` / `Skeleton.svelte` | shimmer placeholders sized to the real controls (no drop-in shift when data mounts) |
| `Upload.svelte` | `label.slab` drop/pick zone; starts the import itself and routes to the new job |
| `Settings.svelte` | analysis knobs (rf/alpha/horizon/tickers/account) persisted to localStorage, applied silently to every import |
| `Consolidated.svelte` | the `consolidated` account ruling (`GET/POST /api/settings`) |
| `FlexSettings.svelte` | Flex report setups CRUD + pull-now; self-refreshes only while a pull is in flight |
| `Icon.svelte` / `Logo.svelte` | Lucide glyphs; the wordmark SVG inlined via `?raw` so `currentColor` follows the theme |
| `Controls.svelte` | large-type toggle, theme cycle System→Sand→Hearth |
| `Term.svelte` | CSS-only glossary tooltip |

## Data access and the literal law

- `api.js`: `jget` (throws on `!ok`), `jsend`, `jbody` (keeps a
  `r.text()` fallback so a non-JSON error body still surfaces), `say(e)`
  (one human sentence per known failure), `importFiles` (multipart
  `files[]`). `jview(id)` caches each job's `{job, view}` module-globally
  — report JSON is immutable per import, so rail-nav remounts paint from
  cache; `dropReport(id)` evicts on delete.
- `account.svelte.js`: shared `$state` for the rail picker + coverage;
  `pickJob(jobs)` prefers the job STAMPED for the selection, then
  meta-contains matches preferring uploads over Flex pulls.
- `series.js`: `series()` / `ownSeries()` — job-page charts refuse the
  `all` fallback by checking `account_used`; `lit(rec, key)` regexes a
  numeric literal out of the stored record TEXT (labels print the exact
  stored decimal), `num()` floats it for geometry only. This is the
  frontend half of the no-float-round-trip law (AGENTS rule 4).

## Report page (`/jobs/[id]`)

The biggest page: one job's `/view` fragments rendered as Panel cards
per tab (`summary | holdings | perf | income | costs | tax | trading`,
URL-driven so the rail deep-links). Rules that shape it:

- Tables read `view[target]` slices; charts read `ownSeries()` snapshots
  (cross-period by design — one session reports only its own window).
- `period.js` filters dated rows to the `?period=` window (`per()`);
  undated rows stay.
- Analysis time-series use `AnalysisCharts.svelte` (lightweight-charts,
  canvas): modes `bars / lines / navgrowth / nav` plus a generic
  `mode='value'`; points sorted chronologically page-side; null-bearing
  records dropped, never `?? 0`; colors/fonts read from the app's CSS
  tokens and re-applied when `data-theme`/`data-scale` flip; tooltips
  print stored literals.
- SVG builders in `charts.js` (`waterfall`, `hbars`, `hourHist`,
  `stackArea`) return markup strings injected via `{@html}`; they must
  wear the global `.cx-*` token classes (parent-scoped rules never reach
  injected nodes) and carry no font-size attributes.
- Cards with no data self-hide honestly — an empty card is a pass, not a
  bug; null-valued records display `—` verbatim.
