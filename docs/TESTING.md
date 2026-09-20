# Testing

How grimoire is tested and which rules every new test must respect. Detailed
breakdown of the "no browser, no keychain, no network in tests" rule from
[`CLAUDE.md`](../CLAUDE.md).

---

## Philosophy

**No test touches the network, the browser, or the OS keychain.** Tests must be
fast, deterministic, and runnable on any machine (including headless CI, where
there is no guaranteed Secret Service or Chromium). Instead we use:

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

This applies to Manning (HTML), Humble Bundle (JSON), and Leanpub (SSR), and
also to `doctor` (which has its own `var` URLs like `leanpubLibraryURL` and
`hbHostDoctor`).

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

## Coverage in CI

CI runs the audit concerns on every PR as separate parallel jobs: the tests,
`golangci-lint` (with `gosec`), `govulncheck`, `deadcode`, `gitleaks`, and
`actionlint`, plus a GoReleaser config check. `make audit` is the local
equivalent. **Don't merge with CI red.**

---

**See also:** [`docs/CONVENTIONS.md`](CONVENTIONS.md) ·
[`docs/CONTRIBUTING.md`](CONTRIBUTING.md) ·
[`docs/ARCHITECTURE.md`](ARCHITECTURE.md).
