# Surface: Summary — Trading calendar

Mode: Operate. Mounts in ReportGrid's summary tab as `<Panel title="Trading calendar" klass="span">`, between the Net-assets pair and the NAV/TWR/flows trio. Component: `web/src/lib/PnlCalendar.svelte`.

## Data grounding (statementkit, no invented figures)

- Daily heat: `return-series.return_pct` (dense, percent units) on real accounts; `nav-series` daily `period_pnl` where statements print it (consolidated account) — dollar figures print, heat still follows return (flow-safe).
- Monthly heat: `twr` monthly (`twr_stated` ?? `fallback`, fraction); NAV change from `opening_nav`/`closing_nav`; $ attribution overlay where present.
- Position marks: ± counts between consecutive `holdings` as-of snapshots (≥2 needed); shown only when they exist.
- Nothing computed is called P&L; NAV deltas read "change".
- Heat geometry uses a p75 robust scale (a garbage nav-chain TWR like −932987% clamps instead of flattening the view); printed figures stay verbatim, tooltip names the source.
- Upstream proposal (statementkit): dated per-day opens/closes array in `trades` (Fills hold the stamps).

## Craft decisions

- Three modes in one panel: month (default) / year / years; mode + anchor persist under `afterclose.cal`. The span picker is one carved `--inset` well holding a single raised selection tile (`--tile` recipe, hue-16% wash on `--raise`) that glides to the active slot (JS-measured, re-measured on resize/webfont swap; `prefers-reduced-motion` kills the glide); elevation is the selection state — unselected segments stay flat in the well. The well clips the tile's cast shadow (`overflow:hidden`; focus ring inverts to `outline-offset:-2px`); `:has(.ctl.on:active)` sinks the tile on press. Selection glide keeps insets even and casts clipped, with no spill between slots.
- Compact month grid: rows ~41px (day number, figure, 3px bar), 4px gutters; SAT/SUN tracks shrink to 0.55fr when no weekend session is in view (`--sat`/`--sun` vars), full width when a weekend carries data.
- Heat tints sit on the `--panel` tile face (no black-hole base); per-side, per-edition caps (dark 28/38, light 40/50) keep every figure ≥4.5:1.
- State rides the tint + bottom measure bar + sign glyph on neutral surfaces only (on heat faces the glyph stays ink).
- Zero sessions neutral (no green +0.00, no bar); weekend columns one step deeper; padding days carry faint adjacent-month numbers so the grid is a full rectangle.
- Legend: 6 swatches (3 per side, no neutral box — neutral is the tile face), swatch tints computed from the same caps as cells. Footers carry legend + period totals only; tooltips carry the full sourcing.
- Dual denomination everywhere (no invented figures): every covered cell carries $ + % where derivable. Dollar ladder — printed period P&L, else attribution sum, else NAV-chain change (day: close − previous close − that day's net flow, deposits positive). Chain dollars always read "change", never P&L (exact value in the tooltip). Printed statement dollars keep exact decimals; derived dollars are compact.
- Header nav: Month mode = ‹ + ONE month select (`Nov 2024`, options = covered range newest-first, grouped `Months · <yr>`) + ›; Year mode = ‹ + year select + ›; Years mode = label only (grid is the overview). Selects are raised tiles with the shared masked chevron (`.cpick .pw::after`); range-bounded (list starts at coverage max, stops at min — boundary years show only in-range months), jumps past an edge re-anchor to the nearest end.
- Independence: the calendar reads the FULL account series (unwindowed /api/series), never the top-right period pick. It ties to the account rail only: year options and coverage re-anchor per account, and coverage differs per space (the consolidated 'all' can be shallower than a member account).
- Compact money (`kmoney` in fmt.js) for derived dollar figures: K/M/B, one decimal below 10 of the unit, integer beyond, bare dollars <1K ("−35K", "+1M", "+72"). Printed statement figures are never compacted. Footer totals keep full decimals. `signOf()` prints a value that rounds to zero neutral — no ghost −0.00.
- Light-edition heat: light `--ok/--bad` are dark text inks, so tinting with them muddy; the calendar instead sets a light-only `HEAT` hue inline (`#0A9E76` gains / `#E5443C` losses, vivid siblings) and a scoped CSS lift (+35% tint share) on heat faces. Caps stay 40/50. Small coloured markers and the secondary `.sub` figure keep readable dark ink over the vivid face. Dark edition unchanged (28/38, own inks). Legend follows HEAT automatically (same caps + lift).
- Same-row pairs: Month and Year modes put dollar and percent on ONE line, dollar first — day cell `−34K −3.24%` (dollar leads at row size, percent a smaller `.sub` riding the same baseline, `.sub.lead` when percent is the only figure), tiles `+300K +34.61%`. Tile dollar = dlr ?? chg, percent = stated return; flows-only months keep the small `flows` line. Tabular numerics keep the pair's widths steady. The Years grid keeps its stacked %/$ cells — columns too narrow for a row. Day cells ~15px and tiles ~22px shorter per row as a result.
- Footer: dollar total + `· Return x%` when printed dollars exist; else `Month change $ (chain) · Return x%`; percent-only falls to `Month Return x%`.
- Month mode adds the WEEK roll-up column only when dollar days exist. Year mode: return + $ sub + one-bar-per-day strip. Years grid: one shared scale, gaps for uncovered months (never zero-looking), right-aligned Year change column.
- Outliers/oddities (a nav-chain −932987%) display as posted; heat clamps; tooltip appends `source`.
