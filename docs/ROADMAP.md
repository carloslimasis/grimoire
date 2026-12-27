# grimoire — roadmap

Living roadmap for grimoire's evolution. Output of the grill-with-docs session on 2026-06-26.

**Stance:** grimoire is OSS personal scratch-your-own-itch. Features are prioritised for the maintainer's own use first, not adoption metrics. Downloaded files remain plain files on disk — but grimoire also ships an optional desktop app, **Grimoire Reader** (item 10, which replaced the earlier localhost web reader and Docker image of item 9), so those files are actually readable without third-party software. It only reads what Sync downloaded: it never Syncs, logs into a Platform or handles Credentials. This is not a change of stance on Calibre integration, e-reader *sync*, or an OPDS server — those stay rejected below; a local reader for files grimoire already downloaded is a different thing.

**Status legend:** ✅ decided · 🛠 implement next · 🔍 measure first · ⏸ deferred · ❌ rejected

---

## Pursue

### 1. `grimoire doctor` ✅

Read-only health check. Default mode runs HTTP-only checks (Manning CAS login, Humble Bundle library listing — originally a ping on the first order key, reworked for Humble's Nov 2026 redesign, see ADR-0007) in under a second; `--deep` also boots the Rod browser for Pragprog and Casa do Código. Environment checks: Chromium in `$PATH` (warn if missing and a browser-based platform is configured), `credentials.toml` mode 0600 (warn if looser; skipped on Windows). Output is `nginx -t`-style with `[OK]/[FAIL]/[WARN]/[SKIP]` tags; exit 0 when no `[FAIL]`, 1 otherwise. Scriptable as `grimoire doctor && grimoire sync`. *Implemented 2026-06-26.*

### 2. `grimoire status` ✅

Read-only inventory. Prints config/library paths, per-platform book counts, and the newest local file's mtime (approximation of "last sync"). For Humble Bundle, also shows session-cookie presence (and flags a pre-redesign cookie; order keys went away with ADR-0007). Complements `doctor`: doctor answers "is it healthy?", status answers "what do I have?". *Implemented 2026-06-26.*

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

**Status (2026-06-30):** complete (#4). Gated behind `edition_detection` (default off at first; **on by default since 2026-12-20**, after the Sidecar model held up over several releases). The Edition signal turned out to be the `<div class="meap-last-updated">` line in the dashboard rows (only present on MEAP books), not the licenses-API field originally assumed — finished/non-MEAP books have no signal and keep "skip if file exists". Shipped alongside a related change: `formats` now downloads **every** listed format a book offers (was first-available-wins), each with its own Sidecar. See CONTEXT.md `Format Preference`.

### 7. Pragprog parallel page fetches ✅

Pragprog opened one Rod page per order sequentially in `scrapeLibrary` (`internal/platform/pragprog/pragprog.go`). For users with many Pragprog orders, this was the dominant cost of `grimoire sync pragprog`.

**Measurement (2026-07-02, real 3-book library, `--verbose`):** browser launch 2.3s (fixed, one-time) · login 5.5s (fixed, one-time) · download-page fetch loop 5.1s for 3 orders (~1.7s/page). Page-load wait, not Chromium boot, is the per-order cost, and it scales linearly with order count — for a library with dozens of orders the sequential loop would dwarf the fixed launch+login cost.

**Status:** complete. `scrapeLibrary` now fetches up to `maxConcurrentDownloadPages = 3` SendOwl download pages concurrently via a bounded worker pool, preserving the original order for the resulting book list. `--verbose` reports the loop's wall time, per-page average, and concurrency level so future regressions are measurable the same way.

### 8. Quieter default output ✅

Pain reported as "sync is noisy". The original hypothesis was Chromium boot output (occasional `DevTools listening on …`, `[ERROR:bus.cc] Failed to connect to the bus`) leaking onto stdout/stderr.

**Investigation (2026-07-02):** disproven. `go-rod`'s `launcher.New()` sets its process logger to `io.Discard` by default (`lib/launcher/launcher.go`), and `setupCmd` wires the Chromium subprocess's stdout/stderr through that logger — pragprog and casadocodigo never call `.Logger(...)` to override it, so Chromium's console noise is already discarded before it can reach the terminal. Verified empirically: a real `grimoire sync pragprog` run captured with stdout/stderr redirected to separate files produced 0 bytes on stderr.

**Actual source:** grimoire's own UI. `ui.Skip` printed one `– Title` line per already-downloaded book unconditionally (not gated behind `--verbose`, unlike `ui.Step`). On an unattended weekly sync (item 3) of a mature library, that's one line per book, every run, forever — the real "noise". `ui.SyncSummary` already rolls the count into a single `downloaded N skipped M` line, making the itemized listing redundant outside of active debugging.

**Status:** complete. `ui.Skip` (`internal/ui/ui.go`) now checks `Verbose` the same way `ui.Step` does. Default `sync` output for a no-op run is now just the header and the summary line; `--verbose` still prints the per-book detail. Verified end-to-end against the real Pragprog library (all 6 files already on disk): default output dropped from 5 `–` lines to 0, `--verbose` output unchanged.

### 9. Web reader ✅ (retired — replaced by item 10)

A localhost-only web UI (React + Tailwind) for browsing and reading the EPUB/PDF books grimoire has already synced, so they're actually readable without a Calibre-style third-party app. Preceded by an explicit comparison against just using Calibre-Web: rejected because it needs its own imported library (`metadata.db`) rather than reading grimoire's `library_dir` directly, and is a large GPLv3 dependency next to a minimalist Go binary.

- **Catalog:** derived from the filesystem on each scan (`grimoire sync`'s output is the only source of truth), not a persisted index — see ADR-0003.
- **Reading:** `react-reader`/epub.js for EPUB, `react-pdf`/pdf.js for PDF. Whole-book full-text search for both (epub.js has it built in; pdf.js needed a hand-rolled `getTextContent()` walk). Keyboard/swipe page navigation.
- **Progress & covers:** reading position and EPUB cover images cached in `{config.Dir()}/reader-progress.json` / `reader-covers/` — the reader's own bookkeeping, kept out of the Library directory the sidecar ADR already reasoned about. PDF thumbnails render client-side instead (no server-side PDF rasterizer, to keep the CLI's single static `CGO_ENABLED=0` binary).
- **Access:** binds `127.0.0.1` only, **no authentication** — a deliberate v1 boundary (see ADR-0003), not an oversight. Exposing it beyond localhost is a real security-posture change, not a config flag.
- **Distribution:** `grimoire reader` (native, requires building the frontend first — `make reader`) or `docker compose up` (self-contained, embeds the built UI into the binary via `-tags embedweb`). A second goreleaser build id + a published `ghcr.io/carloslimasis/grimoire-reader` multi-arch image ship it without requiring a local Go/Node toolchain.

**Status:** shipped, then retired. The catalog and progress design (ADR-0003) lives on as the desktop Reader's backend; the `grimoire reader` command, the `grimoire-reader` release archive, the Docker image and `docker compose` were removed once item 10 reached parity. Progress saved by the web mode carries over (same config directory).

### 10. Desktop Reader ("Grimoire Reader") ✅

Output of the grill-with-docs session on 2026-12-17, prompted by a hands-on usability review of item 9 (EPUB links/selection blocked by react-reader's swipe overlay, broken code blocks, lost reading positions, filename-derived titles, a weak welcome screen). The Reader becomes a professional, cross-platform **desktop app**, still scoped to reading the Local Library — Sync stays in the CLI. See [ADR-0004](adr/0004-desktop-reader-app.md) and [ADR-0005](adr/0005-foliate-js-epub-engine.md).

- **Shell:** Wails v3, separate `grimoire-reader` binary (the CLI keeps `CGO_ENABLED=0`); reuses `web/` and `internal/reader/`; shares the CLI's `config.toml` and `reader-progress.json`. GitHub Releases only (macOS, Linux, Windows); signing/notarization and package managers later.
- **Engine:** foliate-js (pinned commit) for EPUB and MOBI/AZW3, under a Reader-owned UI; pdf.js stays for PDF.
- **Shelf:** one card per **Book** (formats grouped; progress per file, card shows the last-read one); neutral chrome so covers carry the colour; no card boxes or cropping; a single "Continue reading" row with %; sort/group; real title/author/publisher from the book's own metadata (not external enrichment); accent-insensitive search over title/author/platform. The one-time welcome screen is removed.
- **Reading (v1):** settings panel (font, size, line height, margins, justification, paginated/scroll, single/spread, light/sepia/dark — code legible in every theme); progress bar with chapter/%/time left; own TOC highlighting the current chapter; PDF zoom/fit-width/continuous scroll/outline/highlighted search hits; shortcuts overlay (`?`), fullscreen with auto-hiding controls, footnote popups, image zoom, error states. Typography settings are global; PDF zoom/fit is per book; both persist in `{config.Dir()}/reader-settings.json`.
- **v1.1:** bookmarks, highlights, notes, Markdown export. (Shipped for EPUB/MOBI/AZW3 and PDF. PDF highlights are stored as the selection's boxes in page fractions rather than as text, since the text layer splits passages into separately positioned runs.)
- **Art:** sober UI in the Apple Books/Kindle mould, not a themed skin; identity lives in AI-generated, original painterly epic-fantasy illustrations (genre-only prompts — no Magic: The Gathering references, artists, card frames or symbols) shown only in the Shelf's empty state, the About window, the loading screen and README/release pages — never behind covers or while reading. MIT like the code; AI provenance recorded in `docs/ASSETS.md`. The app icon is a hand-made SVG derived from the illustration's main motif, legible at 16–1024 px.
- **Retires:** `grimoire reader` web mode and `docker compose` once the desktop app reaches parity (done — step 5).

**Progress:** step 1 shipped in #61, step 2 in #62; step 3 in #63 (shell, per-OS CI) and #65 (installers attached to releases). Step 4: the Shelf in #66, the reading settings panel in #67, reading chrome (time left, shortcuts overlay, full screen, footnotes, image zoom) in #68, PDF zoom/fit/continuous scroll/outline/search highlighting in #70. Step 5: web mode and Docker retired; a loopback-only dev server (`make reader-dev`) remains for development and e2e, not distributed. v1.1 (annotations) followed. The art landed last (2026-12-20): the empty Shelf, the About window, the README banner and the final app icon (`docs/ASSETS.md`). The rising-pages piece then replaced the Opening's earlier painted tome (#87, #89), so the loading screen is part of the same set.

**Execution order:** (1) stabilization PR on the current engine (swipe overlay, code/drop-cap CSS, progress saving) → (2) foliate-js + Reader-owned UI, still in the web build with the existing Playwright e2e → (3) Wails v3 shell + per-OS CI builds → (4) v1 features → (5) retire web/Docker. Art runs in parallel.

### 11. Notebooks in Obsidian ✅

Output of the grill-with-docs session on 2026-12-19: the highlights and notes made in the Reader reach the user's Obsidian vault. See [ADR-0008](adr/0008-annotations-to-obsidian-one-way.md); **Notebook** and **Vault Folder** in `CONTEXT.md`.

- **One-way copy:** the Reader stays the owner of every Annotation; editing a Notebook never flows back. No plugin, no running Obsidian: the Reader writes `.md` files straight into the Vault Folder, so iCloud/Obsidian Sync carries them.
- **One Notebook per Book** (all formats together; a section per format only when more than one has highlights). Highlights and their notes only — bookmarks stay in the Reader.
- **File:** `{Vault Folder}/{Title}.md`, ` (Platform)` appended when the name is taken (by another Book or a file of the user's). Frontmatter `title`, `authors`, `publisher`, `platform`, `grimoire_book`, `tags: [book]`, `updated`; each highlight a quote with a stable `^<annotation id>` block ID, then its note; colour ignored.
- **Ownership:** the Reader rewrites only the `%% grimoire:start %%` … `%% grimoire:end %%` region and its own frontmatter keys; refuses to write without intact markers; finds a renamed/moved Notebook by `grimoire_book`; never deletes a file.
- **When:** after every annotations save, and for every missing or stale Notebook when the app starts or the folder is chosen; untouched when nothing changed. A failed write never fails the save — it's shown in the Notes & highlights panel and retried.
- **Setting:** the Vault Folder is chosen with the native folder dialog at the bottom of the Notes & highlights panel (the only panel both readers share), stored in `reader-settings.json`. Copy Markdown / Download .md now give the same Notebook, generated by the backend.
- **Later:** a link from a Notebook back into the Reader (a URL scheme). The block IDs are the annotation IDs, so the Reader can resolve them to a file and location without rewriting the vault.

### 12. Reading UX pass ✅

Output of the grill-with-docs session on 2026-12-19, a UX sweep of the Reader's features. See [ADR-0009](adr/0009-finished-belongs-to-the-book.md); **Finished** in `CONTEXT.md`.

- **Back and forward after a jump** (EPUB and PDF). Jumps are the table of contents, an internal link, a search result, an annotation and the progress bar. Page turns, scrolling and footnote popups are not jumps. A "Back to …" control appears after a jump. Keys: `Alt+←` / `Alt+→`, `⌘[` / `⌘]` on macOS. History lasts while the book is open.
- **Seekable progress bar.** Click or drag it to move. While dragging, a tooltip shows the chapter (EPUB) or page (PDF); the book moves only on release. The EPUB bar marks where chapters begin.
- **Finished.** A Book state, not a file state (ADR-0009).
  - Set on reaching the last page, with a "Marked as finished · Undo" notice, or by hand from a `⋯` menu on the Shelf card or in the reader.
  - Stays set through rereads until unmarked.
  - A Finished Book leaves Continue reading but stays on the Shelf with a badge. The Shelf gets an All / Unread / Finished filter.
  - Notebooks carry `finished: YYYY-MM-DD` in their frontmatter.
- **The Shelf remembers its view.** Sort and grouping persist in `reader-settings.json`. Filters and the search text don't, because a forgotten filter hides books.
- **The desktop window remembers** its size, position and maximised state.
- **PDF pages follow the theme.** Dark inverts the page with a hue rotation so images keep their colours; sepia tints it. A per-book switch turns it off, saved with the PDF's zoom and layout.
- **Out of scope** (decided, not forgotten):
  - A cross-book annotations view. Notebooks in Obsidian cover it (item 11).
  - Dictionary lookup and read-aloud. Every OS has its own API, and an offline pt/en dictionary is a project of its own.
  - Reading goals, streaks and statistics. The time-left estimate covers the practical need.

**Execution order:** (1) navigation history and seekable bar, then (2) Finished, then (3) the Shelf's remembered view and the remembered window, then (4) PDF pages in dark and sepia.

**Progress:** (1) shipped in #95, (2) in #97, (3) in #98, and (4) closes the item.

### 13. Reader visual redesign ✅

Designed in Google Stitch on 2026-12-26 with the Reader's own palette and typefaces, then approved by the maintainer. The covers and the page are the interface; the chrome recedes.

- **Reading.** The header and footer take the page's colours and lose their edges. The header keeps what is used while reading: contents, search, appearance, bookmark, notes. Dark mode, full screen, the shortcuts list and Finished live in the `⋯` menu. The page-turn buttons become faint chevrons in the margins, and a bookmarked page wears a gold ribbon.
- **Appearance.** The reading settings dock beside the text instead of covering it, so a change is seen as it's made.
- **Shelf.** The book read last leads the page, with its chapter and a Continue button. One line of quiet controls replaces the row of chips and the three selects; format and grouping sit behind "Filter". A card shows its formats and `⋯` menu on hover or keyboard focus.
- **Not taken from the design:** the shadow between two facing pages (it read as a stain, above all on the light page).

- **Behind the Shelf:** the reader saves the chapter and the minutes left in it with each position (`chapter`, `chapter_minutes_left` in `reader-progress.json`). A position saved before this, or a book without a table of contents, shows only the percentage.

**Execution order:** (1) reading, then (2) appearance, then (3) the Shelf.

**Progress:** (1) in #106, (2) in #107, and (3) closes the item.

---

## Rejected (do not pursue without new signal)

- **Plugin API** — overkill for personal-OSS scope. New Platforms are added directly in `internal/platform/`.
- **Calibre integration / e-reader sync / OPDS server / metadata enrichment** — out of scope; files sit on disk, opened directly by the reader.
- **Resume interrupted downloads via HTTP Range** — no reported pain.
- **Search / list / grep over local library** — `find` and `ls` solve it.
- **`grimoire install-schedule` helper (multi-OS)** — single-user setup runs once; doc is enough. Package managers are the right scope for one-step install.
- **Edition Detection for Pragprog/CdC/HB on v1** — structure designed to extend (see ADR-0002), but no current pain. Adding when the second platform's update pattern becomes a real annoyance.
- **DRM-heavy platforms (Kindle, Apple Books, Google Play Books)** — incompatible with grimoire's "automate the Download button you already have" stance.
- **Telemetry, dashboard UI** — irrelevant for personal-OSS.
- **Internationalisation of the CLI** — stays English only. The Reader is the one exception: its Interface Language is Brazilian Portuguese or English, following the OS (CONTEXT.md), because it's an app the maintainer reads in every day.

---

## Suggested execution order

Smallest blast radius first; each item independently shippable:

1. **Scheduled Sync** (item 3) — *done 2026-06-27.* Pure doc. No code. Unlocks the "I forget to run it" pain immediately.
2. **`grimoire status`** (item 2) — read-only command, no integration risk.
3. **`grimoire doctor`** (item 1) — read-only command; reuses existing platform clients.
4. **Notification post-Sync** (item 4) — *done 2026-06-27.* Small additive feature; pairs naturally with scheduled sync from step 1.
5. **Leanpub** (item 5) — *done 2026-06-27.* New platform under the existing model; no conceptual change.
6. **Edition Detection** (item 6) — *done 2026-06-30.* Shipped behind `edition_detection = false`; the default flipped to on 2026-12-20, once the sidecar model had held up over several releases. ADR-0002 records the design.
7. **Pragprog parallel page fetches** (item 7) — *done 2026-07-02.* Measured first per this doc's own guidance; page-load wait dominated, so parallelism was worth coding.
8. **Quieter default output** (item 8) — *done 2026-07-02.* Measured first per this doc's own guidance; the Chromium-noise hypothesis was disproven (Rod already discards it), the real source was an ungated per-book skip line.

Every roadmap item is decided; nothing left in "measure or investigate first". Items 9–13 (the Reader) carry their own execution order in their sections; nothing is left open.
