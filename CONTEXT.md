# Grimoire — Domain Glossary

## Grimoire
The CLI tool. Downloads ebooks from supported Platforms into the Local Library.

## Platform
One of the supported ebook stores. Currently five: Manning, Pragprog, Casa do Código, Humble Bundle, Leanpub. Each Platform has its own authentication mechanism and Scraping Strategy, and a **Platform Name** that identifies it on the command line.
_Avoid_: store, loja (in the CLI and code)
pt-BR (Interface Language): **Loja**

## Platform Name
The short, lowercase name of a **Platform** typed on the command line — `manning`, `pragprog`, `casa-do-codigo`, `humble-bundle`, `leanpub`. The same names are accepted everywhere a command targets one Platform; matching ignores case, and there are no aliases.
_Avoid_: slug, id, key

## Library
The set of books a user has purchased on a given Platform. Grimoire reads the Library to determine what to sync.

## Sync
The operation of downloading every book in a Platform's Library that is either missing from the Local Library or whose recorded Edition is older than the Platform's current one. When a newer Edition is detected, the configured Update Policy decides what happens. `--force` re-downloads everything regardless of Edition.

## Edition
The specific revision of a book at a point in time on a Platform. The same logical book can have multiple Editions over its lifetime — Manning books especially evolve through MEAP increments and post-release updates. Each Edition is identified by a Platform-supplied signal (today: the "last updated" date Manning shows for MEAP books; finished books and other Platforms have none yet). Grimoire records the Edition it downloaded so a later Sync can detect whether a newer Edition exists upstream.

## Update Policy
What Sync does when it finds a newer Edition of a book already present in the Local Library. Configured globally in `~/.config/grimoire/config.toml`:
- `overwrite` (default) — re-downloads the book, replacing the local file atomically; the run summary lists it under "updated".
- `report-only` — leaves the local file untouched; the summary lists it under "update available".
- `keep-both` — renames the existing file with a date suffix (`Title.YYYY-MM-DD.epub`) and downloads the new Edition as the canonical name. Accumulates disk usage; intended for users who want history.

## Sidecar
A small JSON file recording the Edition of one book in the Local Library. Lives in a hidden `.grimoire/` subdirectory inside each Platform's Library directory, named after the book file (`Title.epub.json`). Records the Edition signal observed at download time so a later Sync can detect upstream changes. Only Platforms that expose an Edition signal write Sidecars; the rest never create the `.grimoire/` subdir. See ADR-0002.

## Purchase
Humble Bundle-specific. One entry of the user's Humble library (a bundle, a store order, a Choice month), listed under `bundleItems` on `/home/library` and opened at `/home/library/<id>`. A Purchase holds products; the DRM-free ebook products become Books, identified as `<purchase id>:<product id>`. Replaces the **Order Key** of the pre-November-2026 site, which the user had to collect by hand — Purchases are discovered from the library, so `order_keys` is obsolete and ignored.

## Session Cookie
Humble Bundle-specific. The Ory session cookie, named `ory_session_<suffix>` (the suffix varies per account), that authenticates every request to the rebuilt site. The user copies it once from their browser's DevTools (Application → Cookies under `humblebundle.com`) **as `name=value`** into `[humble_bundle] session_cookie`; it is sent verbatim and stored in the OS keychain. It typically lasts months. When expired, Humble does not answer 401: the library comes back as a guest page (no `bundleItems`) or redirects to the login host, and grimoire reports the session as expired. A bare value (the old `_simpleauth_sess` shape) is rejected with a hint. See ADR-0007.

## Leanpub Cookie
Leanpub-specific. A raw cookie header string copied verbatim from the user's authenticated browser session, of the form `name1=value1; name2=value2; ...` — usually a single session cookie plus whatever supporting cookies Leanpub's Remix runtime sets. The user lands on `leanpub.com/library` while logged in, opens DevTools → Application → Cookies → `leanpub.com`, and copies the relevant cookies (or uses "Copy as cURL" and extracts the `cookie:` header) into `credentials.toml` under `[leanpub] cookie`. Stored in the OS keychain. When expired, the library URL responds with a 302 to `/sign_in` and grimoire prints a clear refresh message. The cookie-paste model is chosen over scripted login because Leanpub's sign-in form is protected by reCAPTCHA, and over the Leanpub API because that API is author-only.

## Credentials
Per-platform authentication data split between two stores: sensitive values (passwords, Casa do Código order number, Humble Bundle session cookie, Leanpub cookie) are kept in the **OS keychain** under the service name `grimoire` (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows); non-sensitive identifiers (emails) live in `~/.config/grimoire/credentials.toml` (mode 0600). On read the toml is the fallback — any value missing from the keychain is taken from the file, so legacy plain-text setups keep working. On write, sensitive fields are sent to the keychain and only fall back to the file when the keychain backend is unavailable (e.g., headless SSH with no Secret Service running); in that case the wizard names the affected platforms. Manning and Pragprog use email + password. Casa do Código uses email + order number. Humble Bundle uses a Session Cookie alone (see Session Cookie). Leanpub uses a single browser-copied cookie string (see Leanpub Cookie).

## Format Preference
A list of desired ebook formats (e.g., `["epub", "pdf"]`) configured globally in `~/.config/grimoire/config.toml`. Grimoire downloads every listed format a book offers — so `["epub", "pdf"]` fetches both files when both exist. List a single format (e.g. `["epub"]`) to keep one file per book. Order is cosmetic: it only sets the sequence files are fetched in.

## Local Library
The on-disk directory at `~/Books/grimoire/{platform}/{title}.{ext}` where synced books are stored. Organized by Platform, flat within each Platform directory.
pt-BR (Interface Language): **Biblioteca local**

## Reader
The grimoire app for reading the books in the Local Library. It only reads what Sync already downloaded — it never Syncs, logs into a Platform, or handles Credentials. See ADR-0004.
_Avoid_: viewer, web reader, reader app

## Book
One title from one Platform as it exists in the Local Library: one or more files, at most one per format (e.g. `Kubernetes in Action.epub` and `.pdf`). Reading progress belongs to each file, not to the Book; the Book shows the progress of the file read last.
_Avoid_: file, title, edition (an **Edition** is a revision over time, not a format)
pt-BR (Interface Language): **Livro**

## Finished
The state of a **Book** the user has read to the end at least once. Belongs to the Book, not to a file: finishing any one of its formats finishes it. Set when the reader reaches the last page, or by hand; it stays until the user unmarks it, rereading included. A Finished Book leaves Continue reading but stays on the **Shelf**.
_Avoid_: read, done, completed
pt-BR (Interface Language): **Lido**

## Shelf
The Reader's home screen: one entry per **Book** in the Local Library, with the ones in progress first. Not to be confused with a Platform's **Library** (what the user bought there).
_Avoid_: library page, home, bookshelf
pt-BR (Interface Language): **Estante**

## Interface Language
The language of the Reader's own text (labels, buttons, messages, dates and numbers): Brazilian Portuguese or English. By default it follows the operating system's language, falling back to English. Never the language of a **Book**: the Reader doesn't translate or change book content. Grimoire, the CLI, is English only. Every glossary term shown in the Reader has exactly one pt-BR name, given in its entry.
_Avoid_: locale, language (alone, ambiguous with a Book's language), translation

## Opening
The Reader's brief arcane intro — a grimoire coming to life — shown when the Reader starts, before handing over to the **Shelf**. Skippable, and reduced to a plain fade when the system asks for less motion.
_Avoid_: splash, intro, loading screen, home

## Annotation
A reader's mark in one file of a **Book**: a **bookmark** (a place) or a **highlight** (a passage), either of which can carry a **note** (the reader's own text). Like reading progress, it belongs to the file, not the Book — a location only means something in the format it was taken in. Exportable as Markdown.
_Avoid_: comment, annotation layer
pt-BR (Interface Language): **Anotação**; bookmark **Marcador**, highlight **Destaque**, note **Nota**

## Notebook
The Markdown file holding every highlight and its note from one **Book** (all of its files together), generated by the Reader. Lives in the **Vault Folder**; a delimited region inside it belongs to the Reader and everything outside it to the user. Stays the same Notebook when the user renames or moves it within the Vault Folder. Bookmarks are not part of it. A one-way copy: the **Annotations** stay the source of truth. See ADR-0008.
_Avoid_: export, book note, nota do livro
pt-BR (Interface Language): **Caderno**

## Vault Folder
The folder, inside the user's Obsidian vault, where the Reader keeps the **Notebooks**. Chosen in the Reader; the Reader creates and rewrites files there but never deletes one.
_Avoid_: export dir, obsidian dir
pt-BR (Interface Language): **Pasta do cofre** (Obsidian's own pt-BR word for a vault is *cofre*)

## Download Retry
On failure, grimoire retries a book download up to 3 times with exponential backoff before skipping it. Failed books are collected and printed as a summary at the end of Sync. Does not abort the Sync.

## Request Delay
A configurable pause between HTTP requests to a Platform, defaulting to 2 seconds. Configured globally in `~/.config/grimoire/config.toml`. Prevents account bans from aggressive scraping.

## Notification Channel
An optional outbound channel that receives a one-line summary at the end of every Sync run. Configured under `[notifications] channel = "<url>"` in `~/.config/grimoire/config.toml`; empty (the default) disables notifications. v1 only knows ntfy.sh — the URL is the full topic endpoint and the message body becomes the notification text. The channel is addressed by URL rather than a typed enum so future Pushover/Telegram/email backends slot in without breaking config. Quiet Syncs (nothing downloaded, nothing failed) are sent at the channel's *low* priority so the user can silence weekly ticks without losing the loud ones that report new books or failures. A Notification Channel that fails to accept the POST never fails the Sync — the run prints a local warning and proceeds.

## Scraping Strategy
The per-Platform mechanism used to discover and download books:
- **Manning**: CAS form login (`login.manning.com/cas/login`) + HTML fragment scraping of `manning.com/dashboard/getLicensesAjax` (returns bare `<tr>` rows, not a full page). Download via `manning.com/dashboard/download?productId=&downloadFormat=`.
- **Pragprog**: Rod headless browser against SendOwl customer portal (`transactions.sendowl.com/customer_accounts/164668`). Login via `POST /customer_accounts/164668/create_session` with fields `customer_session[email]` and `customer_session[password]`; redirect chain ends at `pragprog.com`. Library page embeds order JSON in `#ordersjson[data-orders]` (server-rendered, no AJAX wait needed). Per-order download page at `download_url` lists format links with text `"{format}: {title}"` pointing to `/file?product_id={id}`; these redirect to signed CloudFront URLs that require no auth. Migrated to SendOwl in 2020; no JSON API.
- **Casa do Código**: Rod headless browser against `biblioteca.casadocodigo.com.br/painel`. Login uses email + order number. No public API or known scraper exists.
- **Humble Bundle**: HTTP client against the rebuilt Next.js site (the JSON API was removed in November 2026). `/home/library` with `RSC: 1` lists Purchases (`bundleItems`); each `/home/library/<id>` embeds `userLibraryItem` in its `self.__next_f` flight payload. Keep `download_drm_free` entitlements with files under the `ebook` key. Download paths are relative; signed CDN URLs come from the page, the product page, or the `getSignedUrlsForEntitlements` server action (ID found in the JS chunks per run). Session Cookie is supplied by the user — no browser automation, since Humble's anti-bot stack makes scripted login unreliable. See ADR-0007.
- **Leanpub**: HTTP client + HTML scrape against `leanpub.com/library`. Authenticated via the user-supplied Leanpub Cookie injected into a `cookiejar.Jar` for the `leanpub.com` domain. The API is author-only and the sign-in form is reCAPTCHA-protected, so neither programmatic login nor an API token is available. Download URLs are extracted from the library page HTML and require the same cookie jar to fetch.
