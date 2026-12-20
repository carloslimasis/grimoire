# Working on grimoire

Entry point for contributors (human and AI). This file is a **lean index**: it
keeps the day-to-day quick reference and points to the detailed docs. Start here
and go deeper as needed.

## Documentation (progressive disclosure)

Read in order as you need more detail:

| Document | For |
|---|---|
| [`CONTEXT.md`](CONTEXT.md) | **Domain glossary** — start here to learn what the words mean. |
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | **Full architecture** with Mermaid diagrams — *how the pieces fit together*. |
| [`docs/CONVENTIONS.md`](docs/CONVENTIONS.md) | **Code conventions** — HTTP, errors, octal modes, secrets, browser. |
| [`docs/TESTING.md`](docs/TESTING.md) | **Testing conventions** — httptest, in-memory store, fakes, no network. |
| [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) | **Practical workflows** — add a platform, a secret field, or a command. |
| [`docs/adr/`](docs/adr/) | **ADRs** — read these for *why* something is the way it is. |
| [`docs/ROADMAP.md`](docs/ROADMAP.md) | Decided and shipped features. |

## Layout

| Path | Purpose |
|---|---|
| `cmd/` | Cobra commands (`sync`, `list`, `config`, `status`, `doctor`) |
| `internal/config/` | TOML credentials file + OS keychain split |
| `internal/download/` | Generic HTTP downloader with retry and a progress UI |
| `internal/platform/<name>/` | One package per ebook store |
| `internal/platform/platform.go` | The `Platform` interface every store implements |
| `internal/secret/` | OS keychain abstraction (with an in-memory implementation for tests) |
| `internal/notify/` | Post-sync summary sent to an external channel |
| `internal/reader/` | The Reader's backend — catalog scan, metadata, progress/settings stores, cover cache, HTTP handler the desktop app mounts (see ADR-0003); `devserver/` serves it on loopback for development and e2e (not distributed) |
| `internal/ui/` | Lipgloss output helpers |
| `web/` | React + Tailwind UI of the Reader, built separately (`make reader-web-build`) and embedded via the `embedweb` build tag |
| `desktop/` | The desktop Reader (Wails v3) — a **separate Go module** (cgo) that serves `internal/reader` in a native window; see ADR-0004 |

## Common commands

| Task | Command |
|---|---|
| Build | `make build` |
| Install locally | `GOBIN=~/.local/bin make install` — keep `GOBIN` set: a bare `make install` lands in the mise-managed Go's `bin/`, so the binary is only reachable while that exact Go version is active (mise errors "grimoire is not provided by the active go@…" elsewhere) |
| Tests | `make test` (fast), `make test-race` (race detector), or `make cover` (with coverage) |
| Lint | `make lint` (golangci-lint v2 via Docker, configured in `.golangci.yml`; includes `gosec`; requires Docker) |
| Vulnerability scan | `make vuln` (govulncheck) |
| Dead code | `make deadcode` |
| Secret scan | `make secrets` (gitleaks — scans the working tree) |
| Workflow lint | `make workflows` (actionlint — lints/security-checks the GitHub Actions workflows) |
| All-in-one | `make audit` (test + lint + vuln + deadcode + secrets + workflows) |
| Release | Merge the bot's `chore(main): release X.Y.Z` PR (release-please; see ADR-0006 and `docs/CONTRIBUTING.md#releasing`) |
| Release config check | `make release-check` (validate) / `make build-snapshot` (cross-build smoke) |
| Install dev tools | `make tools` (govulncheck, deadcode, goreleaser, gitleaks, actionlint — pinned versions; golangci-lint runs via Docker) |
| Format | `make fmt` |
| Frontend tests | `make reader-web-test` (Vitest unit tests) |
| Frontend lint/typecheck | `make reader-web-lint` (Biome) / `make reader-web-typecheck` (`tsc --noEmit`) |
| Frontend vuln/dead code | `make reader-web-vuln` (`npm audit`) / `make reader-web-deadcode` (knip) |
| Frontend all-in-one | `make reader-web-audit` (typecheck + lint + vuln + deadcode + test, no e2e) |
| Frontend e2e | `make reader-web-e2e` (builds the `-tags embedweb` dev server + fixtures, runs Playwright on Chromium and WebKit) |
| Desktop app | `make desktop` / `make desktop-run` (cgo; Linux needs GTK4 + WebKitGTK 6.0 dev packages), `make desktop-vet`, `make desktop-vuln` |
| Desktop installers | `make desktop-package` (this OS: `.dmg`, or `.deb`/`.rpm`/`.tar.gz`) / `make desktop-package-windows` (setup `.exe`, needs `makensis`) → `build/desktop/dist/` |

CI runs the six backend audit concerns (test, lint, vuln, deadcode, secrets,
workflows) as **separate parallel jobs**, plus five mirrored frontend jobs
(`frontend-test`, `frontend-lint`, `frontend-vuln`, `frontend-deadcode`,
`frontend-e2e` — secrets/workflows already cover `web/` too), plus a
`release-check` job, and a `pr-title` check (PR titles must be Conventional
Commits — they become the squash commit and drive the version), on every PR — `make audit` / `make reader-web-audit`
are the local one-command equivalents (reader-web-audit excludes e2e; run
`make reader-web-e2e` separately). Don't merge red.

**Security guardrails.** `gosec` runs inside `make lint` (security static
analysis — hardcoded creds, weak crypto, subprocess, file perms), `gitleaks`
runs as `make secrets`, and `actionlint` (`make workflows`) guards the CI
workflows themselves. Workflow checkouts pass `persist-credentials: false` on
read-only jobs so the `GITHUB_TOKEN` isn't left in `.git/config`. See
`SECURITY.md` for the disclosure policy and the full list of automated
safeguards. `.github/CODEOWNERS` marks the secret-handling and supply-chain
paths for required review.

## Conventions quick reference

The full breakdown is in [`docs/CONVENTIONS.md`](docs/CONVENTIONS.md). In short:

- **Go version** is pinned in `mise.toml`. Run `mise install` to match.
- **URLs we scrape** are package `var`s (not `const`), so tests can point them at
  `httptest.NewServer`.
- **HTTP requests** use `http.NewRequestWithContext` and `http.NoBody` — the lint
  requires both (`noctx`, `gocritic/httpNoBody`).
- **Octal modes** use Go 1.13+ syntax: `0o600`, `0o755`
  (`gocritic/octalLiteral`).
- **Errors**: use `errors.Is` / `errors.As`, never `err == X` (`errorlint`).
- **No browser, no keychain, no network in tests.** Use `httptest`, an in-memory
  `secret.Store`, and fakes for the `Platform` interface. Details in
  [`docs/TESTING.md`](docs/TESTING.md).
- **Browser platforms** (`pragprog`, `casadocodigo`) follow the *launch-work-close*
  pattern in `New()` so we never hold two Rod browsers concurrently — they
  invalidate each other's session. See
  [ADR-0001](docs/adr/0001-hybrid-scraping-strategy.md).

## Frequent tasks

Full procedures in [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md):

- **Add a new platform** — implement `platform.Platform`, wire it into
  `cmd/sync.go` `platformSpecs`, `cmd/platforms.go` `platformNames` and
  `cmd/credentials.go` `credentialForms`, add `httptest`-based tests, document it.
- **Add a new secret field** — add it to the struct in
  `internal/config/config.go`, append to `secretFields`, add a field to the
  Platform's form in `cmd/credentials.go` and update the docs.
- **Work on the Reader** — backend lives in `internal/reader/`, frontend
  in `web/`, the desktop shell in `desktop/`. `make desktop-run` builds and
  opens the app; `make reader-dev` serves the UI + API on 127.0.0.1:8080
  for `npm run dev` and browser devtools. `make reader-web-audit` /
  `make reader-web-e2e` run the frontend's tests (see
  [`docs/TESTING.md` Pattern 6](docs/TESTING.md#pattern-6--the-frontend-web)).
  See ADR-0003 for the design rationale and `docs/CONTRIBUTING.md` for the
  day-to-day workflow.
