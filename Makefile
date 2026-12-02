# Native build notes:
# - `make native` clones statementkit at the pinned tag, builds the static
#   lib, and writes native/env.sh (CGO_LDFLAGS) that every go step sources.
# - env.sh is dual-syntax: shell `. native/env.sh` (used by air via
#   web/package.json's dev:go) works as-is.

GO ?= go
SK_TAG := v0.3.2
ENV := . native/env.sh &&

native: native/statementkit/target/release/libstatementkit_c.a
	@printf 'export CGO_LDFLAGS="-L$(CURDIR)/native/statementkit/target/release"\n' > native/env.sh

native/statementkit:
	mkdir -p native
	git clone --depth 1 --branch $(SK_TAG) \
	  https://github.com/heshiming/statementkit native/statementkit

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
	$(ENV) $(GO) build -o bin/tapehouse ./cmd/tapehouse

.PHONY: native test vet dev2 build
