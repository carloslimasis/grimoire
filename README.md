# grimoire

A CLI to download your purchased ebooks from Manning, Pragprog, Casa do Código, and Humble Bundle into a local library.

Built with Go and [Charmbracelet](https://github.com/charmbracelet) tools.

## Requirements

- Go 1.25+
- Chromium or Google Chrome (used by the Pragprog and Casa do Código scrapers via [Rod](https://github.com/go-rod/rod))
- **Optional:** [Ollama](https://ollama.com) — only needed for the local search / Q&A commands (`index`, `search`, `ask`). Everything else works without it.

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
| **Leanpub** | The full cookie string from your authenticated browser session (similar to Humble Bundle). See below. |

**Humble Bundle order keys** — open `humblebundle.com/home/orders` while logged in. Click into each bundle you want to sync; the URL becomes `…/downloads?key=AbCdEfGhIjKlMnOp`. That `AbCdEfGhIjKlMnOp` is one order key. Repeat for each bundle.

**Humble Bundle session cookie** — log in to `humblebundle.com` in your browser, open DevTools (F12), go to **Application → Cookies → `https://www.humblebundle.com`**, and copy the value of `_simpleauth_sess`. The cookie typically lasts months, so this is a rare step. When it expires you'll see a clear 401 error from grimoire and just re-do this one step.

**Leanpub cookie** — Leanpub's sign-in form is reCAPTCHA-protected and its API is author-only, so grimoire uses the same cookie-paste model as Humble Bundle. Log in to `leanpub.com` in your browser, open DevTools (F12), and either copy each cookie under **Application → Cookies → `leanpub.com`** into a `name=value; name=value; …` string, or right-click the `/library` request in the Network tab and choose **Copy → Copy as cURL** to grab the entire `cookie:` header. Paste the result as `cookie` under `[leanpub]` in `credentials.toml`. The cookie typically lasts months; when it expires `grimoire doctor` reports it and the next sync fails clearly.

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

## Running on a schedule

The easiest way to never miss a new purchase is to let your OS run `grimoire sync` for you. Weekly is the recommended cadence — it catches new bundles and Manning updates with at most a 7-day lag, and stays well below any rate-limit territory on the platforms.

Find the absolute path of your installed binary first:

```sh
which grimoire
```

Use that path in the templates below.

> Scheduled syncs run silently — failures (an expired Humble Bundle session cookie, a Manning credential change) won't reach you unless you check the logs. Pair this with `grimoire doctor` (chained as `grimoire doctor && grimoire sync` so a broken auth aborts the run with a clear log) and `grimoire status` for visibility. Post-sync notifications are still planned — see `docs/ROADMAP.md`.

### Linux — `systemd --user` timer

Create `~/.config/systemd/user/grimoire-sync.service`:

```ini
[Unit]
Description=grimoire sync (download new ebook purchases)
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/home/you/go/bin/grimoire sync
```

Create `~/.config/systemd/user/grimoire-sync.timer`:

```ini
[Unit]
Description=Weekly grimoire sync

[Timer]
OnCalendar=Sun 03:00
Persistent=true

[Install]
WantedBy=timers.target
```

Enable it:

```sh
systemctl --user daemon-reload
systemctl --user enable --now grimoire-sync.timer
systemctl --user list-timers grimoire-sync.timer   # confirm it's scheduled
```

Logs land in `journalctl --user -u grimoire-sync.service`. To trigger a run on demand: `systemctl --user start grimoire-sync.service`.

On a **headless server**, also run `sudo loginctl enable-linger $USER` so the timer fires when you're not logged in. On a normal desktop this is unnecessary.

### macOS — `launchd` agent

Create `~/Library/LaunchAgents/com.grimoire.sync.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.grimoire.sync</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/you/go/bin/grimoire</string>
    <string>sync</string>
  </array>
  <key>StartCalendarInterval</key>
  <dict>
    <key>Weekday</key><integer>0</integer>
    <key>Hour</key><integer>3</integer>
    <key>Minute</key><integer>0</integer>
  </dict>
  <key>StandardOutPath</key>
  <string>/Users/you/Library/Logs/grimoire-sync.log</string>
  <key>StandardErrorPath</key>
  <string>/Users/you/Library/Logs/grimoire-sync.log</string>
</dict>
</plist>
```

Load it:

```sh
launchctl load ~/Library/LaunchAgents/com.grimoire.sync.plist
launchctl list | grep grimoire                  # confirm it's registered
```

To trigger a run on demand: `launchctl start com.grimoire.sync`.

### Windows — Task Scheduler

From PowerShell, run as your user (no admin needed for a user-scoped task):

```powershell
$action  = New-ScheduledTaskAction -Execute "$env:USERPROFILE\go\bin\grimoire.exe" -Argument "sync"
$trigger = New-ScheduledTaskTrigger -Weekly -DaysOfWeek Sunday -At 3am
Register-ScheduledTask -TaskName "grimoire-sync" -Action $action -Trigger $trigger -Description "Weekly grimoire sync"
```

To trigger a run on demand: `Start-ScheduledTask -TaskName "grimoire-sync"`.

### Caveats for scheduled runs

- **Don't pass `--force`** in the scheduled command — it re-downloads everything every run, hammers the platforms, and wastes bandwidth.
- **HumbleBundle's session cookie expires every few months.** When it does, the scheduled sync fails for that platform and the others keep working. Run `grimoire doctor` periodically (or chain it before the sync, see above) to catch an expired cookie before the next scheduled run; post-sync notifications are still planned (`docs/ROADMAP.md` item 4).
- **Don't rely on the timer running while the laptop is suspended.** `systemd` `Persistent=true` and launchd's `StartCalendarInterval` both catch up on missed runs after wake; Windows Task Scheduler does too with the default settings. But the run still needs the machine to be awake long enough to finish.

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

### `grimoire status`

Read-only snapshot of the current setup. Prints the resolved config and library directories, the configured formats, and per-platform book counts plus the most recent download time inferred from file mtimes. Does not touch the network — use `grimoire doctor` for a live auth check. For Humble Bundle, also reports the number of order keys and whether the session cookie is set.

```sh
grimoire status
```

### `grimoire doctor`

Verifies that grimoire is healthy. Prints one line per check (`nginx -t` style) and exits with code 0 when no check fails, 1 otherwise. Designed to be chained as `grimoire doctor && grimoire sync` in scheduled runs.

```sh
grimoire doctor          # fast: HTTP-only checks (~1s)
grimoire doctor --deep   # also runs the Pragprog and Casa do Código browser login (~10-20s)
```

| Check | Default | `--deep` |
|---|---|---|
| Manning | full CAS login (real auth) | same |
| Pragprog | credentials present | full browser login |
| Casa do Código | credentials present | full browser login |
| Humble Bundle | pings first order key (real auth) | same |
| Chromium in `$PATH` | always | always |
| `credentials.toml` mode 0600 | always (skipped on Windows) | always |
| Ollama reachable (RAG) | only if a local index exists; `[WARN]` if down, never `[FAIL]` | same |

A `[WARN]` line (e.g., Chromium missing, file mode looser than 0600) does *not* trigger a non-zero exit — only `[FAIL]` does.

### Local search & question-answering (`index`, `search`, `ask`)

Search your downloaded books by meaning — and ask questions answered from their
contents — entirely offline. grimoire extracts the text of each book, splits it
into chunks, and embeds them into a local vector index; queries are answered by
a local [Ollama](https://ollama.com) server, so nothing leaves your machine and
no API keys are involved.

**One-time setup:** install Ollama, then pull the two models grimoire uses by
default (override them under `[rag]` in `config.toml`):

```sh
ollama pull nomic-embed-text   # embeddings (used by index + search + ask)
ollama pull llama3.2           # answer generation (used by ask only)
```

**Build the index** from the books already in your library. Re-running only
re-indexes books that are new or changed since last time:

```sh
grimoire index                 # index every platform's books
grimoire index manning         # just one platform
grimoire index --verbose       # show each book as it is indexed/skipped
```

Only EPUB is indexed today; PDF support is planned (see `docs/ROADMAP.md`).

**Search** returns the most relevant passages, ranked by similarity — pure
retrieval, no LLM, so it only needs the embedding model:

```sh
grimoire search "retry with exponential backoff"
grimoire search "goroutine leaks" --verbose   # also print the matched passage
```

**Ask** retrieves the most relevant passages and has the local LLM answer from
them, citing the books it drew on:

```sh
grimoire ask "how do I gracefully shut down an HTTP server in Go?"
```

Answers are grounded strictly in your library — if the retrieved passages don't
cover the question, the model is instructed to say so rather than guess.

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
# Formats to download for each book. grimoire fetches every listed format the
# book offers, so this grabs both EPUB and PDF when available. List a single
# format (e.g. ["epub"]) to keep one file per book.
formats = ["epub", "pdf"]

# Where books are saved: {library_dir}/{platform}/{title}.{ext}
library_dir = "/home/you/Books/grimoire"

# Seconds to wait between requests to each platform.
delay_between_requests_seconds = 2

# Re-download a book when the platform has a newer Edition than the copy on
# disk (Manning only for now; other platforms keep "skip if the file exists").
# Off by default. See "Edition detection" below.
edition_detection = false

# What to do when a newer Edition is found and edition_detection is on:
#   "overwrite"   (default) replace the local file
#   "report-only" leave the file, just report it in the summary
#   "keep-both"   archive the old file as Title.YYYY-MM-DD.ext, fetch the new one
update_policy = "overwrite"

# Optional. POST a one-line summary to a channel when sync finishes.
# Empty (the default) disables notifications. v1 only knows ntfy.sh —
# create a topic at https://ntfy.sh and paste its URL below.
[notifications]
channel = "https://ntfy.sh/your-private-topic"

# Local semantic search / question-answering (`grimoire index/search/ask`).
# Everything runs against a local Ollama server — no keys, fully offline.
[rag]
ollama_url  = "http://localhost:11434"        # local Ollama endpoint
embed_model = "nomic-embed-text"              # embedding model (index/search/ask)
gen_model   = "llama3.2"                       # answer model (ask only)
index_dir   = "/home/you/.config/grimoire/index"  # where the vector index lives
top_k       = 6                                # passages retrieved per query
```

All fields are optional — the values above are the defaults.

When `notifications.channel` is set, every `grimoire sync` POSTs a one-line summary to that URL. Runs with downloads or failures send at the channel's default priority; quiet runs (nothing downloaded, nothing failed) send at **low** priority so you can mute the boring weekly ticks without losing the loud ones. The message format is one `<platform> +<count>` segment per platform that had activity, e.g. `leanpub +11 (1 fail), manning +2`. Edition updates add `~<count>` (replaced) and `?<count>` (update available) segments — e.g. `manning +2 ~1 ?3`. A platform whose library fetch itself fails appears as `<platform> !fetch`. If posting to the channel errors out, the sync still completes — a local warning prints, and the failure does not propagate.

### Edition detection

By default `grimoire sync` skips any book whose file already exists. With `edition_detection = true`, it can also notice when a book on disk is an older **Edition** than the one the platform now offers and react per `update_policy`.

This is **Manning-only** today: Manning exposes a "last update" date for MEAP books, which grimoire records. Other platforms (and Manning's finished books) have no such signal, so they keep the plain "skip if the file exists" behaviour with no change.

The recorded Edition lives in a small JSON **sidecar** next to each book, in a hidden `.grimoire/` subdirectory:

```
{library_dir}/manning/
  .grimoire/
    Designing_Data-Intensive_Applications.epub.json   # records the Edition
  Designing_Data-Intensive_Applications.epub
```

Sidecars are safe to delete — a missing one just means "Edition unknown", so the next sync re-downloads the book and rewrites it. `--force` still re-downloads everything regardless of Edition.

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

[leanpub]
# The raw cookie header from your authenticated leanpub.com session.
# Easiest path: DevTools → Network → /library → Copy as cURL → extract the
# `cookie:` header value. Cookie typically lasts months; `grimoire doctor`
# tells you when to refresh.
cookie = "_session=abc123; csrf=xyz"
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

### Leanpub

Plain HTTP client against `leanpub.com/library`, authenticated with cookies copied verbatim from the user's authenticated browser session (the same model as Humble Bundle). Scripted login is not viable: the Leanpub sign-in form carries a `g-recaptcha-response` field, and the Leanpub API surface is author-only — it does not expose endpoints for a reader to list or download their library. When the cookie expires the library endpoint redirects to `/sign_in` and grimoire surfaces a clear refresh message. *Note (v1):* the parser for the `/library` HTML is a placeholder pending verification against a real authenticated response — the first user to wire up a real cookie should run `grimoire sync leanpub --verbose` and share the dumped `leanpub-library.html` so the parser can be filled in.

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
