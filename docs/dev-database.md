# Dev database

One SQLite file is the single durable store. Production default
`data/afterclose.db`; the `npm run dev2` loop uses `data-dev/afterclose.db`
(override with `AFTERCLOSE_DATA_DIR`). Opened WAL with `busy_timeout=5000`
and `synchronous=NORMAL` (`store.Open`). The DDL lives in `store/store.go`
(`migrations`); batch *i* lands `PRAGMA user_version = i+1` and replays as
a no-op on an upgraded database (current version: 9). `reports` and
`series` are rebuildable caches: `Store.StartBackfill()` re-parses the
stored `files.blob` whenever a job's `sk_version` differs from the linked
statementkit or its `series_law` stamp differs from the current series-law
hash — at serve start this runs
in the background (each job swaps atomically on success; progress via
`GET /api/backfill`). `overlay` is a cache of a cache — rebuilt from
`reports` without any parsing. `fills`/`fills_meta` are the consolidated
what-if snapshot — rebuilt from `reports.trades` in every transaction that
changes done jobs, and healed at backfill start when its law hash or input
signature moved (also no parsing).

Every artifact format — activity-statement CSV, Flex XML, PortfolioAnalyst
CSV — lands in the SAME twelve tables. The format appears only inside the
`jobs.meta` JSON (`files[].format`) and decides which report targets
statementkit produces; nothing keys a table, column, or file layout to a
format.

All example rows in this file are synthetic mock data shaped like the
sanitized fixtures under `testdata/` — never real account content.

## The twelve tables

| Table | Role | Durable? |
|---|---|---|
| `jobs` | one import = one statementkit session | yes |
| `files` | the raw uploaded/pulled bytes | yes |
| `reports` | one verbatim JSON per target | cache (re-parse from `files.blob`) |
| `series` | dated records lifted out of chartable targets | cache (same) |
| `overlay` | one merged record per (account, target, merge key) | cache (replay from `reports`, no parsing) |
| `overlay_jobs` | which done jobs the overlay already holds | cache marker |
| `fills` | consolidated what-if fill rows from `trades` reports | cache (re-lift from `reports`, no parsing) |
| `fills_meta` | fills law hash, input signature and build counters | cache marker |
| `accounts` | ids a successful parse proved | derived (pruned on delete) |
| `settings` | single-value knobs (`consolidated`, `overlay_law`, `series_law`) | yes |
| `flex_configs` | Flex Web Service report setups | yes |
| `flex_pulls` | pull ledger + sha dedup | yes (ring of 500 per setup) |

```
upload / flex pull
        │
        ▼
jobs ──┬── files   (raw bytes, one row per artifact)
       ├── reports (one verbatim JSON per statementkit target)
       ├── series  (dated rows lifted from chartable targets)
       ├── fills   (consolidated fill snapshot from trades records;
       │            fills_meta stamps law, input signature, counters)
       └── accounts (ids the parse proved, registered once)
              │
              ▼
reports ── overlay (per-account merge of the stored fragments;
                    overlay_jobs marks applied jobs)

settings (consolidated account, overlay and series rule versions)
flex_configs ── flex_pulls (pull ledger, sha256 dedup → job_id)
```

The mock rows below tell one story: job 1 = monthly activity CSV upload
for `U63921102`, job 2 = PortfolioAnalyst backfill, job 3 = an automatic
Flex pull.

## accounts

```sql
CREATE TABLE accounts(
  id TEXT PRIMARY KEY, first_seen TEXT);
```

Ids proven by a successful parse (`jobs.meta` accounts), never by a guess.
`unknown`/`all` are never stored. Account tokens from report meta pass an
id-shaped filter (`idRe`) before registration or display — a
PortfolioAnalyst accounts union harvests numeric table values and
benchmark labels alike, and only letter-initial tokens are accounts.
Dropdown truth is derived, not accumulated: `Accounts()` lists only rows
some done job's meta still names (`metaProves`), so a deleted job cannot
leave a phantom entry.

| id | first_seen | proven by |
|---|---|---|
| U63921102 | 2026-12-08T05:00:00Z | job 1 meta (activity CSV) |
| U88611452 | 2026-12-10T06:02:11Z | job 3 meta (Flex pull union) |

## jobs

```sql
CREATE TABLE jobs(
  id INTEGER PRIMARY KEY, account_id TEXT, created_at TEXT,
  targets TEXT, tickers TEXT, status TEXT, err TEXT,
  meta TEXT NOT NULL DEFAULT '', sk_version TEXT NOT NULL DEFAULT '',
  series_law TEXT NOT NULL DEFAULT '');
```

One import job = one statementkit session over its files. `status` is
`pending | done | error`. `targets` / `tickers` are JSON arrays of the
requested analysis knobs (`name?k=v&k2=v2` syntax). `account_id` is the
job's recorded account: the account selected at import, else filename/content
detection, else `unknown`; a session whose meta proves exactly one account
re-labels an `unknown` job, and an entity-scoped PortfolioAnalyst session
takes the configured consolidated account (see `settings`). `sk_version`
pins the parser that produced the reports; a mismatch is what triggers
re-parse backfill. `series_law` pins the snapshot-law hash the job's
series rows were built under (even when the job has no dated rows).

| id | account_id | created_at | targets | tickers | status | err | sk_version |
|---|---|---|---|---|---|---|---|
| 1 | U63921102 | 2026-12-08T05:00:00Z | ["nav-series","twr",…] | [] | done | | 0.7.0 |
| 2 | all | 2026-12-09T09:30:00Z | ["nav-series","twr",…] | [] | done | | 0.7.0 |
| 3 | all | 2026-12-10T06:02:11Z | ["nav-series","twr",…] | [] | done | | 0.7.0 |

`meta` is the parse's `Meta` JSON verbatim — the only place format lives:

```json
{"files":[{"index":0,"format":"ibkr-stmt-csv","accounts":["U63921102"],
  "from":"2022-07-01","to":"2022-07-31"}],
 "accounts":["U63921102"]}
```

`format` is `ibkr-stmt-csv | ibkr-flex-xml | ibkr-portfolio-csv`. UI
conveniences derive from meta, never from extra columns: a job's display
format is `portfolio | xml | csv` (`metaFormat`), its account list is the
filtered union, and its source is `flex` iff a `flex_pulls` row names it.

## files

```sql
CREATE TABLE files(
  id INTEGER PRIMARY KEY, job_id INTEGER, name TEXT, sha256 TEXT,
  bytes INTEGER, kind TEXT, period_start TEXT, period_end TEXT, blob BLOB);
```

The uploaded/pulled bytes, kept so the DB alone can rebuild every report.
`name` is the basename (directory parts are dropped). `kind` and the
period columns come from IBKR's filename convention
(`periodFromName`: `U63921102_202207_202207.csv` → `monthly 2022-07-01`;
two yyyymmdd → `annual`/`range`; one → `daily`; none → `unknown`) and
feed the coverage colophon. PortfolioAnalyst filenames carry no period tokens,
so `seedFilePeriods` fills periodless PA files' period columns from the
session window in meta. Flex pulls are stored here too, after the puller's dedup.

| id | job_id | name | sha256 | bytes | kind | period_start | period_end | blob |
|---|---|---|---|---|---|---|---|---|
| 1 | 1 | U63921102_202207_202207.csv | `9b41…` (64 hex) | 248113 | monthly | 2022-07-01 | 2022-07-31 | ⟨raw CSV⟩ |
| 2 | 2 | pa_full_m1.csv | `e07c…` | 1204882 | range | 2023-01-01 | 2023-12-31 | ⟨raw CSV⟩ |
| 3 | 3 | flex_20261210-060039.xml | `3f2a…c1` | 4550210 | unknown | | | ⟨raw XML⟩ |

## reports

```sql
CREATE TABLE reports(
  job_id INTEGER, target TEXT, report TEXT,
  PRIMARY KEY (job_id, target));
```

One row per target the session produced, `report` holding statementkit's
output byte-verbatim — no rounding, no key rewriting. Served as-is by
`GET /api/jobs/{id}/report/{target}` and joined by
`GET /api/jobs/{id}/view`. A target that the format does not produce
simply has no row; a v0.5+ session also ships empty-`records` stubs,
which are stored as-is.

| job_id | target | report (truncated) |
|---|---|---|
| 1 | nav-series | `{"records":[{"account":"U63921102","period_from":"2022-07-01",…` |
| 1 | twr | `{"records":[{"period_from":"2022-07-01","twr_stated":null,…` |
| 1 | dividends | `{"notes":["…"],"symbols":[…` |
| 2 | return-series | `{"frequency":"monthly","records":[{"period_from":"2023-01-01",…` |
| 2 | perf-summary | `{"frequency":"irregular","records":[…` |
| 3 | nav-series | `{"records":[{"account":"U63921102",…` |

## series

```sql
CREATE TABLE series(
  job_id INTEGER, account TEXT, target TEXT, frequency TEXT, dim TEXT,
  period_from TEXT, period_to TEXT, as_of TEXT NOT NULL DEFAULT '', rec TEXT,
  PRIMARY KEY (job_id, account, target, frequency, dim, period_from));
CREATE INDEX series_lookup ON series(account, target);
```

The chart store: dated records lifted out of the chartable targets at
import time, inside the same transaction. The mapping (target → array
key, period keys, frequency source, dim key) is `seriesTargets` in
`store/series.go`; twelve targets are snapshotted — six legacy
(`nav-series`, `twr`, `attribution`, `idle-cash`, `income`,
`subset-calendar`), four portfolio-analysis
(`return-series`, `growth-series`, `allocation-series`, `perf-summary`),
and two symbol-dim (`holdings`, plus `weights` from its nested
`snapshots[].symbols`, lifted by `snapshotWeights` because the row lives
one level deeper than the array walk). The two symbol feeds carry the
fixed frequency `asof` (the literal, distinct from the empty `as_of`
column below) and `dim` = the record's symbol.

- `frequency` is the record's own `frequency` field (`rec` mode), the
  report-level one (`top` mode, what the portfolio targets use), or the
  fixed one the array implies (`monthly` for `idle-cash.months`, `annual`
  for `income.account_years`, `weekly` for `subset-calendar.weeks`,
  `asof` for the symbol feeds, whose `period_from` is the record's own
  `as_of`/`date`).
- `dim` splits same-period siblings (`allocation-series` carries an
  `asset_class` and an `instrument` row per month).
- Routing: a record carrying an `account` id different from
  the job's space (any spanning session — consolidated Flex pulls) is
  stored under its OWN account; where `dim` is otherwise empty the job's
  space also keeps an ATTRIBUTED copy with `dim` = that member id, so a
  consolidated read shows member rows per account instead of last-wins.
  With `dim` taken (`holdings`, `weights`, `allocation-series`) the
  member's own-space row is the only copy.
- `as_of` is reserved — migrations added it, the snapshotter never fills
  it (always `''`).
- `rec` is the record's RAW bytes sliced from the report text
  (`json.Decoder.InputOffset`), shipped to the browser as a JSON *string*.
  Clients regex the literal out for labels and float it only for
  geometry — decimals never round-trip.
- Records whose period key is empty or the literal `????` (statementkit's
  unparseable-date marker) are skipped, not stored.

| job_id | account | target | frequency | dim | period_from | period_to | rec (truncated) |
|---|---|---|---|---|---|---|---|
| 1 | U63921102 | nav-series | monthly | | 2022-07-01 | 2022-07-31 | `{"account":"U63921102","period_from":"2022-07-01",…,"closing_nav":1105000.25,…}` |
| 1 | U63921102 | twr | monthly | | 2022-07-01 | 2022-07-31 | `{"period_from":"2022-07-01",…,"twr_stated":null,"fallback":0.0102,…}` |
| 2 | all | return-series | monthly | | 2023-01-01 | 2023-01-31 | `{"period_from":"2023-01-01","return_pct":2.1}` |
| 2 | all | allocation-series | monthly | asset_class | 2023-01-01 | 2023-01-31 | `{"class":"asset_class","stocks":58.3,…}` |
| 2 | all | allocation-series | monthly | instrument | 2023-01-01 | 2023-01-31 | `{"class":"instrument","AAPL":9.4,…}` |
| 2 | all | perf-summary | irregular | | 2023-01-30 | 2023-01-30 | `{"period_from":"2023-01-30",…}` |
| 3 | U63921102 | holdings | asof | ACME | 2026-03-31 | 2026-03-31 | `{"as_of":"2026-03-31","symbol":"ACME",…,"market_value":25000,…}` |
| 3 | U63921102 | weights | asof | EURX | 2024-01-03 | 2024-01-03 | `{"symbol":"EURX","category":"Stock","value_usd":5500,"weight":0.005581}` |

### Account space

`series.account` is the space a row answers questions *about*. A row is
written under the job's recorded account — an entity PortfolioAnalyst job is
recorded under the configured consolidated account, so its rows feed that
account's charts. Reads (`GET /api/series/{target}?account=`) use ONE
space per reply, never a mix: the account's own rows win, `all` is the
fallback only when the account has zero rows for that target, and
`account_used` names the space that answered. Per
`(frequency, dim, period_from)` a row from a Flex pull (present in
`flex_pulls`) beats an upload row outright — ChangeInNAV carries the
dollar P&L and opening NAV a PA point lacks, so a newer PA upload must
not drop them — and within one provenance class the newest `job_id`
wins (a SQL `NOT EXISTS` mirror of the overlay's flex-refresh rule).

Cards on a job's own page must refuse the fallback
(`$lib/series.js ownSeries()` — an activity-statement chart must not draw
the entity's portfolio rows); the account views may take it.

```console
$ curl 'http://127.0.0.1:8172/api/series/nav-series?account=U63921102'
{"account_used":"U63921102","points":[{"frequency":"monthly",
  "period_from":"2022-07-01","period_to":"2022-07-31",
  "rec":"{\"account\":\"U63921102\",\"period_from\":\"2022-07-01\",
   \"period_to\":\"2022-07-31\",\"frequency\":\"monthly\",
   \"opening_nav\":1000000.5,\"closing_nav\":1105000.25,…}"}]}
```

## overlay / overlay_jobs

```sql
CREATE TABLE overlay(
  account TEXT, target TEXT, mkey TEXT, pdate TEXT NOT NULL DEFAULT '',
  rec TEXT NOT NULL, source_job INTEGER NOT NULL,
  source TEXT NOT NULL DEFAULT '', applied_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (account, target, mkey));
CREATE TABLE overlay_jobs(job_id INTEGER PRIMARY KEY);
```

The account reports served by `GET /api/accounts/{id}/report`: one row
per (account space, target, merge key), `rec` the raw record text sliced
from the contributing job's `reports` row. A cache of a cache — replayed
from `reports` with text plus SQL, never through the parser;
`overlay_jobs` marks applied jobs so an up-to-date boot does no work.

- The merge rules are a table in `store/overlay.go` (`overlayLaw`), one entry per import
  target: `recordSet` targets merge one row per (account, frequency,
  dim?, period); `wholeFragment` targets (window aggregates — `perf-summary`,
  `wash-sales`, `basis-recon`, …) keep one whole fragment per account,
  never re-merged record by record; `splitFragment` targets (`trades`,
  `flow-timing`, `roll-yield`) are spanning-session aggregates that carry
  an `accounts[]` list of per-account blocks — the stamp space keeps the
  whole fragment and each member space named by a block gets that block
  verbatim, under the same guards. A whole/split fragment's `probe` keys
  mark content: any non-empty probe key passes; an empty stub never
  writes.
- A stored row is only replaced by a HIGHER `source_job` — import order
  is the clock. Absence never overwrites: an empty stub keeps older
  data; a Flex pull never replaces an activity job's whole fragment;
  another session's record enters an account's space only when its own
  `account` key names that account.
- `pdate` is the record's period key when it has one (the API re-emits
  each list in period order); a fragment's non-list fields ride one
  companion row under a reserved `'\x1escalars'` key.
- Rebuild paths (`overlay_law` hash wipe, merge-on-import, `DeleteJob`
  recompute, serve-start cleanup) and the light report's list strip:
  dev-backend-architecture.md, "Account overlay".

| account | target | mkey (parts joined by 0x1f) | source_job | rec (truncated) |
|---|---|---|---|---|
| U63921102 | nav-series | U63921102\|monthly\|2022-07-01 | 1 | `{"account":"U63921102","period_from":"2022-07-01",…,"closing_nav":1105000.25,…}` |
| U88611452 | attribution | U88611452\|monthly\|2023-01-01 | 3 | `{"account":"U88611452","period_from":"2023-01-01",…}` |
| U63921102 | trades | (whole: mkey `''`) | 1 | `{"fills":[…],"notes":[…],…}` |

## fills / fills_meta

```sql
CREATE TABLE fills(
  id INTEGER PRIMARY KEY,
  account TEXT NOT NULL, fill_key TEXT NOT NULL, src TEXT NOT NULL,
  job_id INTEGER NOT NULL, seq INTEGER NOT NULL,
  exec_ts TEXT NOT NULL, date TEXT NOT NULL, symbol TEXT NOT NULL,
  asset_category TEXT NOT NULL DEFAULT '',
  exchange TEXT NOT NULL DEFAULT '', currency TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL, forex INTEGER NOT NULL DEFAULT 0,
  side TEXT NOT NULL, qty TEXT NOT NULL,
  price TEXT NOT NULL DEFAULT '', close_price TEXT NOT NULL DEFAULT '',
  proceeds TEXT NOT NULL DEFAULT '', comm TEXT NOT NULL DEFAULT '',
  basis TEXT NOT NULL DEFAULT '', realized TEXT NOT NULL DEFAULT '',
  order_type TEXT NOT NULL DEFAULT '', multiplier TEXT NOT NULL DEFAULT '',
  trade_id TEXT NOT NULL DEFAULT '', exec_id TEXT NOT NULL DEFAULT '',
  order_id TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '',
  underlying TEXT NOT NULL DEFAULT '', code TEXT NOT NULL DEFAULT '',
  UNIQUE(account, fill_key, src, job_id, seq));
CREATE INDEX fills_acct_date ON fills(account, date);
CREATE TABLE fills_meta(
  id INTEGER PRIMARY KEY CHECK (id = 1),
  law TEXT NOT NULL, sig TEXT NOT NULL, built_at TEXT NOT NULL,
  raw_rows INTEGER NOT NULL, prekit_skipped INTEGER NOT NULL,
  dup_dropped INTEGER NOT NULL, cross_dropped INTEGER NOT NULL);
```

The consolidated what-if snapshot (`store/fills.go`): one row per lifted
statement fill, numeric fields kept as the report's exact JSON literal
text (`qty`, `price`, `close_price`, `proceeds`, `comm`, `basis`,
`realized`, `multiplier`; `''` = unprinted, never zero). Lifting reads only
the top-level `records[]` of every done job's `trades` report (never
`accounts[].records[]` — spanning sessions repeat fills there); each
record's own account token wins over the job's recorded account, and
`src='flex'` iff a `flex_pulls` row names the job (`upload` otherwise).
Rows missing a full `stamp` (<10 chars), `role`, or `fill_key` are skipped
(`prekit_skipped`); `raw_rows` counts all top-level records seen.

Consolidation laws (applied once at snapshot build, never per query):

- Per `(account, fill_key, src)` the newest `job_id` keeps ALL its rows
  for the key; older jobs' rows are dropped and counted `dup_dropped`.
  Keeping the whole family matters because the CSV `fill_key` can collide
  inside one statement (partial fills of one trade).
- Flex wins its dates: upload rows on an `(account, date)` covered by a
  kept Flex row are dropped and counted `cross_dropped`.
- `rebuildFills` wipes and re-lifts the snapshot inside the same `tx` as
  every job change (`Import`, `DeleteJob`, re-parse swap); `ensureFills`
  at backfill start rebuilds it when `fills_meta` is missing or its `law`
  hash / `sig` input signature (done jobs' id, `sk_version`, Flex flag)
  moved — a migrated DB or law edit heals from stored `reports`, no
  parse. `law` hashes the lift routing and both laws; `built_at` and the
  counters ride the singleton row.
- Reads: `Store.Fills(account, from, to)` returns rows in execution-clock
  order (`exec_ts, job_id, seq`); `all` is the union over meta-proven
  member accounts. `Store.NavPoints(account, before)` returns the newest
  `nav-series` closing NAV per read space at or before `before` with the
  series dedupe law (Flex beats upload, newest job wins) for default
  capital.

| id | account | fill_key | src | job_id | exec_ts | date | symbol | role | side | qty | price | realized | order_type |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | U63921102 | k-0001 | upload | 1 | 2022-07-05T09:30:00 | 2022-07-05 | ACME | entry | long | 10 | 100.5 | | |
| 2 | U63921102 | k-0002 | flex | 3 | 2022-07-05T10:15:00 | 2022-07-05 | ACME | exit | short | -10 | 101.25 | 7.5 | LMT |

| law | sig | built_at | raw_rows | prekit_skipped | dup_dropped | cross_dropped |
|---|---|---|---|---|---|---|
| `a1c…` | `9f2…` | 2026-12-10T06:02:11Z | 18 | 0 | 2 | 1 |

## settings

```sql
CREATE TABLE settings(
  key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');
```

Key/value for per-install decisions that cannot be hardcoded (real account ids
never live in tracked files). Three keys exist: `consolidated`, the
account that carries entity-namespace PortfolioAnalyst jobs — `POST
/api/settings` stores it and runs `store.ReconcileConsolidated`, which
re-labels and re-parses divergent entity PA jobs so their rows follow
without a restart (the UI is the Consolidated card on `/data`) —
`overlay_law`, a content hash of the merge-rule table (`lawHash()` in
`store/overlay.go`): any edit to `overlayLaw` changes the hash, so the
next boot wipes and replays the overlay automatically; and
`series_law`, the same trick for `store/series.go` (`seriesLawHash()`):
a sha256 over the `seriesTargets` rows plus a marker for the nested
weights walk. On mismatch (or absence, as in a pre-series DB)
the boot-time `syncSeriesLaw` empties `series`, clears every job's
`series_law` stamp and writes the current hash, and `staleSQL` then
re-lists every job whose stamp differs, so the backfill refills the table.
Wipe-and-refill,
never diff-and-migrate: `series` is a cache. Only code ever writes the
rule-version keys.

| key | value |
|---|---|
| consolidated | `` (unset → entity PA jobs record `all`) |
| overlay_law | `3a9f…` (sha256 of the rule table) |
| series_law | `71ed…` (sha256 of the snapshot law) |

## flex_configs / flex_pulls

```sql
CREATE TABLE flex_configs(
  id INTEGER PRIMARY KEY, token TEXT, query_id TEXT,
  enabled INTEGER DEFAULT 1, created_at TEXT, last_attempt_at TEXT,
  last_ok_at TEXT, last_status TEXT DEFAULT '', last_error TEXT DEFAULT '',
  ref_code TEXT DEFAULT '', ref_since TEXT DEFAULT '');
CREATE TABLE flex_pulls(
  id INTEGER PRIMARY KEY, config_id INTEGER, at TEXT, outcome TEXT,
  err TEXT, sha256 TEXT, job_id INTEGER);
CREATE INDEX flex_pulls_sha ON flex_pulls(config_id, sha256);
```

IB Flex Web Service credentials and the pull ledger. `token` is stored
plaintext (local single-user file) but never marshaled out — API replies
carry a `••••last4` hint only (`store/tokenHint` via the `FlexConfig`
view; the raw `FlexAuth` row is puller-only). `ref_code`/`ref_since`
carry the in-flight IB reference code so a restart resumes a pending
pull. A pull that produced bytes records `sha256` + the resulting
`job_id`; `flex_pulls_sha` + `FlexHasSHA` is the dedup that stops an
identical statement from importing twice. The ledger is a ring of the
last 500 rows per setup. The puller's spool copies under
`<data>/flex/<cfg>/` are transient — the DB row is the only durable copy.

`last_status` walks the state machine `'' → queued/sent → generating →
ok | err | stuck`; outcomes are `sent | ok | skip_dup | already |
stuck | fail`.

| id | token | query_id | enabled | created_at | last_attempt_at | last_ok_at | last_status | last_error | ref_code | ref_since |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | ⟨plaintext token⟩ | 123456 | 1 | 2026-12-07T05:55:00Z | 2026-12-10T06:00:12Z | 2026-12-10T06:02:11Z | ok | | | |

| id | config_id | at | outcome | err | sha256 | job_id |
|---|---|---|---|---|---|---|
| 41 | 1 | 2026-12-10T06:00:12Z | sent | | | 0 |
| 42 | 1 | 2026-12-10T06:02:11Z | ok | | 3f2a…c1 | 3 |
| 43 | 1 | 2026-12-10T07:00:04Z | skip_dup | | 3f2a…c1 | 0 |

## Indexes

| Index | Keys | Serves |
|---|---|---|
| `accounts` PK | `id` | dropdown, prune check |
| `jobs` PK | `id` | newest-first listing |
| `reports` PK | `(job_id, target)` | `/view` join, report GET |
| `series` PK | `(job_id, account, target, frequency, dim, period_from)` | snapshot upsert, newest-job-wins merge |
| `series_lookup` | `(account, target)` | `/api/series/{target}?account=` |
| `overlay` PK | `(account, target, mkey)` | `/api/accounts/{id}/report` assembly |
| `overlay_jobs` PK | `job_id` | applied-job marker (incremental backfill) |
| `fills` PK | `id` | row identity |
| `fills` UNIQUE | `(account, fill_key, src, job_id, seq)` | snapshot identity on rebuild |
| `fills_acct_date` | `(account, date)` | scoped `Store.Fills(account, from, to)` reads |
| `fills_meta` PK | `id` | singleton law/signature/counters row |
| `settings` PK | `key` | consolidated read at import time |
| `flex_pulls_sha` | `(config_id, sha256)` | pull dedup |

There are deliberately no foreign keys or cascades: `store.DeleteJob`
deletes the job's `files`, `reports`, and `series` rows in one pass,
recomputes the `overlay` spaces the job touched, rebuilds the `fills`
snapshot in the same transaction, and prunes `accounts` ids no remaining
done job's meta proves.

## Known gap

**Per-record keying inside a consolidated session (series only).** When
a Flex pull spans accounts, statementkit tags every dated record with its
own `account` key, but the series snapshotter writes records under the
*session's* space. Same-day records from many accounts then collide on
the series PK and `INSERT OR REPLACE` keeps one (last in array order).
The surviving row is one account's number sitting in the `all` space, and
the no-own-rows fallback can then draw it on any account's chart. The
symbol-dim `holdings`/`weights` feeds inherit this unchanged. The
report/overlay path already routes by the record's own key; routing the
legacy snapshots the same way (and defining `all` as a real sum) is the
open half.

## Worked example: one import, every table

Importing the repo fixture `testdata/pa_full_m1.csv` through
`POST /api/import` (synthetic values):

- `jobs` +1: `account_id='all'` (no consolidated account set),
  `status='done'`, `sk_version='0.7.4'`,
  `meta.files[0].format='ibkr-portfolio-csv'`.
- `files` +1: the CSV bytes + sha256; periodless PA name gets the meta
  session window (`kind='range'`).
- `reports` + one row per target the session produced (`nav-series`
  among them — an empty stub is still stored).
- `series` +N: `return-series`/`growth-series`/`perf-summary`/
  `allocation-series` rows, all under account `all`.
- `overlay` +N (same tx): the session's records merged into every
  account space it touches — `all` plus each id-shaped member its meta
  proves.
- `fills` rebuilt (same tx) from every done job's `trades` top-level
  records under the consolidation laws; `fills_meta` refreshes law,
  signature, `built_at` and counters.
- `accounts` +k: only id-shaped member tokens from the meta union.

A monthly activity CSV import for one account writes the same tables with
`account_id='U63921102'` and legacy targets under that account's own
space; a consolidated Flex pull writes the same tables with its session's
recorded account and per-account members in `meta`. The read paths — the account
overlay (`GET /api/accounts/{id}/report`), the job view
(`GET /api/jobs/{id}/view`), `/api/series`, the charts — are
format-blind.
