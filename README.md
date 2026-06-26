# grimoire

A CLI to download your purchased ebooks from Manning, Pragprog, Casa do Código, and Humble Bundle into a local library.

Built with Go and [Charmbracelet](https://github.com/charmbracelet) tools.

## Requirements

- Go 1.25+
- Chromium or Google Chrome (used by the Pragprog and Casa do Código scrapers via [Rod](https://github.com/go-rod/rod))

## Installation

**Pre-built binaries** (recommended — Linux, macOS, Windows; amd64 and arm64) are attached to each [GitHub release](https://github.com/carloslimasis/grimoire/releases). Download the archive for your OS/arch, extract, and move `grimoire` somewhere on your `$PATH`.

**From source:**

```sh
go install github.com/carloslimasis/grimoire@latest
```

or:

```sh
git clone https://github.com/carloslimasis/grimoire
cd grimoire
make build
```

## First-time setup

After installing (see above), the rest is one wizard run plus a quick verification.

### 1. Gather what you'll need

The wizard prompts platform by platform; you can leave any prompt blank to skip a platform you don't use.

| Platform | What to have ready |
|---|---|
| **Manning** | The email + password you use to log into manning.com. |
| **Pragprog** | The email + password you use to log into pragprog.com. |
| **Casa do Código** | Your email + the **order number from your first purchase** (it acts as the password, and can be changed later from the library portal at `biblioteca.casadocodigo.com.br/painel`). |
| **Humble Bundle** | One **order key** per bundle, plus the `_simpleauth_sess` **session cookie**. See below. |

**Humble Bundle order keys** — open `humblebundle.com/home/orders` while logged in. Click into each bundle you want to sync; the URL becomes `…/downloads?key=AbCdEfGhIjKlMnOp`. That `AbCdEfGhIjKlMnOp` is one order key. Repeat for each bundle.

**Humble Bundle session cookie** — log in to `humblebundle.com` in your browser, open DevTools (F12), go to **Application → Cookies → `https://www.humblebundle.com`**, and copy the value of `_simpleauth_sess`. The cookie typically lasts months, so this is a rare step. When it expires you'll see a clear 401 error from grimoire and just re-do this one step.

### 2. Run the wizard

```sh
grimoire config set-credentials
```

On a desktop session this is the only command you need — the wizard walks through every platform. Sensitive values (passwords, the Casa do Código order number, the Humble Bundle session cookie) go to your **OS keychain** under the service name `grimoire`:

- **Linux**: Secret Service (GNOME Keyring / KWallet). Your desktop session usually unlocks it at login; if not, you'll see a one-time unlock prompt.
- **macOS**: Keychain.
- **Windows**: Credential Manager.

Non-sensitive identifiers (emails, Humble Bundle order keys) go to `~/.config/grimoire/credentials.toml` (mode 0600). If the keychain isn't available — e.g., a headless SSH session — the wizard prints a warning and falls back to writing those secrets in `credentials.toml` as plain text.

> Already had credentials in plain-text `credentials.toml` from an earlier version? Run `grimoire config migrate-to-keychain` once to move them.

### 3. Verify

```sh
grimoire config show          # what's configured
grimoire list manning         # confirms a real login without downloading
```

### 4. Download

```sh
grimoire sync                          # everything from every configured platform
grimoire sync manning                  # one platform only
grimoire sync humble-bundle --force    # re-download even if files exist
```

Books land at `~/Books/grimoire/{platform}/{title}.{ext}` by default. Already-downloaded books are skipped unless you pass `--force`. Failed downloads are retried up to 3× with exponential backoff and reported in a summary at the end — the sync doesn't abort.

## Commands

### `grimoire sync [platform]`

Downloads all purchased ebooks that are not already on disk. Platforms: `manning`, `pragprog`, `casa-do-codigo`, `humble-bundle`.

```sh
grimoire sync                   # all configured platforms
grimoire sync manning           # one platform only
grimoire sync humble-bundle --force  # re-download even if files exist
```

**Flags**

| Flag | Description |
|------|-------------|
| `--force` | Re-download books that already exist on disk |

### `grimoire list [platform]`

Lists your purchased ebooks and their available formats without downloading.

```sh
grimoire list
grimoire list pragprog
grimoire list --verbose          # show step-by-step progress (debug)
```

### `grimoire config set-credentials`

Interactive prompt to set login credentials for each platform. Sensitive values (passwords, the Casa do Código order number, the Humble Bundle session cookie) are stored in your **OS keychain** under the service name `grimoire` — Secret Service on Linux (GNOME Keyring / KWallet), Keychain on macOS, Credential Manager on Windows. Non-sensitive identifiers (emails, Humble Bundle order keys) are written to `~/.config/grimoire/credentials.toml` (mode 0600).

If the keychain isn't available (headless SSH session without a running Secret Service, etc.), secrets are written to `credentials.toml` as a fallback and the wizard prints a warning naming the platforms that fell back. Existing plain-text credentials in `credentials.toml` continue to work as a fallback on read — you can opt in to the keychain at any time by re-running `set-credentials`.

### `grimoire config show`

Prints current configuration and which platforms are configured (credentials are not shown in full).

### `grimoire --version`

Prints the build version. Populated at build time from `git describe`; `dev` when built without `make`.

### `grimoire config migrate-to-keychain`

One-shot helper for users upgrading from an older grimoire that stored secrets in plain text. Reads the existing `credentials.toml`, writes the sensitive fields into the OS keychain, and rewrites the file with those fields blanked out. Safe to re-run; non-secret identifiers (emails, order keys) are untouched.

## Configuration

grimoire reads two files from its config directory, resolved per-OS via `os.UserConfigDir()`:

| OS | Config dir |
|---|---|
| Linux | `~/.config/grimoire/` |
| macOS | `~/Library/Application Support/grimoire/` |
| Windows | `%APPDATA%\grimoire\` |

Paths in this README are written in Unix form for brevity; substitute the corresponding location on your OS. On Windows the binary is `grimoire.exe`.

Inside that directory:

### `config.toml`

```toml
# Preferred formats, tried in order. First available wins.
formats = ["epub", "pdf"]

# Where books are saved: {library_dir}/{platform}/{title}.{ext}
library_dir = "/home/you/Books/grimoire"

# Seconds to wait between requests to each platform.
delay_between_requests_seconds = 2
```

All fields are optional — the values above are the defaults.

### `credentials.toml` (mode 0600)

You can edit this file directly instead of using `set-credentials`. When the wizard is used, secret values (passwords, the Casa do Código order number, the Humble Bundle session cookie) are stored in the OS keychain and the corresponding fields below are left blank. Plain-text values in this file still work — they are read as a fallback when the keychain has no matching entry.

```toml
[manning]
email    = "you@example.com"
password = "yourpassword"

[pragprog]
email    = "you@example.com"
password = "yourpassword"

[casa_do_codigo]
email        = "you@example.com"
order_number = "12345"   # your first purchase order number (acts as password)

[humble_bundle]
# Add one key per bundle. Find these in your Humble Bundle purchase emails
# or at humblebundle.com/home/orders — each order has a unique key in the URL.
order_keys = [
  "AbCdEfGhIjKlMnOp",
  "QrStUvWxYz123456",
]
# Log in to humblebundle.com in your browser, then in DevTools → Application
# → Cookies copy the value of `_simpleauth_sess`. The cookie typically lasts
# months, so this is a rare manual step. grimoire fails with a clear 401
# message when it expires.
session_cookie = "eyJ1c2VyX2lkIj..."
```

## Local library layout

```
~/Books/grimoire/
├── manning/
│   ├── The_Go_Programming_Language.epub
│   └── Designing_Data-Intensive_Applications.pdf
├── pragprog/
│   └── Programming_Elixir.epub
├── casa-do-codigo/
│   └── Desbravando_Solo.epub
└── humble-bundle/
    ├── Learning_Go.epub
    └── Cloud_Native_Go.pdf
```

## Platform notes

### Manning

Authenticates via Manning's CAS SSO at `login.manning.com`. Scrapes the dashboard HTML to find your purchased books and their product IDs. Downloads are direct GETs with your session cookie — no bearer token needed.

### Pragprog

Pragprog migrated to [SendOwl](https://www.sendowl.com/) in 2020. The customer portal at `transactions.sendowl.com/customer_accounts/164668` is JavaScript-rendered, so grimoire uses a headless Chromium browser (Rod) to log in and scrape download links.

### Casa do Código

The library lives at `biblioteca.casadocodigo.com.br` (separate from the Shopify storefront). Login uses your **email** and your **order number** from your first purchase as the password (you can change it on the portal). grimoire uses Rod for browser automation here too.

### Humble Bundle

Uses the Humble Bundle order API (`humblebundle.com/api/v1/order/{key}`). The API requires the `_simpleauth_sess` session cookie, which you copy once from your browser into `credentials.toml` — no browser automation, since Humble's anti-bot stack makes scripted login unreliable. grimoire filters to `platform == "ebook"` items only and downloads from the signed CDN URLs in `download_struct[].url.web`. When the cookie expires, the API returns 401 and grimoire prints a clear message to refresh it.

## Sync behaviour

- **Skip by default**: if a file already exists at the destination path, it is skipped.
- **`--force`**: re-downloads everything regardless.
- **Retry**: each failed download is retried up to 3 times with exponential backoff (2s, 4s, 8s). If all retries fail, the book is skipped and reported in a failure summary at the end — the rest of the sync continues.
- **Rate limiting**: a configurable delay (default 2s) is applied between requests to each platform to avoid triggering bot detection.

## Caveats

- **Personal use only.** grimoire authenticates as you and downloads files tied to your own purchasing account. It does not bypass DRM, does not circumvent anti-fraud measures, and does not access content you have not purchased. Use it the way you would use the "Download" button on each store's website — just scripted.

## License

[MIT](LICENSE) — © 2026 Carlos Lima.
- **Selector fragility.** The Pragprog (SendOwl) and Casa do Código scrapers depend on DOM structure that is not publicly documented. If either platform redesigns their portal, the selectors may need updating. Manning's selectors are validated against a known working tool; Humble Bundle uses a stable JSON API.
- **Chromium dependency.** Rod downloads Chromium automatically on first run if it isn't found. This adds ~150MB to your disk on first use.
