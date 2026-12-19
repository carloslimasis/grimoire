BINARY := grimoire
PKGS   := ./...

# Version stamped into the binary. Defaults to "dev"; releases override via:
#   make build VERSION=v0.1.0
# Falls back to `git describe` when there is a git tag.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-s -w -X github.com/carloslimasis/grimoire/cmd.Version=$(VERSION)"

# Docker-based golangci-lint: pinned so local and CI runs use the same version.
# Override on the CLI if needed:
#   make lint GOLANGCI_VERSION=v2.13.0
GOLANGCI_VERSION ?= v2.12.2
GOLANGCI_IMAGE   ?= golangci/golangci-lint:$(GOLANGCI_VERSION)

# Dev tools installed via `go install` are pinned so local and CI runs use the
# same versions. `@latest` makes CI non-deterministic (a new tool release can
# change results or break the build with no code change) and is a supply-chain
# risk. Bump these deliberately, like any other dependency.
GOVULNCHECK_VERSION ?= v1.5.0
DEADCODE_VERSION    ?= v0.47.0
GORELEASER_VERSION  ?= v2.17.0
GITLEAKS_VERSION    ?= v8.30.1
ACTIONLINT_VERSION  ?= v1.7.12
# Desktop packaging helpers, run via `go run module@version` by
# desktop/build/package.sh (only the desktop-package* targets need them).
NFPM_VERSION        ?= v2.49.2
GOWINRES_VERSION    ?= v0.3.3

# Host Go caches, bind-mounted into the lint container so module downloads and
# the build cache are shared with native `go` commands (and with CI's
# actions/cache, which already persists these exact paths).
GOCACHE    ?= $(shell go env GOCACHE)
GOMODCACHE ?= $(shell go env GOMODCACHE)

# require-tool aborts with an actionable message when a binary is missing
# from PATH. Use as: $(call require-tool,golangci-lint)
require-tool = @command -v $(1) >/dev/null || { echo "$(1) not found in PATH. Run: make tools"; exit 1; }

.PHONY: help build test test-v test-race cover lint vuln deadcode secrets workflows audit fmt tidy \
	tools install-govulncheck install-deadcode install-goreleaser install-gitleaks install-actionlint \
	clean install run snapshot build-snapshot release-check \
	reader-web-install reader-web-build reader-web-embed reader docker-reader-build docker-reader-up docker-reader-down \
	reader-web-test reader-web-typecheck reader-web-lint reader-web-vuln reader-web-deadcode \
	reader-web-e2e-install reader-web-e2e reader-web-audit \
	desktop desktop-run desktop-vet desktop-vuln desktop-package desktop-package-windows

help:
	@echo "Targets:"
	@echo "  build     - compile $(BINARY) into the repo root"
	@echo "  test      - run unit tests"
	@echo "  test-v    - run unit tests, verbose"
	@echo "  test-race - run unit tests with the race detector"
	@echo "  cover     - run tests with coverage report"
	@echo "  lint      - golangci-lint run (via Docker)"
	@echo "  vuln      - govulncheck (CVE scan of dependencies)"
	@echo "  deadcode  - report unreachable functions"
	@echo "  secrets   - gitleaks (scan the working tree for committed secrets)"
	@echo "  workflows - actionlint (lint + security-check the GitHub Actions workflows)"
	@echo "  audit     - test + lint + vuln + deadcode + secrets + workflows"
	@echo "  snapshot  - goreleaser snapshot (local cross-build into ./dist)"
	@echo "  build-snapshot - goreleaser cross-build only, no archives (CI smoke test)"
	@echo "  release-check - goreleaser config validation"
	@echo "  fmt       - gofmt -s -w (simplify + write)"
	@echo "  tidy      - go mod tidy"
	@echo "  tools     - install govulncheck, deadcode, goreleaser, gitleaks, actionlint into \$$GOBIN (golangci-lint runs via Docker)"
	@echo "  clean     - remove build artifacts"
	@echo "  install   - go install . into \$$GOBIN / \$$GOPATH/bin"
	@echo "  run ARGS= - go run . with optional ARGS"
	@echo ""
	@echo "Web reader:"
	@echo "  reader-web-install   - npm ci in web/"
	@echo "  reader-web-build     - build web/ into web/dist (implies reader-web-install)"
	@echo "  reader               - native grimoire binary with the UI embedded (-tags embedweb)"
	@echo "  reader-web-test      - npm test (Vitest unit tests)"
	@echo "  reader-web-typecheck - npm run typecheck (tsc --noEmit)"
	@echo "  reader-web-lint      - npm run lint (Biome)"
	@echo "  reader-web-vuln      - npm audit (CVE scan of production deps)"
	@echo "  reader-web-deadcode  - npm run deadcode (knip)"
	@echo "  reader-web-e2e-install - install Playwright's Chromium"
	@echo "  reader-web-e2e       - build the reader binary + fixtures, run Playwright e2e"
	@echo "  reader-web-audit     - typecheck + lint + vuln + deadcode + test (no e2e)"
	@echo "  docker-reader-build  - build the reader Docker image"
	@echo "  docker-reader-up     - docker compose up --build (127.0.0.1:8080)"
	@echo "  docker-reader-down   - docker compose down"
	@echo ""
	@echo "Desktop Reader (desktop/, its own Go module — needs cgo; see ADR-0004):"
	@echo "  desktop              - build $(DESKTOP_BIN) with the UI embedded"
	@echo "  desktop-run          - build and launch it"
	@echo "  desktop-vet          - go vet the desktop module"
	@echo "  desktop-vuln         - govulncheck the desktop module"
	@echo "  desktop-package      - installers for this OS into build/desktop/dist (.dmg | .deb/.rpm/.tar.gz)"
	@echo "  desktop-package-windows - Windows setup .exe (cross-builds; needs makensis)"

build:
	go build $(LDFLAGS) -o $(BINARY) .

test:
	go test $(PKGS)

test-v:
	go test -v $(PKGS)

# The race detector catches data races the plain test run cannot — grimoire
# launches browsers and downloads concurrently, so this is worth the slowdown.
test-race:
	go test -race $(PKGS)

cover:
	go test -coverprofile=coverage.out $(PKGS)
	go tool cover -func=coverage.out | tail -n 20

# golangci-lint runs in Docker so no local install is required and the version
# is pinned for everyone. We run as the host user and reuse the host Go caches
# so repeat runs stay fast and no root-owned files land in your cache.
lint:
	$(call require-tool,docker)
	mkdir -p "$(GOMODCACHE)" "$(GOCACHE)"
	docker run --rm \
		-u $$(id -u):$$(id -g) \
		-e HOME=/tmp -e GOCACHE=/gocache -e GOMODCACHE=/gomod \
		-v $(CURDIR):/app -w /app \
		-v "$(GOMODCACHE)":/gomod \
		-v "$(GOCACHE)":/gocache \
		$(GOLANGCI_IMAGE) golangci-lint run $(PKGS)

vuln:
	$(call require-tool,govulncheck)
	govulncheck $(PKGS)

deadcode:
	$(call require-tool,deadcode)
	deadcode $(PKGS)

# gitleaks scans the working tree (not full history) for committed secrets —
# a guardrail against an API token or a stray credentials.toml landing in the
# repo. Scoped to the tree so local and CI runs match on a shallow checkout.
# --redact keeps any match out of the logs.
secrets:
	$(call require-tool,gitleaks)
	gitleaks dir . --no-banner --redact

# actionlint validates the GitHub Actions workflows themselves — expression
# typos, bad `needs:`/matrix refs, and security smells like script injection
# through untrusted `${{ github.event.* }}` in `run:` blocks. It's a guardrail
# on the CI an agent (or anyone) can edit. Uses the runner's shellcheck for
# `run:` scripts automatically when it's on PATH (it is on GitHub runners).
workflows:
	$(call require-tool,actionlint)
	actionlint

audit: test lint vuln deadcode secrets workflows

fmt:
	gofmt -s -w .

tidy:
	go mod tidy

# Granular install targets let CI jobs pull only the tool they need (the vuln
# job doesn't need goreleaser, etc.). `tools` installs the full set for local dev.
install-govulncheck:
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

install-deadcode:
	go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)

install-goreleaser:
	go install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)

install-gitleaks:
	go install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

install-actionlint:
	go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

tools: install-govulncheck install-deadcode install-goreleaser install-gitleaks install-actionlint

snapshot:
	$(call require-tool,goreleaser)
	goreleaser release --snapshot --clean

# Cross-build every release target without producing archives or a release.
# Cheap enough to run in CI, and it catches a broken .goreleaser.yaml before a
# tag is cut rather than in the middle of a release.
build-snapshot:
	$(call require-tool,goreleaser)
	goreleaser build --snapshot --clean

release-check:
	$(call require-tool,goreleaser)
	goreleaser check

# --- Web reader ---------------------------------------------------------
# The frontend (web/) is a separate Node/Vite project, deliberately outside
# internal/ so `go build ./...`, `deadcode ./...`, and goreleaser's own
# `go mod tidy` step never have to know it exists. These targets are the
# only place the two toolchains meet: reader-web-build compiles web/ to
# web/dist, then `reader` copies that into internal/reader/webdist/dist
# (the fixed path //go:embed all:dist in that package actually reads) and
# builds the Go binary with the "embedweb" tag. See docs/adr/0003.
reader-web-install:
	$(call require-tool,npm)
	cd web && npm ci

reader-web-build: reader-web-install
	cd web && npm run build

# Copies web/dist into internal/reader/webdist/dist — the fixed path
# //go:embed all:dist in that package actually reads (go:embed paths are
# relative to the embedding package, not the repo root) — without
# disturbing the committed .gitkeep placeholder there. Used by both the
# `reader` target below and goreleaser's before.hooks (a release build
# needs the same preparation before compiling the grimoire-reader binary).
reader-web-embed: reader-web-build
	find internal/reader/webdist/dist -mindepth 1 -not -name .gitkeep -delete
	cp -r web/dist/. internal/reader/webdist/dist/

reader: reader-web-embed
	go build -tags embedweb $(LDFLAGS) -o $(BINARY)-reader .

# --- Desktop Reader -------------------------------------------------------
# desktop/ is a separate Go module (Wails v3 needs cgo: WebKit on macOS, GTK4
# + WebKitGTK 6.0 on Linux), so the root module's `./...` targets above never
# touch it. It embeds the same built web/ UI as `make reader`.
# On macOS, the macOS 13 floor matches what the Go toolchain itself links
# for, so ld doesn't warn about mismatched cgo objects. Darwin-only: gcc on
# Linux rejects -mmacosx-version-min.
DESKTOP_BIN := build/desktop/grimoire-reader
UNAME_S := $(shell uname -s)
DESKTOP_CGO := CGO_ENABLED=1
ifeq ($(UNAME_S),Darwin)
DESKTOP_CGO += MACOSX_DEPLOYMENT_TARGET=13.0 \
	CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0
endif
DESKTOP_PACKAGE_ENV := VERSION=$(VERSION) NFPM_VERSION=$(NFPM_VERSION) GOWINRES_VERSION=$(GOWINRES_VERSION)

desktop: reader-web-embed
	cd desktop && $(DESKTOP_CGO) go build -tags embedweb -trimpath -ldflags "-s -w" -o ../$(DESKTOP_BIN) .

desktop-run: desktop
	./$(DESKTOP_BIN)

desktop-vet: reader-web-embed
	cd desktop && $(DESKTOP_CGO) go vet -tags embedweb ./...

desktop-vuln: reader-web-embed
	$(call require-tool,govulncheck)
	cd desktop && govulncheck -tags embedweb ./...

# Installers into build/desktop/dist/: a universal .dmg on macOS; .deb, .rpm
# and .tar.gz on Linux. The Windows setup .exe cross-builds from any OS (Wails
# is pure Go there) and needs makensis. See desktop/build/package.sh.
desktop-package: reader-web-embed
ifeq ($(UNAME_S),Darwin)
	$(DESKTOP_PACKAGE_ENV) desktop/build/package.sh darwin
else ifeq ($(UNAME_S),Linux)
	$(DESKTOP_PACKAGE_ENV) desktop/build/package.sh linux
else
	$(error desktop-package runs on macOS or Linux; for Windows use desktop-package-windows from either)
endif

desktop-package-windows: reader-web-embed
	$(DESKTOP_PACKAGE_ENV) desktop/build/package.sh windows

docker-reader-build:
	$(call require-tool,docker)
	docker build -t grimoire-reader:local .

# Binds 127.0.0.1:8080 only (see docker-compose.yml) — no auth, meant for a
# single user on their own machine. See README's "Web reader" section.
docker-reader-up:
	$(call require-tool,docker)
	docker compose up --build

docker-reader-down:
	$(call require-tool,docker)
	docker compose down

reader-web-test: reader-web-install
	cd web && npm test

reader-web-typecheck: reader-web-install
	cd web && npm run typecheck

reader-web-lint: reader-web-install
	cd web && npm run lint

# --omit=dev: the only current findings live in vite-plugin-static-copy's
# dev-time dependency chain (chokidar/braces), a build tool that never ships
# to the browser bundle or runs on untrusted input — not something a gate on
# every PR should block on until upstream ships a fix. Production
# dependencies (what actually reaches end users) are still fully scanned.
reader-web-vuln: reader-web-install
	cd web && npm audit --audit-level=high --omit=dev

reader-web-deadcode: reader-web-install
	cd web && npm run deadcode

reader-web-e2e-install:
	$(call require-tool,npm)
	cd web && npm run e2e:install

# Builds the real `-tags embedweb` binary and real EPUB/PDF fixtures, then
# runs the Playwright suite against them — see docs/TESTING.md Pattern 6 for
# why this exercises the actual shipped artifact rather than a dev server or
# a mock. Needs a browser installed first (reader-web-e2e-install).
reader-web-e2e: reader
	cd web && GRIMOIRE_READER_BIN=$(CURDIR)/$(BINARY)-reader npm run e2e

# Everything except e2e, which needs a browser install and the compiled
# binary and is too slow/heavy for a "run everything quickly" target.
reader-web-audit: reader-web-typecheck reader-web-lint reader-web-vuln reader-web-deadcode reader-web-test

clean:
	rm -f $(BINARY) $(BINARY)-reader coverage.out
	rm -rf dist/ web/dist/ build/
	@# .gitkeep is kept — //go:embed needs the directory non-empty even
	@# before a real build.
	find internal/reader/webdist/dist -mindepth 1 -not -name .gitkeep -delete

install:
	go install $(LDFLAGS) .

run:
	go run . $(ARGS)

.DEFAULT_GOAL := help
