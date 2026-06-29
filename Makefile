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

# Host Go caches, bind-mounted into the lint container so module downloads and
# the build cache are shared with native `go` commands (and with CI's
# actions/cache, which already persists these exact paths).
GOCACHE    ?= $(shell go env GOCACHE)
GOMODCACHE ?= $(shell go env GOMODCACHE)

# require-tool aborts with an actionable message when a binary is missing
# from PATH. Use as: $(call require-tool,golangci-lint)
require-tool = @command -v $(1) >/dev/null || { echo "$(1) not found in PATH. Run: make tools"; exit 1; }

.PHONY: help build test test-v cover lint vuln deadcode audit fmt tidy tools clean install run snapshot release-check

help:
	@echo "Targets:"
	@echo "  build     - compile $(BINARY) into the repo root"
	@echo "  test      - run unit tests"
	@echo "  test-v    - run unit tests, verbose"
	@echo "  cover     - run tests with coverage report"
	@echo "  lint      - golangci-lint run (via Docker)"
	@echo "  vuln      - govulncheck (CVE scan of dependencies)"
	@echo "  deadcode  - report unreachable functions"
	@echo "  audit     - test + lint + vuln + deadcode"
	@echo "  snapshot  - goreleaser snapshot (local cross-build into ./dist)"
	@echo "  release-check - goreleaser config validation"
	@echo "  fmt       - gofmt -s -w (simplify + write)"
	@echo "  tidy      - go mod tidy"
	@echo "  tools     - install govulncheck, deadcode, goreleaser into \$$GOBIN (golangci-lint runs via Docker)"
	@echo "  clean     - remove build artifacts"
	@echo "  install   - go install . into \$$GOBIN / \$$GOPATH/bin"
	@echo "  run ARGS= - go run . with optional ARGS"

build:
	go build $(LDFLAGS) -o $(BINARY) .

test:
	go test $(PKGS)

test-v:
	go test -v $(PKGS)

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

audit: test lint vuln deadcode

fmt:
	gofmt -s -w .

tidy:
	go mod tidy

tools:
	go install golang.org/x/vuln/cmd/govulncheck@latest
	go install golang.org/x/tools/cmd/deadcode@latest
	go install github.com/goreleaser/goreleaser/v2@latest

snapshot:
	$(call require-tool,goreleaser)
	goreleaser release --snapshot --clean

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
