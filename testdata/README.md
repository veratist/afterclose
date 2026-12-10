# testdata

Sanitized fixtures drafted by `scripts/sanitize.py`, plus synthetic
PortfolioAnalyst exports copied byte-identical from the pinned statementkit
library (`tests/fixtures/`):

- `pa_meta_m1.csv` — meta-only PortfolioAnalyst export (tag `v0.5.0`).
- `pa_full_m1.csv` — full monthly PortfolioAnalyst export (tag `v0.5.0`).
- `pa_daily_m1.csv` — daily-cadence PortfolioAnalyst export (tag `v0.6.0`).

Synthetic by construction: no real account data has ever touched these
files.
