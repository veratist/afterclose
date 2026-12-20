# Afterclose

Turn Interactive Brokers activity-statement CSVs into readable account
reports. Parsing is done entirely by
[statementkit](https://github.com/grossrisk/statementkit) (Rust core, C
ABI) through its Go binding; Afterclose stores the standardized reports in
one SQLite file and serves a web UI over them.

Not affiliated with or endorsed by Interactive Brokers LLC.

## Requirements

- Rust (builds the pinned statementkit static library)
- Go 1.22+, Node 20+, `air` (`go install github.com/air-verse/air@latest`)

## Quickstart

```sh
make native      # builds statementkit's static lib into native/
make test        # go vet + tests (CGO env comes from native/env.sh)
cd web && npm install && npm run dev2   # dev UI+API, Vite :8171, API :8172
make build       # single binary in bin/, frontend embedded
```

## Usage

- `bin/afterclose serve` opens the UI + API at `127.0.0.1:8172`
  (override with `AFTERCLOSE_BIND`); data lives in `./data/`.
- Upload IBKR activity statement CSVs from the web UI; every import runs
  one statementkit session and the report pages read the stored results.
- Import PortfolioAnalyst CSVs for full-history timeseries charts; Flex
  XML keeps activity current.

## Privacy

Parsing is local and offline: statementkit opens no files and makes no
network calls; your statements never leave your machine.
