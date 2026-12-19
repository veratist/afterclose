# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Individual investors who hold a brokerage account — Interactive Brokers
today — and want reports their official statements do not provide:
portfolio, trading activity, performance metrics, PnL. They open the app
daily and want a quick, plain answer to where the losses went and where
the profit came from.

## Product Purpose

Turn IBKR activity-statement CSVs into readable account reports —
Summary, Holdings, Performance, Income & cash, Costs & financing, Tax,
Trading. Success means the app earns daily use: the attribution question
is answered in seconds, clearly, and the reports are beautiful enough
that users want to screenshot and share them with others.

## Positioning

Analysis depth over the statement files the user already has, delivered
locally: nothing is uploaded, the whole product runs as one binary on
one SQLite file. The axis is depth plus elegance — the reporting IBKR's
official statements don't do, presented concisely. Local privacy is a
selling point, not a headline: state it plainly, never emphasize it.

## Operating Context

Daily-ritual use on a desktop browser. Drop IBKR CSVs on the Data tab;
each import is one statementkit parsing session; report tabs read the
latest import per account. PortfolioAnalyst CSVs feed the full-history
timeseries charts; Flex XML keeps activity current. Account and period
picks persist across tab navigation. Users screenshot report views to
share.

## Capabilities and Constraints

- All statement parsing goes through statementkit (public Go binding);
  Afterclose never reimplements parsing or statement math. A missing
  parse capability is specced as a document for upstream statementkit,
  not hacked locally.
- Work outside statements is in Afterclose's own scope: external
  reference data (e.g. FRED series for benchmark charts and performance
  math) may be fetched and computed here.
- Report JSON keeps exact decimals; numbers on a path that reaches a
  displayed value never round-trip through floats.
- Single SQLite file is the source database; reports are a rebuildable
  cache. `make build` embeds the frontend into a single binary.
- The frontend matches pinned design-spec mockups the owner keeps
  outside this repo (never committed); depart from a mockup only when
  the new idea is clearly better, not merely different.
- IBKR only today; multi-broker support is not promised. No pricing or
  hosted service exists.

## Brand Commitments

- Name: Afterclose. SVG wordmark (web/src/lib/logo.svg) rides the theme
  ink; favicon.svg on every page.
- Self-hosted webfonts, no CDN dependency: IBM Plex Sans, Barlow Semi
  Condensed (OFL; licenses in web/static/fonts/LICENSE.md).
- Voice: clear, elegant, concise; flat and factual copy.
- Legal line stays: not affiliated with or endorsed by Interactive
  Brokers LLC.

## Evidence on Hand

- Working app: import/upload flow, jobs list, report tabs over all
  stored targets, analysis settings (risk-free rate, tail confidence and
  horizon, ticker filter, account mode), resizable rail, theme and
  text-scale toggles.
- Sanitized IBKR CSV fixtures under testdata/ for drills.
- The owner's real statements exist on their machine and are never in
  this repo or any UI fixture.
- No testimonials, customer logos, benchmarks, press, or pricing exist;
  future work must not fabricate any.

## Product Principles

1. Answer the attribution question first: where profit came from, where
   losses went.
2. Clear, elegant, concise beats exhaustive.
3. A report is done when it is worth screenshotting.
4. Parsing is statementkit's job; Afterclose owns storage, external
   reference data, analysis, and presentation.
5. Design-spec mockups are the bar; deviation requires a clearly better
   idea.

## Accessibility & Inclusion

No formal standard required. Ships light/dark/system themes and a
standard/large text scale; all UI must hold up in both themes and both
scales. Fully offline operation (self-hosted fonts, local parse) keeps
the app usable with no network.
