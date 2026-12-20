# Testing

How grimoire is tested and which rules every new test must respect. Detailed
breakdown of the "no browser, no keychain, no network in tests" rule from
[`CLAUDE.md`](../CLAUDE.md) — that rule governs the Go test suite; see
[Pattern 6](#pattern-6--the-frontend-web) for where and why the frontend's
own e2e layer deliberately departs from it.

---

## Philosophy

**No Go test touches the network, the browser, or the OS keychain.** Tests
must be fast, deterministic, and runnable on any machine (including headless
CI, where there is no guaranteed Secret Service or Chromium). Instead we use:

| Real resource | Test substitute |
|---|---|
| Ebook store (HTTP) | `httptest.NewServer` + repointed `var` URLs |
| OS keychain | in-memory `secret.Store` |
| The `Platform` interface | hand-written fakes |
| Retry backoff (seconds) | `retryDelay` zeroed via a pointer |

## How to run

```sh
make test       # fast
make test-race  # with the race detector
make cover      # with coverage report
make test-v     # verbose
make audit      # test + lint + vuln + deadcode + secrets + workflows (local equivalent of CI)
```

Tests live next to the code they exercise, one `<package>_test.go` file per
package (e.g. `internal/platform/manning/manning_test.go`).

## Pattern 1 — `httptest` + repointed URLs

Because scraping URLs are package `var`s (see
[CONVENTIONS.md §3](CONVENTIONS.md#3-scraping-urls)), a test spins up a fake
server and points the URL at it:

```go
func TestBooks(t *testing.T) {
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // return the HTML/JSON fragment the real store would return
        fmt.Fprint(w, fixtureHTML)
    }))
    defer srv.Close()

    // repoint the production URL at the fake server
    old := licensesURL
    licensesURL = srv.URL
    defer func() { licensesURL = old }()

    // ...exercise Books() and assert on the result...
}
```

This applies to Manning (HTML), Humble Bundle (Next.js flight payloads — the
tests build them with `htmlPage`/`flightRow` helpers, including the JS chunk
and server-action round trip), and Leanpub (SSR), and also to `doctor` (which
has its own `var` URLs like `leanpubLibraryURL` and `hbLibraryURLDoctor`).

## Pattern 2 — in-memory `secret.Store`

`internal/config` talks to the keychain through the `secret.Store` interface,
held in a package `var` (`secretStore`). Tests swap the production
implementation (`secret.OSStore`) for an in-memory one, exercising the
`Save/LoadCredentials` logic without touching the real keychain.

```go
// replace the real store with an in-memory fake
oldStore := secretStore
secretStore = newFakeStore()
defer func() { secretStore = oldStore }()
```

## Pattern 3 — `Platform` fakes

The `Platform` contract has only three methods (`Name`, `Books`, `Download`), so
a fake that returns fixed books and counts download calls is trivial to write.
Use it to test the orchestration in `cmd/sync.go` (Edition policy, summary,
notifications) without any real store.

## Pattern 4 — zeroing the retry backoff

`download.WithRetry` waits with exponential backoff (2s, 4s...). To keep tests
fast, `retryDelay` is a `var` exposed via the `download.RetryDelay` pointer,
which tests override to return `0`:

```go
old := *download.RetryDelay
*download.RetryDelay = func(int) time.Duration { return 0 }
defer func() { *download.RetryDelay = old }()
```

> The pointer exists because a setter function would show up as a test-only,
> unreachable export to the `deadcode` analyzer; a `var` pointer doesn't.

## Pattern 5 — the Reader's backend (`internal/reader/`)

Same rules apply — no network, no browser, no keychain — plus one addition:

- **`catalog_test.go`** builds a fake library in `t.TempDir()` (platform
  subdirs + book files) and asserts `Scan()`'s output, rather than
  pointing it at any real `library_dir`.
- **`id_test.go`** is the security-critical one: valid IDs, `../` traversal
  attempts, unknown platform slugs, extensions outside the readable-format
  allow-list, and a symlink planted to escape `t.TempDir()`. Any change to
  `resolvePath` needs a new adversarial case here, not just a happy-path one.
- **`cover_test.go`** uses hand-built EPUB fixtures (a real zip with a
  minimal OPF manifest) to cover: a declared cover extracts correctly, a
  missing cover produces a clean "no cover" result (never an error), and the
  disk cache invalidates when the source file's mtime changes.
- **`mobi_test.go`** builds synthetic PDB files in memory (header, record
  table, MOBI/EXTH record 0, image records) to cover metadata, encodings,
  truncated and overlong records and cover lookup — no binary fixtures.
- **`server_test.go`** / **`settings_test.go`** drive the HTTP layer via
  `httptest`, including the negative case that matters most: a malicious ID
  returns 404 on both `/file` and `/cover`, never a directory-escaping read.
- **`annotations_test.go`** covers the annotations store end to end over
  `httptest`, including the rule that matters most there: an unreadable
  `reader-annotations.json` is never overwritten (routes answer 503).
- **`notebook_test.go`** / **`vault_test.go`** cover the Notebook's Markdown
  (CFI ordering, frontmatter, region rewrite that keeps the user's text) and
  the Vault Folder end to end against a `t.TempDir()` vault: a moved
  Notebook is found, the user's own file is never touched, broken markers
  fail the Notebook but not the save.
- **`devserver/main_test.go`** pins the dev server to loopback addresses.

## Pattern 6 — the frontend (`web/`)

The frontend has its own test layers, run by its own tools rather than
`go test` — see `web/src/setupTests.ts` and `web/e2e/` for the actual setup.

- **Unit tests** (`web/src/**/*.test.{ts,tsx}`, run with `npm test` →
  Vitest + `@testing-library/react`, jsdom environment): pure logic
  (`lib/shelf.test.ts` — grouping files into Books, sorting, accent-folding
  search — `lib/coverPlaceholder.test.ts`, `routes.test.ts`,
  `api/client.test.ts`), hooks (`useDarkMode.test.ts`,
  `useSwipe.test.ts`, `useReaderSettings.test.ts`), the key map
  (`lib/readerKeys.test.ts`), and component behavior
  (`ShelfCard.test.tsx`'s formats, cover fallback and progress;
  `pages/ShelfPage.test.tsx` with a mocked API client;
  `FilterBar`/`SearchBar`). `setupTests.ts` stubs
  `matchMedia`/`IntersectionObserver` (jsdom has neither) and calls
  Testing Library's `cleanup()` after every test — without it, one test's
  rendered DOM leaks into the next and produces "found multiple elements"
  failures that have nothing to do with the code under test.
- **E2E tests** (`web/e2e/*.spec.ts`, run with `npm run e2e` → Playwright):
  the one place this project deliberately *does* use a real browser and a
  real network call in a test — by design, not an exception to the rule
  above, since browser/network behavior is exactly what e2e exists to
  cover. `web/e2e/build-fixtures.ts` builds a small real EPUB (zip, same
  `writeTestEPUB`-style approach as `cover_test.go`, just in TypeScript)
  and a real PDF (`pdf-lib`) into `web/e2e/.fixtures/`, matching this
  project's own "build fixtures, don't commit binary blobs" convention.
  `playwright.config.ts`'s `webServer` then launches the **actual compiled
  `-tags embedweb` binary** against that fixture library — not a mock
  server, not `vite preview` fronting a separately-run backend — so a
  passing suite means the real shipped artifact works. Every spec runs in
  both **Chromium and WebKit** (WebKit is the engine of the desktop app on
  macOS and Linux, and of Safari, and it enforces rules Chromium doesn't —
  an inherited CSP `frame-ancestors` once broke every EPUB there while
  Chromium passed). Book sections render in iframes inside closed shadow
  roots, so EPUB tests reach them through `e2e/helpers.ts`'s `blob:`-frame
  helpers rather than `frameLocator()`. Tests share that one
  running server (`workers: 1`, see the config for why: server-side
  `reader-progress.json` state would otherwise race between tests), and
  locators are scoped to specific regions (e.g. `getByRole("region", {
  name: "All books" })`) where a book can legitimately also appear in the
  "Continue reading" row above it. The **Opening** (the intro animation
  over the Shelf) doesn't play under automation — `shouldPlayOpening()`
  checks `navigator.webdriver`, which Playwright sets in both engines — so
  every spec starts on an interactive Shelf without waiting it out.
- **Lint/typecheck/deadcode** (`npm run lint` → Biome, `npm run typecheck`
  → `tsc --noEmit`, `npm run deadcode` → knip): the frontend's equivalents
  of `golangci-lint`/`deadcode`, one tool per concern rather than a single
  combined command, mirroring how the backend's own checks are separate
  Makefile targets.

`make reader-web-audit` is the local one-command equivalent for everything
except e2e (typecheck + lint + vuln + deadcode + test); `make reader-web-e2e`
builds the real binary and fixtures and runs Playwright separately, since it
needs a browser install and is slower. See the Makefile's own `help` output
for the full list.

## Coverage in CI

CI runs the audit concerns on every PR as separate parallel jobs — for the
backend: the tests, `golangci-lint` (with `gosec`), `govulncheck`,
`deadcode`, `gitleaks`, and `actionlint`, plus a GoReleaser config check;
for the frontend: `frontend-test`, `frontend-lint`, `frontend-vuln`,
`frontend-deadcode`, and `frontend-e2e` (secrets/workflows already cover
`web/` too — gitleaks scans the whole tree, actionlint only concerns the
workflow files themselves). `make audit` / `make reader-web-audit` are the
local equivalents. **Don't merge with CI red.**

---

**See also:** [`docs/CONVENTIONS.md`](CONVENTIONS.md) ·
[`docs/CONTRIBUTING.md`](CONTRIBUTING.md) ·
[`docs/ARCHITECTURE.md`](ARCHITECTURE.md).
