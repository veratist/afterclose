# Afterclose

Turn Interactive Brokers activity-statement CSVs into readable account
reports. Parsing is done entirely by
[statementkit](https://github.com/veratist/statementkit) (Rust core, C
ABI) through its Go binding; Afterclose stores the standardized reports in
one SQLite file and serves a web UI over them.

Not affiliated with or endorsed by Interactive Brokers LLC.

## Requirements

- Rust (builds the pinned statementkit static library)
- Go 1.26+
- A C compiler (cgo links the statementkit static library)
- Node 20+ (frontend build and dev server)
- `air` for the dev loop (`go install github.com/air-verse/air@latest`)

Windows builds need a mingw C toolchain and the matching Rust target:
`x86_64-pc-windows-gnu` (amd64) or `aarch64-pc-windows-gnullvm` (arm64,
llvm-mingw); run `make native SK_TARGET=<rust-target>` before `make build`,
with `CC` set to the mingw compiler.

## Quickstart

```sh
make native      # builds statementkit's static lib into native/
make test        # go vet + tests (CGO env comes from native/env.sh)
make build       # single binary in bin/, frontend embedded

cd web && npm install
npm run dev2     # dev UI+API: Vite :8171, API :8172, data in data-dev/
```

`make build` stamps the app version (default `0.1.3`; override with
`make build VERSION=x.y.z`).

## Usage

- `bin/afterclose serve` opens the UI + API at `127.0.0.1:8172`
  (override with `AFTERCLOSE_BIND`); data lives in `./data/`
  (`AFTERCLOSE_DATA_DIR`). `npm run dev2` points the dev backend at
  `data-dev/`, keeping the `./data/` database untouched by the dev loop.
- `bin/afterclose version` prints the app version and the linked
  statementkit library version.
- `Settings` (`/settings`) holds the update controls: updates check once a
  day; automatic install-and-restart is on by default and can be turned off,
  leaving a manual "Update now" button; "Check now" forces a check.
- Upload IBKR activity statement CSVs from the web UI; every import runs
  one statementkit session and the report pages read the stored results.
- Import PortfolioAnalyst CSVs for full-history timeseries charts; Flex
  XML keeps activity current.

## Privacy

Parsing is local and offline: statementkit opens no files and makes no
network calls; your statements never leave your machine.
