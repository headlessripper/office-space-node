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

# ── Create distribution archives ──────────────────────────────────────────────
# Windows → .zip, Unix → .tar.gz. Each archive bundles the binary, README,
# .env.example, zlic_public.pem, and the platform launcher/service installer.
package: dist
	@mkdir -p $(ARCH)
	@$(MAKE) _pkg PLATFORM=windows-amd64 EXT=.exe FMT=zip    OSKIND=windows
	@$(MAKE) _pkg PLATFORM=linux-amd64   EXT=     FMT=tar.gz OSKIND=unix
	@$(MAKE) _pkg PLATFORM=linux-arm64   EXT=     FMT=tar.gz OSKIND=unix
	@$(MAKE) _pkg PLATFORM=darwin-amd64  EXT=     FMT=tar.gz OSKIND=unix
	@$(MAKE) _pkg PLATFORM=darwin-arm64  EXT=     FMT=tar.gz OSKIND=unix
	@cd $(ARCH) && rm -f SHA256SUMS.txt && shasum -a 256 * > SHA256SUMS.txt 2>/dev/null || \
	   (cd $(ARCH) && sha256sum * > SHA256SUMS.txt)
	@echo ""
	@echo "Release $(VERSION) ready in $(ARCH)/ — upload every file to the GitHub release:"
	@ls -lh $(ARCH)/

# Internal helper: assemble + compress one platform archive.
_pkg:
	@TMPDIR=$$(mktemp -d) && \
	  PKGNAME="$(BINARY)-$(VERSION)-$(PLATFORM)" && \
	  D="$$TMPDIR/$$PKGNAME" && mkdir "$$D" && \
	  cp "$(DIST)/$(BINARY)-$(PLATFORM)$(EXT)" "$$D/$(BINARY)$(EXT)" && \
	  cp "README.md" ".env.example" "zlic_public.pem" "$$D/" && \
	  if [ "$(OSKIND)" = "windows" ]; then \
	     cp "packaging/run.ps1" "packaging/install-service.ps1" "$$D/"; \
	  else \
	     cp "packaging/run.sh" "packaging/install-service.sh" "$$D/" && \
	     chmod +x "$$D/$(BINARY)" "$$D/run.sh" "$$D/install-service.sh"; \
	  fi && \
	  cd "$$TMPDIR" && \
	  if [ "$(FMT)" = "zip" ]; then \
	     zip -qr "$(CURDIR)/$(ARCH)/$$PKGNAME.zip" "$$PKGNAME"; \
	  else \
	     tar -czf "$(CURDIR)/$(ARCH)/$$PKGNAME.tar.gz" "$$PKGNAME"; \
	  fi && \
	  rm -rf "$$TMPDIR" && \
	  echo "  ✓ $(ARCH)/$$PKGNAME.$(FMT)"

# ── Build everything ──────────────────────────────────────────────────────────
all: dist package

# ── Clean ─────────────────────────────────────────────────────────────────────
clean:
	rm -rf $(DIST)/
