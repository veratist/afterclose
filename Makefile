# Native build notes:
# - `make native` clones statementkit at the pinned tag, builds the static
#   lib, and writes native/env.sh (CGO_LDFLAGS) that every go step sources.
# - env.sh is dual-syntax: shell `. native/env.sh` (used by air via
#   web/package.json's dev:go) works as-is.

GO ?= go
SK_TAG := v0.8.0
VERSION ?= 0.1.0
ENV := . native/env.sh &&

native: native/statementkit/target/release/libstatementkit_c.a
	@printf 'export CGO_LDFLAGS="-L$(CURDIR)/native/statementkit/target/release"\n' > native/env.sh
# Go's build cache does not track -L archives: without this stamp a rebuilt
# libstatementkit_c.a can relink from cache and the old lib survives.
	@printf 'package native\n\n// LibStamp keys the Go link cache to the libstatementkit_c.a hash.\nconst LibStamp = "%s"\n' \
	  "$$(sha256sum native/statementkit/target/release/libstatementkit_c.a | cut -c1-16)" > native/libstamp.go

native/statementkit:
	mkdir -p native
	git clone --depth 1 --branch $(SK_TAG) \
	  https://github.com/veratist/statementkit native/statementkit

native/statementkit/target/release/libstatementkit_c.a: native/statementkit
	cd native/statementkit && cargo build --release -p statementkit-c

test: native
	$(ENV) $(GO) vet ./...
	$(ENV) $(GO) test ./...

vet: native
	$(ENV) $(GO) vet ./...

dev2: native
	cd web && npm run dev2

build: native
	cd web && npm run build
	$(ENV) $(GO) build -ldflags "-X main.version=$(VERSION)" -o bin/afterclose ./cmd/afterclose

.PHONY: native test vet dev2 build
