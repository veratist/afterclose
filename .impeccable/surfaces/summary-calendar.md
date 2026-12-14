# Surface: Summary — Trading calendar

Mode: Operate. Mounts in ReportGrid's summary tab as `<Panel title="Trading calendar" klass="span">`, between the Net-assets pair and the NAV/TWR/flows trio. Component: `web/src/lib/PnlCalendar.svelte`.

## Data grounding (statementkit, no invented figures)

- Daily heat: `return-series.return_pct` (dense, percent units) on real accounts; `nav-series` daily `period_pnl` where statements print it (consolidated account) — dollar figures print, heat still follows return (flow-safe).
- Monthly heat: `twr` monthly (`twr_stated` ?? `fallback`, fraction); NAV change from `opening_nav`/`closing_nav`; $ attribution overlay where present.
- Position marks: ± counts between consecutive `holdings` as-of snapshots (≥2 needed); shown only when they exist.
- Nothing computed is called P&L; NAV deltas read "change".
- Heat geometry uses a p75 robust scale (a garbage nav-chain TWR like −932987% clamps instead of flattening the view); printed figures stay verbatim, tooltip names the source.
- Upstream proposal (not started): dated per-day opens/closes array in `trades` (Fills hold the stamps).

## Craft decisions (post-critique rounds)

- Three modes in one panel: month (default) / year / years; segmented control in a single raised well; mode + anchor persist under `tapehouse.cal`.
- Compact month grid: rows ~41px (day number, figure, 3px bar), 4px gutters; SAT/SUN tracks shrink to 0.55fr when no weekend session is in view (`--sat`/`--sun` vars), full width when a weekend carries data.
- Heat tints sit on the `--panel` tile face (no black-hole base); per-side, per-edition caps (dark 28/38, light 40/50) keep every figure ≥4.5:1 — verified by computed-pixel contrast probe (worst measured 4.8).
- State rides the tint + bottom measure bar + sign glyph on neutral surfaces only (on heat faces the glyph stays ink).
- Zero sessions neutral (no green +0.00, no bar); weekend columns one step deeper; padding days carry faint adjacent-month numbers so the grid is a full rectangle.
- Legend: 6 swatches (3 per side, no neutral box — neutral is the tile face), swatch tints computed from the same caps as cells; footer carries legend + one plain-voice data note per mode + period totals.
- Month mode adds the WEEK roll-up column only when dollar days exist. Year mode: return + NAV-change figures + one-bar-per-day strip. Years grid: one shared scale, gaps for uncovered months (never zero-looking), right-aligned Year change column.
- Outliers/oddities (May-2023 nav-chain −932987%) display as posted; heat clamps; tooltip appends `source`.
