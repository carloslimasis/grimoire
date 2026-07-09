# Working on grimoire

Conventions, layout, and useful commands for contributors (human and AI).

## Layout

| Path | Purpose |
|---|---|
| `cmd/` | Cobra commands (`sync`, `list`, `config`) |
| `internal/config/` | TOML credentials file + OS keychain split |
| `internal/download/` | Generic HTTP downloader with retry and a progress UI |
| `internal/platform/<name>/` | One package per ebook store |
| `internal/platform/platform.go` | The `Platform` interface every store implements |
| `internal/secret/` | OS keychain abstraction (with an in-memory implementation for tests) |
| `internal/ui/` | Lipgloss output helpers |
| `docs/adr/` | Architecture decision records — read these for *why* something is the way it is |
| `CONTEXT.md` | Domain glossary — start here to learn what the words mean |

## Common commands

| Task | Command |
|---|---|
| Build | `make build` |
| Tests | `make test` (fast), `make test-race` (race detector), or `make cover` (with coverage) |
| Lint | `make lint` (golangci-lint v2 via Docker, configured in `.golangci.yml`; includes `gosec`; requires Docker) |
| Vulnerability scan | `make vuln` (govulncheck) |
| Dead code | `make deadcode` |
| Secret scan | `make secrets` (gitleaks — scans the working tree) |
| Workflow lint | `make workflows` (actionlint — lints/security-checks the GitHub Actions workflows) |
| All-in-one | `make audit` (test + lint + vuln + deadcode + secrets + workflows) |
| Release config check | `make release-check` (validate) / `make build-snapshot` (cross-build smoke) |
| Install dev tools | `make tools` (govulncheck, deadcode, goreleaser, gitleaks, actionlint — pinned versions; golangci-lint runs via Docker) |
| Format | `make fmt` |

CI runs the six audit concerns (test, lint, vuln, deadcode, secrets, workflows)
as **separate parallel jobs** plus a `release-check` job on every PR — `make
audit` is the local one-command equivalent. Don't merge red.

**Security guardrails.** `gosec` runs inside `make lint` (security static
analysis — hardcoded creds, weak crypto, subprocess, file perms), `gitleaks`
runs as `make secrets`, and `actionlint` (`make workflows`) guards the CI
workflows themselves. Workflow checkouts pass `persist-credentials: false` on
read-only jobs so the `GITHUB_TOKEN` isn't left in `.git/config`. See
`SECURITY.md` for the disclosure policy and the full list of automated
safeguards. `.github/CODEOWNERS` marks the secret-handling and supply-chain
paths for required review.

## Conventions

- **Go version** is pinned in `mise.toml`. Use `mise install` to match.
- **URLs that we scrape** should be package-level `var` (not `const`) so tests can repoint them at `httptest.NewServer`.
- **HTTP requests** use `http.NewRequestWithContext` and `http.NoBody` — lint enforces both (`noctx`, `gocritic/httpNoBody`).
- **Octal file modes** use Go 1.13+ syntax: `0o600`, `0o755` (enforced by `gocritic/octalLiteral`).
- **Errors**: use `errors.Is` / `errors.As`, never `err == X` (enforced by `errorlint`).
- **No browser, no keychain, no network in tests.** Use `httptest`, an in-memory `secret.Store`, and hand-rolled fakes for the `Platform` interface.
- **Browser-based platforms** (`pragprog`, `casadocodigo`) follow a *launch-work-close* pattern in `New()` so we never hold two Rod browsers concurrently — they invalidate each other's sessions. See ADR-0001.

## Adding a new platform

1. Create `internal/platform/<name>/<name>.go` implementing `platform.Platform` (`Name`, `Books`, `Download`).
2. Wire it into `cmd/sync.go` `buildPlatforms`.
3. Add `<name>_test.go` exercising `Books()` and `Download()` via `httptest.NewServer`.
4. Document the scraping strategy in `CONTEXT.md` and add an ADR if the approach is non-obvious.

## Adding a new secret field

1. Add the field to the relevant struct in `internal/config/config.go`.
2. Append an entry to `secretFields` so it's routed to the keychain automatically.
3. Update the wizard in `cmd/config.go` to prompt for it.
4. Update the README example and `CONTEXT.md`.
