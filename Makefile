# ── Office Space Node — Build & Distribution Makefile ────────────────────────
#
# Usage (from Git Bash or any make-compatible shell):
#   make              → build for current platform
#   make dist         → cross-compile all platforms → dist/
#   make package      → dist/ + ZIP archives → dist/archives/
#   make sign-license → build the license signing tool → dist/sign-license[.exe]
#   make all          → dist + package + sign-license
#   make clean        → remove dist/
#
# On Windows run these commands inside Git Bash, not PowerShell.
# For PowerShell, use build.ps1 instead.
# ─────────────────────────────────────────────────────────────────────────────

BINARY  := office-space-node
SIGNER  := sign-license
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")

LDFLAGS := -ldflags "-X main.Version=$(VERSION) -s -w"

DIST    := dist
ARCH    := dist/archives

.PHONY: all build dist package sign-license clean

# ── Default: build for current platform ──────────────────────────────────────
build:
	go build $(LDFLAGS) -o $(BINARY) .

# ── Cross-compile all platforms ───────────────────────────────────────────────
dist: $(DIST)/$(BINARY)-windows-amd64.exe \
      $(DIST)/$(BINARY)-linux-amd64 \
      $(DIST)/$(BINARY)-linux-arm64 \
      $(DIST)/$(BINARY)-darwin-amd64 \
      $(DIST)/$(BINARY)-darwin-arm64

$(DIST)/$(BINARY)-windows-amd64.exe:
	@mkdir -p $(DIST)
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $@ .
	@echo "  ✓ $@"

$(DIST)/$(BINARY)-linux-amd64:
	@mkdir -p $(DIST)
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o $@ .
	@echo "  ✓ $@"

$(DIST)/$(BINARY)-linux-arm64:
	@mkdir -p $(DIST)
	GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o $@ .
	@echo "  ✓ $@"

$(DIST)/$(BINARY)-darwin-amd64:
	@mkdir -p $(DIST)
	GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o $@ .
	@echo "  ✓ $@"

$(DIST)/$(BINARY)-darwin-arm64:
	@mkdir -p $(DIST)
	GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o $@ .
	@echo "  ✓ $@"

# ── Build sign-license tool (host platform + cross) ──────────────────────────
sign-license:
	@mkdir -p $(DIST)
	go build $(LDFLAGS) -o $(DIST)/$(SIGNER) ./cmd/sign-license
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $(DIST)/$(SIGNER)-windows-amd64.exe ./cmd/sign-license
	GOOS=linux   GOARCH=amd64 go build $(LDFLAGS) -o $(DIST)/$(SIGNER)-linux-amd64        ./cmd/sign-license
	GOOS=darwin  GOARCH=arm64 go build $(LDFLAGS) -o $(DIST)/$(SIGNER)-darwin-arm64        ./cmd/sign-license
	@echo "  ✓ sign-license binaries in $(DIST)/"

# ── Create ZIP distribution archives ─────────────────────────────────────────
package: dist sign-license
	@mkdir -p $(ARCH)
	@$(MAKE) _zip PLATFORM=windows-amd64 EXT=.exe
	@$(MAKE) _zip PLATFORM=linux-amd64   EXT=
	@$(MAKE) _zip PLATFORM=linux-arm64   EXT=
	@$(MAKE) _zip PLATFORM=darwin-amd64  EXT=
	@$(MAKE) _zip PLATFORM=darwin-arm64  EXT=
	@echo ""
	@echo "Distribution archives ready in $(ARCH)/"
	@ls -lh $(ARCH)/

# Internal helper: build one ZIP archive for the given platform
_zip:
	@TMPDIR=$$(mktemp -d) && \
	  PKGNAME="$(BINARY)-$(VERSION)-$(PLATFORM)" && \
	  mkdir "$$TMPDIR/$$PKGNAME" && \
	  cp "$(DIST)/$(BINARY)-$(PLATFORM)$(EXT)" "$$TMPDIR/$$PKGNAME/$(BINARY)$(EXT)" && \
	  cp ".env.example"                          "$$TMPDIR/$$PKGNAME/.env.example" && \
	  cp "SETUP.md"                              "$$TMPDIR/$$PKGNAME/README.md" && \
	  cd "$$TMPDIR" && zip -qr "$(CURDIR)/$(ARCH)/$$PKGNAME.zip" "$$PKGNAME" && \
	  rm -rf "$$TMPDIR" && \
	  echo "  ✓ $(ARCH)/$$PKGNAME.zip"

# ── Build everything ──────────────────────────────────────────────────────────
all: dist package sign-license

# ── Clean ─────────────────────────────────────────────────────────────────────
clean:
	rm -rf $(DIST)/
