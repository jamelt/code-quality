# code-quality: build, test and install the checker.
BIN ?= $(HOME)/.local/bin

.PHONY: build test vet tools java-tools rust-tools install doctor release self-check

build:
	go build -trimpath -o build/code-quality ./cmd/code-quality

test:
	go test ./...

vet:
	go vet ./...

# jscpd for repositories without one of their own, installed for your user
# where every code-quality binary looks (CODEQUALITY_TOOLS overrides).
TOOLS_DIR ?= $(if $(CODEQUALITY_TOOLS),$(CODEQUALITY_TOOLS),$(if $(XDG_DATA_HOME),$(XDG_DATA_HOME),$(HOME)/.local/share)/code-quality/tools)
tools:
	mkdir -p "$(TOOLS_DIR)"
	cp tools/package.json "$(TOOLS_DIR)/package.json"
	cd "$(TOOLS_DIR)" && npm install --no-audit --no-fund

install: build
	mkdir -p $(BIN)
	install -m 0755 build/code-quality $(BIN)/code-quality

# PMD for `code-quality java`, pinned and checksum-verified, in the same
# tools directory. Not part of install: it is about 135 MB.
java-tools:
	@scripts/install-pmd.sh

# Build code-quality's Rust parser, from this checkout with locked dependencies.
rust-tools:
	cd rust/helper && cargo build --locked --release --target-dir target
	mkdir -p "$(TOOLS_DIR)"
	install -m 0755 rust/helper/target/release/code-quality-rust-helper "$(TOOLS_DIR)/code-quality-rust-helper"

# Which optional tools each checker needs, found or missing. Installs nothing.
doctor:
	@scripts/doctor.sh

# Static binaries in dist/ for each platform, with SHA256SUMS.
PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64
release:
	rm -rf dist
	mkdir -p dist
	for p in $(PLATFORMS); do \
	  CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -ldflags='-s -w' \
	    -o dist/code-quality-$${p%/*}-$${p#*/} ./cmd/code-quality || exit 1; \
	done
	cd dist && shasum -a 256 code-quality-* > SHA256SUMS

# The checker on its own code, including the Python, Java and Rust helpers.
# Needs uv, a JDK 17+, make tools, make java-tools and make rust-tools.
self-check: build
	uv sync --project python/helper --quiet
	./build/code-quality --repo . --fail check
