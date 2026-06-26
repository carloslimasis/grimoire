BINARY := grimoire
PKGS   := ./...

# Version stamped into the binary. Defaults to "dev"; releases override via:
#   make build VERSION=v0.1.0
# Falls back to `git describe` when there is a git tag.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-s -w -X github.com/carloslimasis/grimoire/cmd.Version=$(VERSION)"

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
	@echo "  lint      - golangci-lint run"
	@echo "  vuln      - govulncheck (CVE scan of dependencies)"
	@echo "  deadcode  - report unreachable functions"
	@echo "  audit     - test + lint + vuln + deadcode"
	@echo "  snapshot  - goreleaser snapshot (local cross-build into ./dist)"
	@echo "  release-check - goreleaser config validation"
	@echo "  fmt       - gofmt -s -w (simplify + write)"
	@echo "  tidy      - go mod tidy"
	@echo "  tools     - install golangci-lint, govulncheck, deadcode, goreleaser into \$$GOBIN"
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

lint:
	$(call require-tool,golangci-lint)
	golangci-lint run $(PKGS)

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
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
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
