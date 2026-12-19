# Code conventions

Rules and patterns every piece of grimoire code (written by human or AI) should
follow. This is the detailed breakdown of the "Conventions" section in
[`CLAUDE.md`](../CLAUDE.md).

> **Golden rule:** write code that looks like the code around it — same comment
> density, same naming, same idioms. Consistency beats personal preference.

---

## Contents

1. [Language and tooling](#1-language-and-tooling)
2. [HTTP requests](#2-http-requests)
3. [Scraping URLs](#3-scraping-urls)
4. [Error handling](#4-error-handling)
5. [File writes](#5-file-writes)
6. [Secrets and privacy](#6-secrets-and-privacy)
7. [Browser platforms](#7-browser-platforms)
8. [Terminal output](#8-terminal-output)
9. [Lint and formatting](#9-lint-and-formatting)
10. [Reader](#10-reader)

---

## 1. Language and tooling

- **Go version** is pinned in [`mise.toml`](../mise.toml) (currently `1.26.8`).
  Run `mise install` to match your local version to the project's.
- **Formatting** is handled by `gofumpt` + `goimports` (run by `golangci-lint`
  v2) and `gofmt -s` (`make fmt`). Don't hand-format.
- The binary is built with `make build`; the version is stamped via `-ldflags`
  from `git describe`.

## 2. HTTP requests

- **Always** use `http.NewRequestWithContext` — never `http.NewRequest`. The
  `noctx` linter rejects context-less requests.
- **Always** pass `http.NoBody` (not `nil`) as the body for requests without a
  payload — `gocritic/httpNoBody` requires it.
- Close every `*http.Response.Body` (usually `defer resp.Body.Close()`); the
  `bodyclose` linter checks this.
- Use stdlib constants (`http.MethodGet`, `http.StatusOK`) instead of magic
  strings/numbers — required by `usestdlibvars`.

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
if err != nil {
    return err
}
resp, err := client.Do(req)
if err != nil {
    return err
}
defer resp.Body.Close()
if resp.StatusCode != http.StatusOK {
    return fmt.Errorf("unexpected status %d", resp.StatusCode)
}
```

## 3. Scraping URLs

The URLs we scrape must be **package `var`s** (not `const`), so tests can point
them at an `httptest.NewServer`. Production code **never** mutates them.

```go
// Right — testable.
var (
    licensesURL = "https://www.manning.com/dashboard/getLicensesAjax?..."
    downloadURL = "https://www.manning.com/dashboard/download"
)

// Wrong — a test can't redirect this to httptest.
const licensesURL = "https://www.manning.com/dashboard/getLicensesAjax?..."
```

See how this is exploited by the tests in [`docs/TESTING.md`](TESTING.md).

## 4. Error handling

- **Compare errors with `errors.Is` / `errors.As`**, never with `err == X`. The
  `errorlint` linter rejects direct comparison.
- Add context with `fmt.Errorf("...: %w", err)` (the `%w` preserves the error
  chain).
- Sentinel errors are package `var`s named `errXxx` (unexported) or `ErrXxx`
  (exported) — e.g. `errSessionExpired`, `secret.ErrUnavailable`.

```go
if errors.Is(err, secret.ErrUnavailable) {
    // fall back to the TOML file
}
```

## 5. File writes

- **Octal modes** use Go 1.13+ syntax: `0o600`, `0o755` (required by
  `gocritic/octalLiteral`).
- **Important writes are atomic**: write to a temp file, then `os.Rename` to the
  final name. An interrupted process must never leave a half-written file under
  the canonical name. This applies to book downloads (`internal/download`) and to
  sidecars (`internal/sidecar`).

```go
tmp := destPath + ".tmp"
// ...write tmp...
return os.Rename(tmp, destPath) // atomic swap
```

## 6. Secrets and privacy

- **Never echo secrets in error messages** — cookies, passwords, tokens. When
  failing because of a malformed cookie, describe the *expected format*, not the
  value received (see `leanpub.New`).
- **Debug dumps use mode `0o600`.** Authenticated content (library HTML) dumped
  under `--verbose` lands in a shared temp directory; keep it readable only by
  the current user.
- Sensitive values go to the OS keychain; see the keychain/TOML split in the
  [architecture](ARCHITECTURE.md#8-credentials-keychain--toml).

## 7. Browser platforms

The Rod-based platforms (`pragprog`, `casadocodigo`) follow the
**launch-work-close** pattern inside `New()`: they launch the browser, log in,
scrape the library, and **close the browser before `New()` returns**. We never
hold two Rod browsers alive at once — they invalidate each other's session. See
[ADR-0001](adr/0001-hybrid-scraping-strategy.md).

## 8. Terminal output

- All output goes through the [`internal/ui`](../internal/ui/ui.go) helpers
  (Lipgloss), not raw `fmt.Println` scattered around the code.
- Step-by-step output (`ui.Step`) and skipped items (`ui.Skip`) are **gated**
  behind `--verbose` (`ui.Verbose`). An unattended weekly sync of a mature
  library must not print one line per already-downloaded book — the summary
  (`ui.SyncSummary`) already rolls the count into a single line.

## 9. Lint and formatting

- The linter set lives in [`.golangci.yml`](../.golangci.yml) (v2). CI runs
  `make audit` (test + lint + vuln + deadcode) on every PR — **don't merge with
  CI red**.
- `make lint` runs `golangci-lint` via Docker (pinned version); `make fmt`
  formats; `make vuln` runs `govulncheck`; `make deadcode` finds dead code.
- `//nolint` directives must name the linter and the reason (`nolintlint`).

## 10. Reader

- All filesystem access in `internal/reader/` goes through
  `resolvePath`/`id.go` — never build a path from a request-supplied ID any
  other way. It allow-lists platform slugs, rejects nested separators and
  extensions outside the readable formats, and resolves symlinks before a
  prefix-check against `library_dir`. See
  [ADR-0003](adr/0003-reader-catalog-and-progress-storage.md).
- Reader-owned state (`reader-progress.json`, `reader-settings.json`,
  `reader-annotations.json`, `reader-covers/`) lives under
  `config.Dir()`, not the Library directory — same separation the sidecar
  ADR draws between grimoire's bookkeeping and the user's plain files.
- Frontend code (`web/`) is TypeScript/React/Tailwind, type-checked via
  `tsc --noEmit` (part of `npm run build`) — it isn't Go and isn't linted by
  `golangci-lint`/`gosec`.
- The `embedweb` build tag is the only thing separating the plain CLI build
  from the UI-embedding builds (the desktop app, the dev server); don't add
  reader-only imports to code that compiles without the tag.
- Anything that serves the handler over TCP binds loopback only — the API
  has no authentication. The desktop app serves it in-process, with no
  listener at all.

---

**See also:** [`docs/TESTING.md`](TESTING.md) for testing conventions ·
[`docs/CONTRIBUTING.md`](CONTRIBUTING.md) for the contribution workflow ·
[`docs/ARCHITECTURE.md`](ARCHITECTURE.md) for the big picture.
