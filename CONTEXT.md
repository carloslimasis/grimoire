# Grimoire — Domain Glossary

## Grimoire
The CLI tool. Downloads ebooks from supported Platforms into the Local Library.

## Platform
One of the four supported ebook stores: Manning, Pragprog, Casa do Código, Humble Bundle. Each Platform has its own authentication mechanism and scraping strategy.

## Library
The set of books a user has purchased on a given Platform. Grimoire reads the Library to determine what to sync.

## Sync
The operation of downloading all books from a Platform's Library that are not already present on disk. Skips existing files by default; `--force` re-downloads everything.

## Order Key
Humble Bundle-specific. A stable URL token tied to a bundle purchase, visible in the URL `humblebundle.com/downloads?key=<token>`. Identifies which bundle to fetch via the order API. Order Keys are account-scoped — a key can only be accessed by the account that purchased the bundle.

## Session Cookie
Humble Bundle-specific. The `_simpleauth_sess` HTTP cookie that authenticates order API calls. The user copies its value once from their browser's DevTools (Application → Cookies → `_simpleauth_sess` under `humblebundle.com`) and pastes it into `credentials.toml` under `[humble_bundle] session_cookie`. The cookie typically lasts months. When expired, the order API returns 401 and grimoire prints a clear message instructing the user to refresh it. Must come from the email+password account (not a Google/Facebook OAuth session), which may be a separate account even for the same email address.

## Credentials
Per-platform authentication data split between two stores: sensitive values (passwords, Casa do Código order number, Humble Bundle session cookie) are kept in the **OS keychain** under the service name `grimoire` (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows); non-sensitive identifiers (emails, Humble Bundle order keys) live in `~/.config/grimoire/credentials.toml` (mode 0600). On read the toml is the fallback — any value missing from the keychain is taken from the file, so legacy plain-text setups keep working. On write, sensitive fields are sent to the keychain and only fall back to the file when the keychain backend is unavailable (e.g., headless SSH with no Secret Service running); in that case the wizard names the affected platforms. Manning and Pragprog use email + password. Casa do Código uses email + order number. Humble Bundle uses Order Keys + Session Cookie (see Session Cookie).

## Format Preference
An ordered list of desired ebook formats (e.g., `["epub", "pdf"]`) configured globally in `~/.config/grimoire/config.toml`. Grimoire downloads the first available format from the list for each book.

## Local Library
The on-disk directory at `~/Books/grimoire/{platform}/{title}.{ext}` where synced books are stored. Organized by Platform, flat within each Platform directory.

## Download Retry
On failure, grimoire retries a book download up to 3 times with exponential backoff before skipping it. Failed books are collected and printed as a summary at the end of Sync. Does not abort the Sync.

## Request Delay
A configurable pause between HTTP requests to a Platform, defaulting to 2 seconds. Configured globally in `~/.config/grimoire/config.toml`. Prevents account bans from aggressive scraping.

## Scraping Strategy
The per-Platform mechanism used to discover and download books:
- **Manning**: CAS form login (`login.manning.com/cas/login`) + HTML fragment scraping of `manning.com/dashboard/getLicensesAjax` (returns bare `<tr>` rows, not a full page). Download via `manning.com/dashboard/download?productId=&downloadFormat=`.
- **Pragprog**: Rod headless browser against SendOwl customer portal (`transactions.sendowl.com/customer_accounts/164668`). Login via `POST /customer_accounts/164668/create_session` with fields `customer_session[email]` and `customer_session[password]`; redirect chain ends at `pragprog.com`. Library page embeds order JSON in `#ordersjson[data-orders]` (server-rendered, no AJAX wait needed). Per-order download page at `download_url` lists format links with text `"{format}: {title}"` pointing to `/file?product_id={id}`; these redirect to signed CloudFront URLs that require no auth. Migrated to SendOwl in 2020; no JSON API.
- **Casa do Código**: Rod headless browser against `biblioteca.casadocodigo.com.br/painel`. Login uses email + order number. No public API or known scraper exists.
- **Humble Bundle**: JSON API (`humblebundle.com/api/v1/order/{key}`, requires Session Cookie). Filter `subproducts[].downloads[]` where `platform == "ebook"`, then `download_struct[].url.web`. Session Cookie is supplied by the user via `credentials.toml` — no browser automation, since Humble's anti-bot stack makes scripted login unreliable.
