# Dev backend architecture

One Go binary (`cmd/afterclose`) embeds the built SvelteKit frontend,
serves a JSON API under `/api`, and owns one SQLite file as its only
durable state. All statement parsing goes through the statementkit Go
binding — no statement parsing is done in Go (`AGENTS.md` rule 3). The
`lab/` engine computes trade counterfactuals and metrics in Go from
statementkit-extracted `trades` records with exact-decimal money
(`lab.Dec`), and report JSON reaches the browser byte-verbatim.

Related docs: [dev-database.md](dev-database.md) (schema + mock rows),
[dev-frontend-architecture.md](dev-frontend-architecture.md).

## Package map

| Package | Files | Responsibility |
|---|---|---|
| `cmd/afterclose` | `main.go` | CLI (`serve`, `version`); boot order; embedded static file server with SPA fallback |
| `server/` | `server.go` `rows.go` `zip.go` `series.go` `flex.go` `lab.go` | HTTP routes, rows endpoints, import handler, zip unpack, error bodies (always JSON `{"err":…}`) |
| `store/` | `store.go` `series.go` `rows.go` `overlay.go` `fills.go` `instruments.go` `flex.go` | SQLite migrations, the import transaction, all queries, series snapshots, the rows page helper, the per-account overlay merge, the fills snapshot and nav lookup, Flex config/ledger rows |
| `lab/` | `dec.go` `fill.go` `ledger.go` `calendar.go` `metrics.go` `query.go` `rules.go` `answer.go` `sweeps.go` | exact-decimal trade ledger, NYSE calendar, report metrics, strict query/rule decode, what-if evaluation, sweeps and fragility |
| `parse/` | `parse.go` | the ONLY statementkit caller: one session → per-target JSON + meta |
| `pull/` | `flex.go` | IB Flex Web Service engine: fetch-only, spool, dedup, hand-off to `store.Import` |
| `update/` | `update.go` `install.go` `restart_unix.go` `restart_windows.go` | daily GitHub release check, checksum-verified asset download, in-place executable swap and restart |
| `web/` | `web.go` | `//go:embed all:frontend_dist` |
| `native/` | (build output) | statementkit checkout at the pinned tag, `libstatementkit_c.a`, `env.sh` (CGO flags), `libstamp.go` (keys the Go link cache to the lib hash) |

The Go build cache does not track `-L` archives, so `make native` writes
`native/libstamp.go` (const = hash of the `.a`) and `main.go` blank-imports
it — any lib rebuild busts the cache and forces a real relink.

## Boot sequence (`afterclose serve`)

1. `store.Open(<AFTERCLOSE_DATA_DIR>/afterclose.db)` — WAL, busy_timeout,
   pending migrations (`PRAGMA user_version`). Migration DDL is fully
   synchronous here, so no other writer ever sees a mid-migration schema.
2. `store.BackfillOverlay()` — synchronous materialization of the
   per-account overlay (see Account overlay): a rule-version mismatch or
   an unapplied job replays from `reports` before the port opens.
3. `store.StartBackfill()` — re-parse stale done jobs in the background
   (see Rebuild); the API answers with the old reports until each swap.
   Runs after Open so it only ever parses against the post-migration
   schema. First heals the `fills` snapshot from stored `trades` reports
   when its law or input signature moved (no parsing).
4. `server.New(st, up)` — the `/api` mux; `update.New(st, version)` also
   runs `Loop` in a goroutine: on boot (when the last check is ≥24h old) and
   hourly it checks the GitHub release, and when `update.auto` is on (default)
   installs and restarts onto a newer build (dev builds never check).
5. unless `AFTERCLOSE_FLEX_OFF=1`: `go pull.New(st, <data>/flex).Loop(ctx)`
   — Flex engine on a 5-minute tick.
6. `http.ListenAndServe(AFTERCLOSE_BIND)` (default `127.0.0.1:8172`) over
   a root mux: `/api/` → API, `/` → embedded `frontend_dist` with SPA
   fallback (unknown paths serve `index.html`; `/api/*` misses 404).

Env vars: `AFTERCLOSE_DATA_DIR` (default `data`), `AFTERCLOSE_BIND`,
`AFTERCLOSE_FLEX_OFF=1` (silence the puller for manual tests),
`AFTERCLOSE_FLEX_URL` (Flex base-URL override, test-only),
`AFTERCLOSE_UPDATE_URL` (releases API base override, tests/drills).

Update routes: `GET /api/update` (Status), `POST /api/update/check` (run a
check; auto-installs when enabled), `POST /api/update/apply` (install the
available release), `POST /api/update/auto` (`{"auto": bool}`). Settings keys
`update.auto` (`1`/`0`, default on) and `update.last_check` (RFC3339) live in
the `settings` table. Release assets are `afterclose_<ver>_<os>_<arch>.tar.gz`
(`.zip` on Windows) plus `SHA256SUMS`; on Windows the running exe is renamed
to `.old` before the swap and `*.old` is removed at next boot.

## Data flow

How bytes become database rows. Two ingest paths, one import transaction.

```
  browser Upload.svelte                 pull.Engine (5-min tick)
  POST /api/import                      SendRequest → ref_code
   files[] (+.zip unpacked by            GetStatement polls ref
   server/zip.go)                          │
        │                                  │ spool <data>/flex/<cfg>/*.xml
        │                                  │ sha256 dedup vs flex_pulls
        ▼                                  ▼
      server.importHandler          engine.ingest → st.Import(…, "all")
   account="" → group files by
   store.DetectAccountOne, one
   Import per account ("auto")
        │
        ▼
   store.Import(files, targets, tickers, account)   — ONE tx:
     1. validate: isXML(b) or CSV carries the ",Data," marker;
        every target matches the allowlist regex
     2. jobs INSERT (status='pending'), account = arg, else
        filename/content detection, else 'unknown'
     3. files INSERT per artifact: blob, sha256, basename,
        kind/period from the IBKR filename convention
     4. parse.Run  ──CGO──▶  statementkit session (native lib, v0.8.0)
          NewSession(targets)
          Feed(bytes); EndFile()   per file
          Report() → {"files":N,
                      "targets":{target: JSON,…}, "meta":{…}}
        ◀── parse.Result (raw JSON per target; numbers verbatim)
     5. reports INSERT per target (byte-verbatim)
     6. applyMeta: re-label job, register accounts() rows from meta
     7. seedFilePeriods: PA files get the meta session window
     8. snapshots(): dated records of the 10 chartable targets →
        series rows (rec = raw bytes sliced by InputOffset)
     9. remergeJob: the job's records merged into the overlay space of
        every account it touches (same tx — see Account overlay)
    10. rebuildFills: wipe and re-lift the consolidated fills snapshot
        from every done job's trades report (same tx)
    11. jobs UPDATE status='done', meta, sk_version → COMMIT
        (a parse failure stores status='error' + err instead)
```

### The statementkit contract

- `parse.Run` is the whole binding surface: one `sk.NewSession` fed every
  file of the job (`Feed` + `EndFile` each), one `Report()` out. The
  session sees ONLY this job's files and reports only its own window —
  cross-period charts therefore read the DB-side `series` snapshot table,
  not live reports.
- The library version is pinned at build time (`make native` clones tag
  `v0.8.0`; `parse.Version()` is what every job's `sk_version` records).
- Numeric literals never round-trip a Go/JS float on a path that reaches
  a displayed value: `reports.report` and `series.rec` hold raw text.
  Format detection is statementkit's job (`meta.files[].format`); the
  only byte afterclose itself reads from an XML body is its first
  non-whitespace character (routing, `isXML`).

### Output into the database

Every write of one import lands in a single transaction — a job is
either fully present or absent. The seven write surfaces:

| Table | Written by | Content |
|---|---|---|
| `jobs` | insert at import start, update at commit | recorded account, requested targets/tickers, meta JSON, `sk_version` |
| `files` | per-artifact insert | the bytes themselves — the DB can rebuild everything |
| `reports` | per-target insert after parse | one verbatim JSON per produced target |
| `accounts` | `applyMeta` | ids the SUCCESSFUL parse proved |
| `series` | `snapshots` | dated records of `seriesTargets` (see `store/series.go`) under the job's own account space |
| `overlay` | `remergeJob` | the same records merged into every account space the job touches (see Account overlay) |
| `fills` / `fills_meta` | `rebuildFills` | consolidated fill rows from every done job's `trades` top-level records, plus law/signature/counters |

The Flex path feeds the same `store.Import` with `account="all"`; its
protocol-envelope handling (SendRequest/GetStatement, error codes,
pacing) never touches report content — the documented
`<FlexStatement ` marker is the only body text the puller reads.

### Account overlay

Jobs are the immutable import ledger; the overlay is the report the app
actually shows — one merged report per account, materialized in
`store/overlay.go` and served by `GET /api/accounts/{id}/report`. It is a
cache of a cache: rebuilt from stored `reports` without the parser
(dev-database.md, "overlay"); merging is keyed text, not math (`AGENTS.md`
rules 3–4; still one SQLite file). The merge rules, keyed by target
(`overlayLaw`):

- Absence never overwrites: an empty stub never clears stored
  records; a record wins only against the same merge key.
- Window aggregates (`perf-summary`, `wash-sales`, …) are one WHOLE
  fragment per account, replaced wholesale by a newer session's own
  fragment; they are never re-merged record by record. Split aggregates
  (`trades`, `flow-timing`, `roll-yield`) carry per-account blocks in an
  `accounts[]` list on spanning sessions: the stamp space keeps the
  whole fragment and each member space the session names receives its
  own block verbatim (`splitFragment`, hash token `split-accounts-v1`).
- A Flex pull never replaces an activity upload's whole fragment;
  it may only seed an empty space or refresh its own kind's fragment
  (newest flex wins) — the check `flex-seed-v1` enforces; split member
  blocks ride the same guard.
- Records flow across spaces only by their own `account` key: a
  consolidated bundle's keyed records feed each member's space; unkeyed
  records stay in the session's own space.
- Import order is the clock: a stored row yields only to a higher
  `source_job`.
- Deleting a job restores older rows: `DeleteJob` recomputes every touched space from
  the older contributing jobs.

Merged records are stored as the raw JSON text sliced from the
contributing report (exact decimals intact); `OverlayReport` re-emits
each list in period order, re-wraps the fragment's scalar companions, and
names the contributing job/window per target (`sources`).

The account report ships in two variants (`store/rows.go` `rowsLaw`
names the heavy list targets): `LightOverlayReport` — the `/report`
DEFAULT — answers each heavy list as `[]` plus a `"rows_count"` sibling
(and, for `holdings`, the newest stripped record's `as_of` as a scalar,
which the card title reads); `OverlayReport` (`?full=1`) ships the
complete lists. The strip is READ-PATH only: the overlay table keeps
every row, and the paged `…/rows/{target}` and `…/instruments` endpoints
read the table, never the fragment. Non-heavy fragments are byte-identical
between variants (`TestLightOverlayReport`). The Instruments tab no
longer requests the full report: `store/instruments.go` builds its roster
server-side from the stored fragments with the same window and class rules
as the old client vocabulary, copying numeric literals raw and paging the
result.

### Rebuild paths

`reports` and `series` are caches over `files.blob`:

- `BackfillLibrary` re-parses done jobs when `sk_version` differs from
  the linked lib, OR the job's `series_law` stamp differs from the current
  snapshot-law hash (a rebuild migration or a series-law edit cleared it),
  OR a portfolio job's series rows sit outside its
  recorded account (the consolidated setting moved spaces). At the top of
  `StartBackfill`, `syncSeriesLaw` compares the `series_law` settings
  row to a content hash of the snapshot rules (`seriesLawHash()` in
  `store/series.go`) and on mismatch empties `series`, clears every job's
  stamp and writes the current hash —
  the wiped jobs then match the stamp staleness clause, so the very
  same walk refills the cache; the symbol-dim `holdings`/`weights` feeds inherit the
  open per-record session-space gap, see dev-database.md
  "Known gap"). A failed re-parse logs
  and retries next start. `serve` runs the same list through
  `StartBackfill`: a goroutine walks the stale jobs after boot, counters
  ride `GET /api/backfill` (`{running,total,done,failed,version,run}`; `run`
  is the boot run id), and
  the colophon shows a progress strip; each job's swap is one tx commit, so
  readers see the old report until it succeeds. Coexistence with the
  migration sequence: `user_version` DDL completes inside `store.Open`, and
  a batch that changes a cache's SHAPE rebuilds the cache and must leave
  its jobs matching `staleSQL` (`store/backfill.go`) so the async run
  converges them. A restart
  mid-run just re-lists from the database. A swap that fails after the job stopped
  being stale counts as done, not failed.
- `ReconcileConsolidated` (on `POST /api/settings`) re-parses
  entity-namespace PA jobs whose recorded account diverges from
  the new `consolidated` setting, so rows follow it without a restart.
- Both share `reparse(id)`: stored blobs → `parse.Run` → delete + rewrite
  `reports`/`series` → `applyMeta` → `snapshots` → `remergeJob` → `rebuildFills`
  (the overlay and fills snapshot swap in the same tx — a reader never sees
  one library generation's overlay under the other's reports), in one tx.
- `fills` is also re-lifted in the `Import` and `DeleteJob` transactions;
  `ensureFills` at `StartBackfill` rebuilds it from stored `reports` when
  `fills_meta` is missing or its law hash / done-job signature moved.
- The overlay never needs the parse path: the rule table is versioned by
  content hash (`lawHash()`), so a rule edit re-writes the version at boot
  and `BackfillOverlay` wipes and replays from `reports` in
  milliseconds.

## History lab engine (`lab/`)

The what-if engine is a pure Go package over the consolidated `fills`
snapshot (`store/fills.go`) and the nav cache (`store.NavPoints`); it
never parses statements or touches prices. `AGENTS.md` rule 3:
statement parsing stays statementkit-only, `lab/` computes trade
counterfactuals and metrics from statementkit-extracted `trades` records,
money arithmetic is exact-decimal `lab.Dec` (big.Int scaled 1e9, never
float), and the baseline realized total reconciles to statementkit's
`realized_pnl.total` (the server test gate).

```
POST /api/accounts/{id}/lab/query  (scope + capital + rf + rules)
          │
          ▼
store.Fills(account, from, to) ──► map FillRow -> lab.Fill (exact literals)
store.NavPoints(account, before) ─► lab.NavPoint (closing_nav literal)
          │
          ▼
Query.Validate ─ strict JSON decode: scope/rules caps, dates, op + cond
          │
          ▼
FilterFills(from,to,instrument,asset_class) ─► Build: FIFO episodes
          │                                      (entry/exit fills, clocks,
          │                                       printed realized, coverage)
          ├──► BuildReport(baseline)  ── summary, equity/drawdown, monthly/
          │                              annual, per-trade bins, by-dimension,
          │                              NYSE trading days, ratio text
          ├──► apply rules in listed order over the episode list
          │      (drop_episode / scale / flip, then stateful sequence ops)
          └──► BuildReport(counterfactual) ─► Delta = cf − baseline,
                                               Affected (dropped/changed),
                                               Coverage counters, Basis lines
```

Package map: `dec.go` exact decimals + ratio text; `fill.go` snapshot row
parsing and presence flags; `ledger.go` FillRef/Episode/Coverage,
FilterFills and FIFO Build; `calendar.go` NYSE rule calendar (holidays +
unscheduled closures); `metrics.go` report metrics and equity curve;
`query.go` strict scope/query decode; `rules.go` condition/rule decode and
sequence rules; `answer.go` Answer envelope, Delta, Affected and Evaluate;
`sweeps.go` leave-one-out sweep rows, fragility and dimension counts.

**Capital-basis resolution** (`ResolveCapital`): an explicit query
`capital` literal wins (`source:"capital"`); else the newest statement
`nav-series` closing NAV at or before the window start (`source:"nav"`,
`as_of` date; for `all`, one point per member is summed in exact Dec —
pass-through, never summed across dates); else `source:"none"` and ratio
metrics are null. The basis lines spell out the source, the 252
annualization, NYSE trading-day runtime denominator and the
realized-PnL basis.

**Episode-only rule law**: scenarios act on whole closed episodes only —
no fill is removed, no entry/exit time is shifted, no position is
flattened, nothing is re-matched, and no outside price exists. Rule ops
are `drop_episode`/`scale`/`flip` plus sequence ops
`max_entries_per_day`, `stop_after_losses` (day|book), `daily_loss_limit`
and `cooldown_after_loss`; every op is strict-decoded (rules ≤32,
conditions ≤16, strings ≤64) and unknown ops/fields are rejected. When a
rule depends on a field absent across the scope (e.g. `order_type` on a
CSV-only book), the answer is `answerable:false, missing:["order_type"]`
— never a zero-delta answer. Sequence rules replay episodes in
`entry_ts` order over the current kept list, counting only kept printed
realized in their day/book state; dropped episodes count in `affected`
and `coverage.sequence_dropped`. The counterfactual is always built by
the same `BuildReport` path, so `baseline.realized + delta.realized ==
counterfactual.realized` exactly. `Sweep` runs leave-one-out drop
scenarios per dimension value (≥ `min_n` trades, missing dims flagged
`missing:true`) and `Fragility` reports top-1/5/10 signed/absolute
realized shares plus leave-top-out deltas.

## API surface

All bodies JSON; errors are `{"err": msg}`. Routes registered in
`server/server.go`, `server/series.go`, `server/rows.go`,
`server/instruments.go`, `server/flex.go`, `server/lab.go`.

| Route | Store call | Notes |
|---|---|---|
| `GET /api/accounts` | `Accounts()` | only meta-proven ids |
| `GET /api/coverage` | `Coverage()` | `{files, accounts, through}` |
| `GET /api/backfill` | `Backfill()` | re-parse progress `{running,total,done,failed,version,run}` |
| `GET /api/jobs` | `Jobs("")` | newest first; Format/Accounts/Source derived |
| `GET /api/accounts/{id}/jobs` | `Jobs(id)` | |
| `GET /api/accounts/{id}/report` | `LightOverlayReport` / `OverlayReport` | merged fragments `{targets, sources}`; fragments share the `/api/jobs/{id}/view` shape; default LIGHT (`rowsLaw` lists empty + `rows_count`), `?full=1` complete; `?targets=a,b` keeps only named targets |
| `GET /api/accounts/{id}/rows/{target}` | `Rows` | one paged window of a heavy list: collect → period window → text filter → sort → slice; reply `{<list>, total, matched}` with rows as raw stored bytes; params `q,sort,dir,from,to,offset,limit` (limit ≤250; `q` is whitespace terms — bare words AND as folded substrings across non-masked fields, `col:"value"` terms exact-folded equal a stored path's displayed cell text (same col OR, cols AND, `(blank)` = missing/null/empty; masked account/members paths never match); sort on one column, ties keep document order) |
| `GET /api/accounts/{id}/rows/{target}/values` | `RowValues` | distinct displayed cell texts with counts of one heavy-list column over the window: reply `{values:[{v,n}], distinct}` (top 300 by count then name; `q` filters values by folded substring); params `col,from,to,q`; `col` is a stored path, masked ⇒ 400, unknown target ⇒ 404 |
| `GET /api/accounts/{id}/instruments` | `Instruments` | server-built Instruments roster page: `{rows, total, matched, counts, all_total, as_of}`; params `q,sort,dir,from,to,offset,limit`; same window/filter/sort grammar as `/rows`; rows carry `symbol,description,instrument,sector,currency,is_open,market_value,unrealized_pnl` with raw numeric literals; `all_total` counts the unwindowed roster |
| `GET /api/accounts/{id}/instruments/values` | `InstrumentValues` | distinct displayed values of one roster column: reply `{values:[{v,n}], distinct}`, top 300; params `col,from,to,q` |
| `GET /api/jobs/{id}/rows/{target}` | `Rows` | same window over one job's stored report |
| `GET /api/jobs/{id}/instruments` | `Instruments` | same roster over one job's stored reports |
| `GET /api/jobs/{id}/instruments/values` | `InstrumentValues` | same filter-menu values over one job's stored reports |
| `POST /api/import` | `Import` per group | multipart `files[]` + `targets`/`tickers` (comma-joined) + `account` (`""`/`auto` = one job per detected account, `all` = one consolidated session); reply always `{"jobs":[…]}`; 422 if any job errored |
| `GET /api/jobs/{id}` | `Jobs`+`Files`+`Periods` | `{job, files, periods}` |
| `GET /api/jobs/{id}/report/{target}` | `Report` | stored bytes, verbatim |
| `GET /api/jobs/{id}/view` | `View` | `{target: report}` join (audit page) |
| `DELETE /api/jobs/{id}` | `DeleteJob` | recomputes touched overlay spaces; prunes unproven accounts |
| `GET /api/settings` | `Consolidated()` | `{"consolidated": …}` |
| `POST /api/settings` | `SetConsolidated` + `ReconcileConsolidated` | |
| `GET/POST /api/flex` `PATCH/DELETE /api/flex/{id}` | `ListFlex` `AddFlex` `UpdateFlex` `DeleteFlex` | token write-only; replies carry `token_hint` |
| `POST /api/flex/{id}/pull` | `QueueFlex` | flags `last_status='queued'`; the engine claims it next tick |
| `GET /api/series/{target}?account=` | `Series` | one space per reply; `rec` ships as an escaped JSON string |
| `POST /api/accounts/{id}/lab/query` | `Fills`+`NavPoints` → `lab.Evaluate` | strict query decode; account space `<member>\|all\|unknown`; answer envelope with exact money literals, ratio text, snapshot coverage; 400/404/405 JSON `{"err"}` errors |
| `GET /api/accounts/{id}/lab/facets?from=&to=` | `Fills`+`NavPoints` → `lab.Build`/`DimCounts`/`ResolveCapital` | date range, instruments, asset classes, dimension value counts, field coverage known/total, default capital, ledger coverage |
| `GET /api/accounts/{id}/lab/sweeps?from=&to=&instrument=&asset_class=&min_n=` | `Fills`+`NavPoints` → `lab.Sweep` | leave-one-out sweep answer: rows, per-dimension missing flags, fragility, coverage |
| `GET /api/accounts/{id}/lab/episodes?from=&to=&instrument=&asset_class=&offset=&limit=` | `Fills` → `lab.Build` | paged baseline episode rows `{rows,total,matched}`; limit capped 250; exact literals |

Upload caps: 64 MiB per file (`maxImport`), 256 MiB unzipped per archive
(`maxUnzip`); zip members that aren't `.csv`/`.xml` (and macOS `._*` /
`__MACOSX/` junk) are skipped.

## Flex puller (`pull/`)

Per-config state machine driven by `Engine.Tick` every 5 minutes:

- `send` (hourly cadence, or when `last_status='queued'`):
  `SendRequest` → store `ref_code` + `ref_since` (survives restart).
  A same-ET-calendar-day success or a weekend skips the send
  (`alreadyPulled`) — IB re-serves the same template.
- `poll` (any tick with a live `ref_code`): `GetStatement`; marker
  present → stage to spool → `ingest`; code 1019 → `generating`; ref
  older than 1 h → `stuck` (only a Client Portal query re-save releases
  IB's dedupe lock).
- `ingest`: spent ref cleared; sha256 dedup vs the ledger (`skip_dup`);
  else `store.Import(…, "all")`; on `done` the spool copy dies and the
  ledger row records `sha256` + `job_id`.
- Pacing per token: ≥1 s between requests, ≤10 per rolling minute, one
  in-flight request at a time. Every IB failure answers HTTP 200 — the
  `<ErrorCode>` is the only verdict (`codeErr` maps 1011/1012/1013/1015/
  1017/1018 to user-facing advice).

Puller tests run against a fake `httptest` server with canned bodies and
a fixed clock (`e.now`), spool under `t.TempDir()`.

## Build & test

```sh
make native   # clone statementkit @ v0.8.0, cargo build the static lib, write env.sh
make test     # go vet + go test (sources native/env.sh first)
make build    # web: npm run build  →  go build -o bin/afterclose ./cmd/afterclose
```

Dev loop: `cd web && npm run dev2` — see dev-frontend-architecture.md.
Never plain `npm run dev` or bare `go run`.

Binding conventions live in `AGENTS.md` (rules 2–5); note only: spool
files are transient.
