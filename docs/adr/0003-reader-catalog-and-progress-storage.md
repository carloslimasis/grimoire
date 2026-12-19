# ADR 0003 — Web reader: catalog, progress storage, and localhost-only access

**Status:** Accepted. The catalog and progress decisions stand; the delivery
(localhost web mode, Docker) is superseded by [ADR-0004](0004-desktop-reader-app.md),
whose desktop app mounts the same handler with no network listener.

## Context

grimoire's stance has always been that downloaded books are plain files on
disk — the CLI's job ends at `sync`. That left the books unreadable without a
third-party app. The web reader (`grimoire reader` / `docker compose up`)
closes that gap with a small localhost web UI, without turning grimoire into a
library manager.

Four design questions needed a documented answer before implementation:

1. Where does the reader get its list of books — a persisted index, or the
   filesystem itself?
2. How is per-book reading progress ("continue reading", "recently opened")
   stored?
3. Why does an EPUB get a real cover thumbnail from the server, but a PDF
   doesn't?
4. Why does the reader stay bound to `127.0.0.1` with no authentication, even
   though the rest of its v1 scope (real covers, full-text search, dark mode,
   keyboard/swipe nav, goreleaser + GHCR packaging) grew well past the
   original minimal plan?

An explicit alternative was considered and rejected before any of this: using
Calibre-Web instead of building a reader. Calibre-Web needs its own imported
library (`metadata.db`, populated via `calibredb add` or similar) rather than
reading `library_dir` directly, and is a large GPLv3 dependency to sit next to
a minimalist, dependency-light Go binary. grimoire's own catalog stays the
single source of truth this way.

## Decision

### Catalog: derived from the filesystem, not a persisted index

`internal/reader/catalog.go`'s `Scan(libraryDir)` walks the same five
platform subdirectories `grimoire sync` writes to, filters to `.epub`/`.pdf`
(no `.mobi` — the reader can't render it; superseded by
[ADR-0005](0005-foliate-js-epub-engine.md), which adds `.mobi`/`.azw3`), and recovers an approximate title
from the sanitized filename. It runs once at server start and again on
`POST /api/rescan` (a manual "Rescan library" action in the UI) — no
filesystem watcher. `fsnotify` would be a new dependency and cross-platform
complexity disproportionate to a personal tool where `sync` and the reader
don't normally run at the same time. The scanned result is cached in memory
behind a `sync.RWMutex`; there is no on-disk catalog file to go stale or get
corrupted.

**Book ID** is `"{platform-slug}/{filename}"` — deterministic, requires no
generated key, and is exactly the pair `internal/reader/id.go`'s
`resolvePath` needs to re-derive a safe filesystem path (see
[CONVENTIONS.md](../CONVENTIONS.md) and the path-traversal defense described
in `internal/reader/id.go`'s own tests).

### Progress: one JSON file, not an embedded database

`{config.Dir()}/reader-progress.json` holds every book's reading position and
timestamps, written atomically (temp file + `os.Rename`, the same pattern
[ADR-0002](0002-sidecar-edition-metadata.md) uses for Edition sidecars) and
rewritten in full on every save. Data volume is tiny (one small record per
book) and writes are infrequent (debounced page-turns, not a hot path), so a
transactional engine (SQLite, bbolt) would add a schema and a dependency to
solve a problem this size doesn't have.

Two timestamps are tracked per book — `updated_at` (last position save) and
`opened_at` (last time the book was opened, independent of whether reading
advanced) — so the library page can show two distinct, independently-sorted
rails: "Continue reading" and "Recently opened". Progress and covers live in
grimoire's config directory, not in the Library directory itself, keeping
them out of the plain-files world [ADR-0002](0002-sidecar-edition-metadata.md)
already reasoned about. A book ID that stops resolving (renamed file, book
removed) just drops out of the UI on the next scan; there is no active
garbage collection of orphaned progress entries, matching the sidecar
pattern's own "self-healing over active cleanup" precedent.

### Covers: EPUB rendered server-side, PDF rendered client-side

An EPUB is a zip with a machine-readable manifest, so `internal/reader/cover.go`
extracts the declared cover image using only the standard library
(`archive/zip` + `encoding/xml` to walk `META-INF/container.xml` → the OPF
manifest) and caches the result on disk in `{config.Dir()}/reader-covers/`,
keyed to invalidate itself when the source file's mtime changes.

A PDF has no equivalent manifest entry — a real thumbnail means rasterizing
page one, which needs a real renderer (mupdf/poppler via cgo, or shelling out
to an external binary). Either option breaks the `CGO_ENABLED=0` single-binary
build the CLI already guarantees, and an external binary dependency would be
present in the Docker image but not in a native `grimoire reader` build,
making the two distribution paths behave inconsistently. Since the frontend
already loads `react-pdf`/pdf.js to render the book itself, the PDF thumbnail
is instead rendered once in the browser (an off-screen `<canvas>`, the first
time a card scrolls into view) and cached in IndexedDB. `GET /api/books/{id}/cover`
therefore always 404s for PDFs by design — the frontend already knows to skip
straight to the client-side path rather than treating that 404 as an error.

### Access: `127.0.0.1` only, no authentication

This was the v1 boundary from the very first version of the plan and stays
the boundary even though the rest of scope grew: real covers, in-book
full-text search, dark mode, a "recently opened" rail, and keyboard/swipe
navigation were all pulled in from the deferred list, but exposing the reader
beyond localhost was not requested and is not part of this decision.

Binding beyond loopback turns "serve some static files to yourself" into "run
an unauthenticated HTTP server reachable by other machines," which is a real
security-posture change — it would need actual authentication, TLS
consideration, and rate limiting, none of which are justified by a
single-user local tool. `docker-compose.yml` reinforces the same boundary by
publishing the port as `127.0.0.1:8080:8080` (not `8080:8080`) and mounting
only the library directory read-only — never the config directory that holds
`credentials.toml`/keychain-backed secrets.

## Alternatives considered

- **Persisted catalog index** (e.g. `{config.Dir()}/reader-catalog.json`,
  updated incrementally) — would avoid a full directory walk on every rescan,
  but introduces a second source of truth that can drift from what's actually
  on disk (a book deleted outside grimoire, a rename), and buys nothing at
  the library sizes this tool targets (dozens to low hundreds of books, not
  thousands). A `Scan()` is fast enough to run synchronously at startup and
  on demand.

- **SQLite/bbolt for progress** — transactional guarantees this data doesn't
  need, plus a new dependency and (for SQLite) cgo, in exchange for solving a
  concurrency/corruption problem that a single small JSON file with atomic
  rename already solves at this scale.

- **Server-side PDF rasterization** — the most "correct" cover, but only at
  the cost of a cgo dependency or an external binary, breaking the
  `CGO_ENABLED=0` build and creating divergent behavior between the native
  and Docker distribution paths. Rejected in favor of a client-side thumbnail
  that costs nothing extra to ship.

- **LAN/network access with authentication** — deferred, not rejected. If a
  real need to read outside the host machine shows up, that's a new decision
  to make deliberately (auth scheme, TLS, exposure surface), not a config
  flag to flip on this design.

## Consequences

- Rescans are O(number of files in `library_dir`) and run synchronously; this
  is invisible at personal-library scale but would need revisiting if
  grimoire ever targeted shared/multi-thousand-book libraries.
- Deleting `reader-progress.json` or the `reader-covers/` cache is always
  safe — both rebuild themselves (progress starts empty; covers regenerate
  from the EPUB on next request) the same way a missing Edition sidecar does.
- The reader depends on the exact filename layout `grimoire sync` already
  produces; a change to `cmd/sync.go`'s `sanitize()` or the platform slug set
  would need `internal/reader/catalog.go` and `internal/reader/id.go` updated
  in lockstep (the allow-list in `id.go` is intentionally explicit, not
  derived, for that reason).
- Running the reader beyond localhost — a reverse proxy, a Tailscale-exposed
  host, etc. — is unsupported today: the server has no auth to protect it,
  and doing so is the user's own explicit choice to make outside grimoire,
  not something this ADR endorses.
