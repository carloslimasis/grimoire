# Grimoire — Domain Glossary

## Grimoire
The CLI tool. Downloads ebooks from supported Platforms into the Local Library.

## Platform
One of the supported ebook stores. Currently four: Manning, Pragprog, Casa do Código, Humble Bundle. Leanpub is the planned fifth, authenticating via a manually-copied browser cookie (same shape as Humble Bundle) because the Leanpub sign-in page is reCAPTCHA-protected and the Leanpub API exposes only author-side endpoints — readers cannot list or download their library through it. Each Platform has its own authentication mechanism and Scraping Strategy.

## Library
The set of books a user has purchased on a given Platform. Grimoire reads the Library to determine what to sync.

## Sync
The operation of downloading every book in a Platform's Library that is either missing from the Local Library or whose recorded Edition is older than the Platform's current one. When a newer Edition is detected, the configured Update Policy decides what happens. `--force` re-downloads everything regardless of Edition.

## Edition
The specific revision of a book at a point in time on a Platform. The same logical book can have multiple Editions over its lifetime — Manning books especially evolve through MEAP increments and post-release updates. Each Edition is identified by a Platform-supplied signal (today: the Manning licenses-API `lastUpdated` timestamp; other Platforms may add their own signal later). Grimoire records the Edition it downloaded so a later Sync can detect whether a newer Edition exists upstream.

## Update Policy
What Sync does when it finds a newer Edition of a book already present in the Local Library. Configured globally in `~/.config/grimoire/config.toml`:
- `overwrite` (default) — re-downloads the book, replacing the local file atomically; the run summary lists it under "updated".
- `report-only` — leaves the local file untouched; the summary lists it under "update available".
- `keep-both` — renames the existing file with a date suffix (`Title.YYYY-MM-DD.epub`) and downloads the new Edition as the canonical name. Accumulates disk usage; intended for users who want history.

## Sidecar
A small JSON file recording the Edition of one book in the Local Library. Lives in a hidden `.grimoire/` subdirectory inside each Platform's Library directory, named after the book file (`Title.epub.json`). Records the Edition signal observed at download time so a later Sync can detect upstream changes. Only Platforms that expose an Edition signal write Sidecars; the rest never create the `.grimoire/` subdir. See ADR-0002.

## Order Key
Humble Bundle-specific. A stable URL token tied to a bundle purchase, visible in the URL `humblebundle.com/downloads?key=<token>`. Identifies which bundle to fetch via the order API. Order Keys are account-scoped — a key can only be accessed by the account that purchased the bundle.

## Session Cookie
Humble Bundle-specific. The `_simpleauth_sess` HTTP cookie that authenticates order API calls. The user copies its value once from their browser's DevTools (Application → Cookies → `_simpleauth_sess` under `humblebundle.com`) and pastes it into `credentials.toml` under `[humble_bundle] session_cookie`. The cookie typically lasts months. When expired, the order API returns 401 and grimoire prints a clear message instructing the user to refresh it. Must come from the email+password account (not a Google/Facebook OAuth session), which may be a separate account even for the same email address.

## Leanpub Cookie
Leanpub-specific. A raw cookie header string copied verbatim from the user's authenticated browser session, of the form `name1=value1; name2=value2; ...` — usually a single session cookie plus whatever supporting cookies Leanpub's Remix runtime sets. The user lands on `leanpub.com/library` while logged in, opens DevTools → Application → Cookies → `leanpub.com`, and copies the relevant cookies (or uses "Copy as cURL" and extracts the `cookie:` header) into `credentials.toml` under `[leanpub] cookie`. Stored in the OS keychain. When expired, the library URL responds with a 302 to `/sign_in` and grimoire prints a clear refresh message. The cookie-paste model is chosen over scripted login because Leanpub's sign-in form is protected by reCAPTCHA, and over the Leanpub API because that API is author-only.

## Credentials
Per-platform authentication data split between two stores: sensitive values (passwords, Casa do Código order number, Humble Bundle session cookie, Leanpub cookie) are kept in the **OS keychain** under the service name `grimoire` (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows); non-sensitive identifiers (emails, Humble Bundle order keys) live in `~/.config/grimoire/credentials.toml` (mode 0600). On read the toml is the fallback — any value missing from the keychain is taken from the file, so legacy plain-text setups keep working. On write, sensitive fields are sent to the keychain and only fall back to the file when the keychain backend is unavailable (e.g., headless SSH with no Secret Service running); in that case the wizard names the affected platforms. Manning and Pragprog use email + password. Casa do Código uses email + order number. Humble Bundle uses Order Keys + Session Cookie (see Session Cookie). Leanpub uses a single browser-copied cookie string (see Leanpub Cookie).

## Format Preference
A list of desired ebook formats (e.g., `["epub", "pdf"]`) configured globally in `~/.config/grimoire/config.toml`. Grimoire downloads every listed format a book offers — so `["epub", "pdf"]` fetches both files when both exist. List a single format (e.g. `["epub"]`) to keep one file per book. Order is cosmetic: it only sets the sequence files are fetched in.

## Local Library
The on-disk directory at `~/Books/grimoire/{platform}/{title}.{ext}` where synced books are stored. Organized by Platform, flat within each Platform directory.

## Download Retry
On failure, grimoire retries a book download up to 3 times with exponential backoff before skipping it. Failed books are collected and printed as a summary at the end of Sync. Does not abort the Sync.

## Request Delay
A configurable pause between HTTP requests to a Platform, defaulting to 2 seconds. Configured globally in `~/.config/grimoire/config.toml`. Prevents account bans from aggressive scraping.

## Notification Channel
An optional outbound channel that receives a one-line summary at the end of every Sync run. Configured under `[notifications] channel = "<url>"` in `~/.config/grimoire/config.toml`; empty (the default) disables notifications. v1 only knows ntfy.sh — the URL is the full topic endpoint and the message body becomes the notification text. The channel is addressed by URL rather than a typed enum so future Pushover/Telegram/email backends slot in without breaking config. Quiet Syncs (nothing downloaded, nothing failed) are sent at the channel's *low* priority so the user can silence weekly ticks without losing the loud ones that report new books or failures. A Notification Channel that fails to accept the POST never fails the Sync — the run prints a local warning and proceeds.

## Index
The on-disk vector database built by `grimoire index` from the text of the books in the Local Library. It powers Search and Ask. Lives in a directory (default `{config dir}/index`) separate from the books themselves, so the Local Library stays a clean directory of files. Alongside the vectors sits a small `manifest.json` recording a cheap signature (size + mtime) per indexed book, so a later `index` run only re-extracts and re-embeds books that are new or changed — the same incremental idea as a Sidecar, applied to the index. Books removed from disk are pruned from the Index on the next run. Backed by [chromem-go](https://github.com/philippgille/chromem-go), a pure-Go embedded vector store (no CGo, no server).

## Chunk
One embeddable slice of a book — roughly a section of a chapter. Text extraction yields one titled Section per spine document; each Section is split into overlapping Chunks of ~800 words (~100-word overlap so a passage straddling a boundary is retrievable from either side). Every Chunk carries its book title, platform, and chapter label so a retrieved passage can be cited as `[Title — Chapter]`.

## Embedding
The numeric vector representing a Chunk's (or a query's) meaning, produced by a local Ollama embedding model (default `nomic-embed-text`) via `POST /api/embed`. The same model must embed both the Chunks (at index time) and the query (at search time) for the vectors to be comparable. Similarity between an Embedding and the query is cosine distance, computed by the Index.

## Retrieval
The first half of Ask (and the whole of Search): embed the query, then return the top-K most similar Chunks from the Index (K is the `top_k` config value, default 6). Search stops here and prints the passages. Ask continues by feeding those passages to a local Ollama generation model (default `llama3.2`, via `POST /api/generate`) with an instruction to answer only from them and cite the books — a Retrieval-Augmented Generation (RAG) flow. All inference is local: no API keys, no network beyond `localhost`. See ADR-0003.

## Scraping Strategy
The per-Platform mechanism used to discover and download books:
- **Manning**: CAS form login (`login.manning.com/cas/login`) + HTML fragment scraping of `manning.com/dashboard/getLicensesAjax` (returns bare `<tr>` rows, not a full page). Download via `manning.com/dashboard/download?productId=&downloadFormat=`.
- **Pragprog**: Rod headless browser against SendOwl customer portal (`transactions.sendowl.com/customer_accounts/164668`). Login via `POST /customer_accounts/164668/create_session` with fields `customer_session[email]` and `customer_session[password]`; redirect chain ends at `pragprog.com`. Library page embeds order JSON in `#ordersjson[data-orders]` (server-rendered, no AJAX wait needed). Per-order download page at `download_url` lists format links with text `"{format}: {title}"` pointing to `/file?product_id={id}`; these redirect to signed CloudFront URLs that require no auth. Migrated to SendOwl in 2020; no JSON API.
- **Casa do Código**: Rod headless browser against `biblioteca.casadocodigo.com.br/painel`. Login uses email + order number. No public API or known scraper exists.
- **Humble Bundle**: JSON API (`humblebundle.com/api/v1/order/{key}`, requires Session Cookie). Filter `subproducts[].downloads[]` where `platform == "ebook"`, then `download_struct[].url.web`. Session Cookie is supplied by the user via `credentials.toml` — no browser automation, since Humble's anti-bot stack makes scripted login unreliable.
- **Leanpub**: HTTP client + HTML scrape against `leanpub.com/library`. Authenticated via the user-supplied Leanpub Cookie injected into a `cookiejar.Jar` for the `leanpub.com` domain. The API is author-only and the sign-in form is reCAPTCHA-protected, so neither programmatic login nor an API token is available. Download URLs are extracted from the library page HTML and require the same cookie jar to fetch.
