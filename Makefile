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
	clean install run snapshot build-snapshot release-check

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

clean:
	rm -f $(BINARY) coverage.out
	rm -rf dist/

install:
	go install $(LDFLAGS) .

run:
	go run . $(ARGS)

.DEFAULT_GOAL := help
