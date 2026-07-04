# grimoire — roadmap

Living roadmap for grimoire's evolution. Output of the grill-with-docs session on 2026-06-26.

**Stance:** grimoire is OSS personal scratch-your-own-itch. Features are prioritised for the maintainer's own use first, not adoption metrics. Downstream workflow is *files just sit on disk* — no Calibre, no e-reader sync, no OPDS server.

**Status legend:** ✅ decided · 🛠 implement next · 🔍 measure first · ⏸ deferred · ❌ rejected

---

## Pursue

### 1. `grimoire doctor` ✅

Read-only health check. Default mode runs HTTP-only checks (Manning CAS login, Humble Bundle ping on the first order key) in under a second; `--deep` also boots the Rod browser for Pragprog and Casa do Código. Environment checks: Chromium in `$PATH` (warn if missing and a browser-based platform is configured), `credentials.toml` mode 0600 (warn if looser; skipped on Windows). Output is `nginx -t`-style with `[OK]/[FAIL]/[WARN]/[SKIP]` tags; exit 0 when no `[FAIL]`, 1 otherwise. Scriptable as `grimoire doctor && grimoire sync`. *Implemented 2026-06-26.*

### 2. `grimoire status` ✅

Read-only inventory. Prints config/library paths, per-platform book counts, and the newest local file's mtime (approximation of "last sync"). For Humble Bundle, also shows order-key count and session-cookie presence. Complements `doctor`: doctor answers "is it healthy?", status answers "what do I have?". *Implemented 2026-06-26.*

### 3. Scheduled Sync ✅

Doc-only. New section in README ("Running on a schedule") after First-time setup, before Commands. Recommends **weekly cadence** via `systemd --user` timer; copy-paste templates for macOS (`launchd`) and Windows (Task Scheduler) included for completeness. No `grimoire install-schedule` helper — package managers (brew, AUR) are the right place to automate that downstream. *Documented 2026-06-27.*

### 4. Notification post-Sync ✅

When Sync finishes, POST a one-line summary to a notification channel. Default channel: **ntfy.sh** (zero setup, just pick a topic). The channel is configured by URL (`[notifications] channel = "<url>"`) so future Pushover/Telegram/email backends slot in without breaking config. Quiet runs (nothing downloaded, nothing failed) send at *low* priority so the user can silence weekly ticks without losing the loud ones that report new books or failures. Channel-side failures never fail the Sync — a local warning prints and the run proceeds. *Implemented 2026-06-27.*

### 5. Leanpub as a 5th Platform ✅

HTTP client + HTML scrape against `leanpub.com/library`. Authentication is **cookie-paste** (the Humble Bundle pattern) because the sign-in form is reCAPTCHA-protected and Leanpub's API is author-only. Credentials are a single `cookie` string copied from the user's authenticated browser session, stored in the OS keychain. No Edition tracking on v1. See CONTEXT.md `Leanpub Cookie`.

**Pivot from the grilling session (2026-06-26):** the original recommendation was the Manning HTTP+HTML pattern with form login + email/password. Reconnaissance against the live site revealed Leanpub migrated to a Remix SPA whose login form carries a `g-recaptcha-response` field, ruling out scripted login. The cookie-paste pattern is the same one we adopted for Humble Bundle for the same reason.

**Status (2026-06-27):** complete. Discovery walks the React Router SSR stream embedded in `/library` (`window.__reactRouterContext.streamController.enqueue("…")` — a deduplicated turbo-stream-ish payload, decoder in `internal/platform/leanpub/leanpub.go`). Download is a two-step flow because the `/library` loader data does not carry signed URLs: per-book `/library/books/<gid>` is fetched lazily, and the `/s/<TOKEN>.<format>` link is regex-extracted (regex accepts both the legacy 32-char uppercase-hex token and the newer base64url-style token). Verified end-to-end against a 14-book real library. `--verbose` dumps `/library` and per-book detail pages under `os.TempDir()` for forensics when Leanpub changes shape again.

**Out of scope:** Leanpub Pro subscription model (different domain — would treat books as transient access, breaking the existing `Library` definition).

### 6. Edition Detection (Manning-only) ✅

The conceptually-new feature. Sync gains the ability to detect when a book on disk is an older Edition than the Platform's current one and react per the configured Update Policy.

- **Scope v1:** Manning only. Pragprog/Casa do Código/Humble Bundle remain "skip if file exists" (no regression).
- **Edition signal:** Manning licenses-API `lastUpdated` timestamp per book.
- **Storage:** Sidecar JSON in `.grimoire/{Title.ext}.json` under each Platform directory. See ADR-0002 for the trade-offs vs central index / mtime / xattr.
- **Update Policy:** `overwrite` (default), `report-only`, `keep-both`. See CONTEXT.md `Update Policy`.
- **CONTEXT.md terms:** `Edition`, `Update Policy`, `Sidecar`. `Sync` was refined to reflect the new semantics.

**Status (2026-06-30):** complete (#4). Gated behind `edition_detection` (default off). The Edition signal turned out to be the `<div class="meap-last-updated">` line in the dashboard rows (only present on MEAP books), not the licenses-API field originally assumed — finished/non-MEAP books have no signal and keep "skip if file exists". Shipped alongside a related change: `formats` now downloads **every** listed format a book offers (was first-available-wins), each with its own Sidecar. See CONTEXT.md `Format Preference`.

### 7. Pragprog parallel page fetches ✅

Pragprog opened one Rod page per order sequentially in `scrapeLibrary` (`internal/platform/pragprog/pragprog.go`). For users with many Pragprog orders, this was the dominant cost of `grimoire sync pragprog`.

**Measurement (2026-07-02, real 3-book library, `--verbose`):** browser launch 2.3s (fixed, one-time) · login 5.5s (fixed, one-time) · download-page fetch loop 5.1s for 3 orders (~1.7s/page). Page-load wait, not Chromium boot, is the per-order cost, and it scales linearly with order count — for a library with dozens of orders the sequential loop would dwarf the fixed launch+login cost.

**Status:** complete. `scrapeLibrary` now fetches up to `maxConcurrentDownloadPages = 3` SendOwl download pages concurrently via a bounded worker pool, preserving the original order for the resulting book list. `--verbose` reports the loop's wall time, per-page average, and concurrency level so future regressions are measurable the same way.

### 8. Quieter default output ✅

Pain reported as "sync is noisy". The original hypothesis was Chromium boot output (occasional `DevTools listening on …`, `[ERROR:bus.cc] Failed to connect to the bus`) leaking onto stdout/stderr.

**Investigation (2026-07-02):** disproven. `go-rod`'s `launcher.New()` sets its process logger to `io.Discard` by default (`lib/launcher/launcher.go`), and `setupCmd` wires the Chromium subprocess's stdout/stderr through that logger — pragprog and casadocodigo never call `.Logger(...)` to override it, so Chromium's console noise is already discarded before it can reach the terminal. Verified empirically: a real `grimoire sync pragprog` run captured with stdout/stderr redirected to separate files produced 0 bytes on stderr.

**Actual source:** grimoire's own UI. `ui.Skip` printed one `– Title` line per already-downloaded book unconditionally (not gated behind `--verbose`, unlike `ui.Step`). On an unattended weekly sync (item 3) of a mature library, that's one line per book, every run, forever — the real "noise". `ui.SyncSummary` already rolls the count into a single `downloaded N skipped M` line, making the itemized listing redundant outside of active debugging.

**Status:** complete. `ui.Skip` (`internal/ui/ui.go`) now checks `Verbose` the same way `ui.Step` does. Default `sync` output for a no-op run is now just the header and the summary line; `--verbose` still prints the per-book detail. Verified end-to-end against the real Pragprog library (all 6 files already on disk): default output dropped from 5 `–` lines to 0, `--verbose` output unchanged.

### 9. Local RAG search over the library ✅

Semantic search and question-answering over the *contents* of the downloaded
books — distinct from the file-name search rejected below. `grimoire index`
extracts text (EPUB first), chunks it, and embeds it into a local vector index;
`grimoire search` returns the most relevant passages (retrieval only), and
`grimoire ask` has a local LLM answer from them with citations.

- **Fully local/offline:** all inference runs against a local **Ollama** server
  (embeddings + generation) — no API keys, nothing leaves the machine. Ollama is
  an optional dependency; the rest of grimoire works without it.
- **Storage:** pure-Go embedded vector store ([chromem-go](https://github.com/philippgille/chromem-go)),
  no CGo or external service. Index lives in `{config dir}/index`, separate from
  the books, with a `manifest.json` for incremental re-indexing (size+mtime
  signature per book, prunes deleted books) — the Sidecar idea applied to the
  index.
- **Config:** new `[rag]` block (`ollama_url`, `embed_model`, `gen_model`,
  `index_dir`, `top_k`).
- **CONTEXT.md terms:** `Index`, `Chunk`, `Embedding`, `Retrieval`. Design in
  ADR-0003.
- **Deferred:** PDF extraction (EPUB only for now — PDFs are skipped); an
  optional higher-quality cloud generation backend (the generation step is kept
  behind a seam); optional BM25/hybrid keyword search.

---

## Rejected (do not pursue without new signal)

- **Plugin API** — overkill for personal-OSS scope. New Platforms are added directly in `internal/platform/`.
- **Calibre integration / e-reader sync / OPDS server / metadata enrichment** — out of scope; files sit on disk, opened directly by the reader.
- **Resume interrupted downloads via HTTP Range** — no reported pain.
- **Search / grep over local library *by file name*** — `find` and `ls` solve it. (Note: *content* search is a different capability — now pursued as item 9 below.)
- **`grimoire install-schedule` helper (multi-OS)** — single-user setup runs once; doc is enough. Package managers are the right scope for one-step install.
- **Edition Detection for Pragprog/CdC/HB on v1** — structure designed to extend (see ADR-0002), but no current pain. Adding when the second platform's update pattern becomes a real annoyance.
- **DRM-heavy platforms (Kindle, Apple Books, Google Play Books)** — incompatible with grimoire's "automate the Download button you already have" stance.
- **Internationalisation, telemetry, dashboard UI** — irrelevant for personal-OSS.

---

## Suggested execution order

Smallest blast radius first; each item independently shippable:

1. **Scheduled Sync** (item 3) — *done 2026-06-27.* Pure doc. No code. Unlocks the "I forget to run it" pain immediately.
2. **`grimoire status`** (item 2) — read-only command, no integration risk.
3. **`grimoire doctor`** (item 1) — read-only command; reuses existing platform clients.
4. **Notification post-Sync** (item 4) — *done 2026-06-27.* Small additive feature; pairs naturally with scheduled sync from step 1.
5. **Leanpub** (item 5) — *done 2026-06-27.* New platform under the existing model; no conceptual change.
6. **Edition Detection** (item 6) — *done 2026-06-30.* Shipped behind `edition_detection = false`; validate the sidecar model over a release or two before flipping the default. ADR-0002 records the design.
7. **Pragprog parallel page fetches** (item 7) — *done 2026-07-02.* Measured first per this doc's own guidance; page-load wait dominated, so parallelism was worth coding.
8. **Quieter default output** (item 8) — *done 2026-07-02.* Measured first per this doc's own guidance; the Chromium-noise hypothesis was disproven (Rod already discards it), the real source was an ungated per-book skip line.

All roadmap items are now decided or shipped; nothing left in "measure or investigate first".
