# grimoire Architecture

Detailed architecture documentation for **grimoire**, a Go CLI that downloads
the ebooks you purchased (Manning, Pragprog, Casa do Código, Humble Bundle, and
Leanpub) into a local library on disk.

This document describes **how the project is organized** and **why it's built
this way**. For the *what* (domain glossary) see [`CONTEXT.md`](../CONTEXT.md);
for specific design decisions see the ADRs in [`docs/adr/`](adr/).

> **Diagram convention:** all drawings use [Mermaid](https://mermaid.js.org/),
> rendered natively by GitHub. Each section leads with the diagram and follows
> with the prose explanation.

---

## Contents

1. [One-sentence overview](#1-one-sentence-overview)
2. [System context](#2-system-context)
3. [Layers and package dependencies](#3-layers-and-package-dependencies)
4. [The `Platform` contract](#4-the-platform-contract)
5. [The `sync` command end to end](#5-the-sync-command-end-to-end)
6. [Edition detection and sidecars](#6-edition-detection-and-sidecars)
7. [Per-platform scraping strategies](#7-per-platform-scraping-strategies)
8. [Credentials: keychain + TOML](#8-credentials-keychain--toml)
9. [Download: retry and atomic writes](#9-download-retry-and-atomic-writes)
10. [Notifications](#10-notifications)
11. [Command surface (Cobra)](#11-command-surface-cobra)
12. [Filesystem layout](#12-filesystem-layout)
13. [Data model](#13-data-model)
14. [Cross-cutting decisions](#14-cross-cutting-decisions)
15. [The Reader](#15-the-reader)

---

## 1. One-sentence overview

grimoire is a CLI that is **stateless between runs** (the only persistent state
is the book files and their *sidecars* on disk) which, for each configured
platform, **authenticates → lists the library → downloads what is missing or
outdated**, respecting a configurable request *delay* and *update policy*.

```mermaid
flowchart LR
    U([User]) -->|grimoire sync| CLI[grimoire CLI]
    CLI -->|authenticate + list| Stores[(Ebook stores<br/>Manning · Pragprog · CdC<br/>Humble · Leanpub)]
    Stores -->|books + URLs| CLI
    CLI -->|download files| Lib[(Local library<br/>~/Books/grimoire)]
    CLI -.->|optional summary| Ntfy[(Notification channel<br/>ntfy.sh)]
```

---

## 2. System context

Who interacts with grimoire and which external resources it touches.

```mermaid
flowchart TB
    subgraph External["External systems"]
        M["Manning<br/>(HTTP + CAS login)"]
        P["Pragprog / SendOwl<br/>(Rod browser)"]
        C["Casa do Código<br/>(Rod browser)"]
        H["Humble Bundle<br/>(HTTP + Next.js payloads)"]
        L["Leanpub<br/>(HTTP + SSR scrape)"]
        N["ntfy.sh<br/>(notification)"]
    end

    subgraph Local["User's machine"]
        G["grimoire (Go binary)"]
        KC[["OS Keychain<br/>(Secret Service /<br/>Keychain / Cred Manager)"]]
        FS[("~/.config/grimoire<br/>config.toml + credentials.toml")]
        BOOKS[("~/Books/grimoire/{platform}<br/>files + .grimoire/ sidecars")]
        CHR["Chromium / Chrome<br/>(runtime dependency)"]
        R["Grimoire Reader<br/>(optional desktop app,<br/>separate binary)"]
    end

    User([User]) --> G
    G <--> KC
    G <--> FS
    G --> BOOKS
    G --> CHR
    CHR -.-> P
    CHR -.-> C
    G <--> M
    G <--> H
    G <--> L
    G --> N
    User -.->|opens| R
    R -->|read-only scan| BOOKS
    R -.->|never touches| KC
```

**Key points:**

- grimoire never keeps session state on disk: each run redoes the login.
- **Chromium** is a runtime dependency only for the two browser-based platforms
  (Pragprog and Casa do Código). The rest use a plain HTTP client.
- Secrets go to the **OS keychain**; non-sensitive identifiers live in
  `credentials.toml` (mode `0600`). See
  [section 8](#8-credentials-keychain--toml).
- The **Reader** is an optional desktop app (Wails v3, the OS's own webview)
  that opens no network port and only ever reads the Library directory — it
  never opens `credentials.toml` or the keychain. See
  [section 15](#15-the-reader).

---

## 3. Layers and package dependencies

The code follows the idiomatic Go layout: `main` → `cmd/` (Cobra) → `internal/`.
Arrows point in the direction of dependency (*"depends on"*).

```mermaid
flowchart TD
    main["main.go<br/>cmd.Execute()"] --> cmd

    subgraph cmd["cmd/ — Cobra commands"]
        root["root.go"]
        sync["sync.go"]
        list["list.go"]
        cfg["config.go"]
        status["status.go"]
        doctor["doctor.go"]
        readercmd["reader.go"]
    end

    subgraph internal["internal/ — domain logic"]
        platform["platform<br/>(Platform interface + Book)"]
        config["config<br/>(TOML + keychain routing)"]
        secret["secret<br/>(keychain abstraction)"]
        download["download<br/>(HTTP + retry + progress)"]
        sidecar["sidecar<br/>(Edition metadata)"]
        notify["notify<br/>(post-sync summary)"]
        ui["ui<br/>(Lipgloss helpers)"]
        reader["reader<br/>(catalog + progress + HTTP API)"]
    end

    web["web/ — React + Tailwind frontend<br/>(built separately, embedded via<br/>the embedweb build tag)"]

    subgraph plats["internal/platform/&lt;name&gt; — one per store"]
        manning["manning"]
        pragprog["pragprog"]
        casa["casadocodigo"]
        humble["humblebundle"]
        leanpub["leanpub"]
    end

    cmd --> platform
    cmd --> config
    cmd --> ui
    sync --> download
    sync --> sidecar
    sync --> notify
    sync --> plats
    list --> plats
    doctor --> plats
    readercmd --> reader
    reader --> config
    reader -.->|embeds, build tag only| web

    config --> secret

    manning --> platform
    pragprog --> platform
    casa --> platform
    humble --> platform
    leanpub --> platform

    manning --> download
    pragprog --> download
    casa --> download
    humble --> download
    leanpub --> download

    plats --> ui
```

**Architecture rules:**

- **`internal/platform/platform.go`** defines the contract. No platform package
  knows about the others — coupling is only to the interface.
- **`cmd/` is the orchestration layer.** It's where `sync.go` assembles the
  platform list (`platformSpecs` → `initPlatforms`, which reports a platform that fails to start and keeps going with the rest), applies the Edition policy, and writes the
  sidecars. Platforms only *discover* and *download*; the sync policy lives in
  the `cmd` layer.
- **`internal/config` depends on `internal/secret`**, but not the reverse —
  `secret` is a pure keychain abstraction, testable with an in-memory
  implementation.
- **`download`, `ui`, `sidecar`, `notify`, `secret`** are leaf utilities, with no
  dependencies into the domain.
- **`internal/reader` never depends on `internal/platform` or any
  `internal/platform/<name>` package.** It only needs `config.LibraryDir` and
  re-derives everything else (which books exist, their titles) by scanning
  the filesystem — see [section 15](#15-the-reader). It also never
  imports `internal/secret`: the reader has no reason to ever see a
  credential.

---

## 4. The `Platform` contract

Every store implements the same three-method interface. It's the central
extension point of the project.

```mermaid
classDiagram
    class Platform {
        <<interface>>
        +Name() string
        +Books(ctx) []Book
        +Download(ctx, book, format, destPath) error
    }

    class Book {
        +Title string
        +Authors []string
        +Formats []string
        +Platform string
        +ID string
        +URLs map[string]string
        +EditionSignal string
    }

    class Manning {
        -client *http.Client
    }
    class Pragprog {
        -books []Book
    }
    class CasaDoCodigo {
        -books []Book
    }
    class HumbleBundle {
        -site *http.Client
        -cdn *http.Client
        -cookie string
    }
    class Leanpub {
        -client *http.Client
    }

    Platform <|.. Manning
    Platform <|.. Pragprog
    Platform <|.. CasaDoCodigo
    Platform <|.. HumbleBundle
    Platform <|.. Leanpub
    Platform ..> Book : produces and consumes
```

**Anatomy of a `Book`:**

| Field | Role |
|---|---|
| `Title` | Book name; becomes the file name after `sanitize()`. |
| `Formats` | Available formats (`epub`, `pdf`, `mobi`) discovered while listing. |
| `ID` | Platform-specific identifier (e.g. Manning's `productId`; Humble's `purchaseID:productID`). |
| `URLs` | `format → direct URL`, populated at discovery when already known (Pragprog, Casa do Código). |
| `EditionSignal` | Opaque Edition marker, compared for equality only. Empty when the platform exposes no signal. See [ADR-0002](adr/0002-sidecar-edition-metadata.md). |

**Two implementation patterns coexist:**

- **Eager snapshot** (`Pragprog`, `CasaDoCodigo`): all scraping happens in
  `New()`, the browser is closed before `New()` returns, and `Books()` just
  returns the already-resolved slice. This avoids holding two Rod browsers alive
  at once (see [ADR-0001](adr/0001-hybrid-scraping-strategy.md)).
- **Live client** (`Manning`, `HumbleBundle`, `Leanpub`): they keep an
  authenticated `*http.Client` and make requests on demand in `Books()` and
  `Download()`.

---

## 5. The `sync` command end to end

The most important flow in the system. This sequence diagram shows a
`grimoire sync` run from start to final summary.

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant Sync as cmd/sync.go
    participant Cfg as config
    participant P as Platform (store)
    participant DL as download
    participant SC as sidecar
    participant N as notify

    U->>Sync: grimoire sync [platform] [--force]
    Sync->>Cfg: Load() + LoadCredentials()
    Cfg-->>Sync: Config + Credentials
    Sync->>Sync: initPlatforms(platformSpecs(ctx, creds), filter)
    Note over Sync,P: New() does the login<br/>(and the snapshot, for browser platforms)

    loop for each platform
        Sync->>P: Books(ctx)
        P-->>Sync: []Book
        loop for each book x each preferred format
            Sync->>Sync: pickFormats() + destPath
            alt file already exists and not --force
                Sync->>SC: Load(destPath)
                SC-->>Sync: Meta or nil
                Note over Sync: editionAction() decides:<br/>skip / overwrite / archive / report
            end
            alt needs to download
                Sync->>DL: WithRetry(Download)
                DL->>P: Download(ctx, book, format, destPath)
                P-->>DL: .tmp file then atomic rename
                DL-->>Sync: ok (or error after 3 attempts)
                Sync->>SC: Save(EditionSignal) if applicable
            end
            Sync->>Sync: sleep(request delay)
        end
        Sync->>Sync: SyncSummary + FailureSummary
    end
    Sync->>N: sendNotification(summary, priority)
    N-->>U: (optional) push via ntfy.sh
```

**Important loop details:**

- The whole `sync` runs under a `context.WithTimeout(30 * time.Minute)`.
- If a platform's `Books()` fails, the platform is flagged `FetchError` and the
  `sync` **continues** with the others — one store being down does not abort the
  whole run.
- `pickFormats()` returns **every** preferred format the book offers, so
  `formats = ["epub","pdf"]` downloads both files when both are available.
- Each download goes through `download.WithRetry` (up to 3 attempts with
  exponential backoff). Failures are collected and printed in the summary — they
  never abort.
- The request `delay` (default 2s) is applied after each download to avoid bans
  from aggressive scraping.

---

## 6. Edition detection and sidecars

When a file already exists on disk, grimoire needs to decide whether it is still
the current Edition. This is the logic in `editionAction()` in `cmd/sync.go`,
driven by the configured *Update Policy*. See
[ADR-0002](adr/0002-sidecar-edition-metadata.md).

```mermaid
flowchart TD
    Start([Destination file already exists?]) -->|No| DL[Download]
    Start -->|Yes| Force{--force?}
    Force -->|Yes| DL
    Force -->|No| Det{edition_detection on<br/>AND platform exposes<br/>EditionSignal?}

    Det -->|No| Skip[SKIP<br/>keep file]
    Det -->|Yes| Load[sidecar.Load destPath]

    Load --> Corrupt{Sidecar<br/>corrupt/unreadable?}
    Corrupt -->|Yes| Policy[Self-heal:<br/>treat as unknown Edition]
    Corrupt -->|No| Match{sidecar signal<br/>== current signal?}

    Match -->|Yes| Skip
    Match -->|No| Policy

    Policy --> Pol{Update Policy}
    Pol -->|overwrite| Over[OVERWRITE<br/>replace in place]
    Pol -->|report-only| Rep[REPORT<br/>just note 'update available']
    Pol -->|keep-both| Arch[ARCHIVE<br/>rename to Title.YYYY-MM-DD.ext<br/>and download new as canonical]

    Over --> DL
    Arch --> DL
    DL --> Save[sidecar.Save<br/>records new Edition]
```

**Where the sidecar lives** (hidden subdirectory per platform directory):

```mermaid
flowchart TD
    Root["~/Books/grimoire/manning/"]
    Root --> B1["Designing_Data-Intensive_Applications.epub"]
    Root --> B2["100_Go_Mistakes.epub"]
    Root --> H[".grimoire/  (hidden)"]
    H --> S1["Designing_Data-Intensive_Applications.epub.json"]
    H --> S2["100_Go_Mistakes.epub.json"]
```

**Design properties:**

- **One JSON sidecar per book**, written atomically (temp + rename), holding
  `platform`, `book_id`, `format`, `edition_signal`, and `downloaded_at`.
- Only platforms with an Edition signal write sidecars. Today **only Manning**
  does (it uses the licenses API `lastUpdated` timestamp). The rest never create
  the `.grimoire/` directory.
- **Self-healing:** a missing or corrupt sidecar is treated as "unknown Edition"
  → re-download and rewrite. No schema migration is needed for a future platform
  to start tracking Edition.
- A failure to write the sidecar is only a local warning, never a sync failure.

---

## 7. Per-platform scraping strategies

grimoire uses **a different strategy per platform** — the cheapest reliable
option for each store. See [ADR-0001](adr/0001-hybrid-scraping-strategy.md).

```mermaid
flowchart LR
    subgraph HTTP["Plain HTTP client"]
        direction TB
        Man["Manning<br/>CAS login + HTML fragment parse"]
        Hum["Humble Bundle<br/>Next.js flight payloads + session cookie"]
        Lean["Leanpub<br/>browser cookie + SSR scrape (Remix)"]
    end
    subgraph Browser["Headless browser (Rod + Chromium)"]
        direction TB
        Prag["Pragprog<br/>SendOwl portal, JSON embedded in DOM"]
        Casa["Casa do Código<br/>Java EE panel, jsessionid in URL"]
    end
```

### 7.1 Manning — HTTP + HTML fragment parse

```mermaid
sequenceDiagram
    participant M as manning
    participant CAS as login.manning.com/cas
    participant DASH as manning.com/dashboard

    M->>CAS: GET /cas/login (extract 'execution' token)
    M->>CAS: POST username + password + execution
    CAS-->>M: 302 off the login host (success)
    M->>DASH: GET getLicensesAjax (X-Requested-With)
    DASH-->>M: bare tr rows with class license-row
    Note over M: wrap in table/tbody and parse<br/>with golang.org/x/net/html
    M->>DASH: GET download?productId=&downloadFormat=
```

- CAS form login: grab the `execution` token from the page, POST, and detect
  success when the redirect leaves the login host.
- `getLicensesAjax` returns raw `<tr>` rows; since HTML5 drops `<tr>` outside a
  table context, the code wraps them in `<table><tbody>` before parsing.
- **It's the only platform with an `EditionSignal`**: the `div.meap-last-updated`
  of MEAP books carries a "last update: YYYY-MM-DD" that changes each Edition.

### 7.2 Pragprog — Rod (SendOwl)

- Since the SendOwl migration (2020) there is no public JSON API; the portal is
  JS-rendered.
- Login fills `customer_session[email]` / `[password]`; the order list is
  embedded in `#ordersjson[data-orders]` (server-rendered, no AJAX wait).
- Each order has its own download page; grimoire fetches **up to 3 in parallel**
  (`maxConcurrentDownloadPages`) because the bottleneck is page-load wait, not
  Chromium boot.
- Format links (`epub: Title`, `pdf: Title`) point to `/file?...` which redirects
  to signed CloudFront URLs — the download itself needs no auth.

### 7.3 Casa do Código — Rod (Java EE)

- JS-rendered site with no public API; login uses email + order number.
- The Java EE server rewrites URLs with `;jsessionid=XXX`. Opening the bare
  `/painel` URL starts an unauthenticated session, so the code **captures the
  session URL** from the login page and reuses it.
- The book list arrives via AJAX after `WaitLoad`; it uses `WaitRequestIdle`.
- The download link returns a "Parabéns" HTML page with an
  `<input id="linkDeDownload" value="signed-S3-url">` — `resolveS3URL()` extracts
  that URL before downloading.

### 7.4 Humble Bundle — Next.js flight payloads

Humble removed its JSON API in November 2026 (see ADR-0007).

- No browser: every request carries the `ory_session_…=value` cookie copied
  from the browser, verbatim (scripted login is blocked by Humble's anti-bot
  stack).
- `GET /home/library` with `RSC: 1` → flight payload → `bundleItems[].id`
  (one per Purchase). No order keys.
- `GET /home/library/<id>` → `self.__next_f.push(...)` chunks → flight rows →
  `userLibraryItem.entitlements.downloads[]`; keeps `download_drm_free`
  entries whose files have `platform == "ebook"` (`flight.go`).
- Paths are relative; `signing.go` gets signed CDN URLs from the page, then
  `/home/library/content/<product>`, then the `getSignedUrlsForEntitlements`
  server action (its per-deploy hash is found in the JS chunks once per run).
  The CDN download sends no cookie; a failed download drops the cached link so
  the retry re-signs.
- Expired session = guest payload (no `bundleItems`) or a redirect to the
  login host, never a 401 → a clear message telling the user to refresh it.
- `book.ID` encodes `purchaseID:productID` to find the product again in
  `Download()`.

### 7.5 Leanpub — HTTP + SSR scrape

- A browser-copied cookie is injected into a `cookiejar.Jar` (the API is
  author-only and sign-in is reCAPTCHA-protected).
- The `/library` page is a React Router (Remix v7) SSR: the loader data is
  serialized into a single `streamController.enqueue("…")` call as a
  turbo-stream payload (flat array, values referenced by index, `_N` keys, and
  `-5` = undefined). `resolveNode`/`resolveValue` reconstruct the tree.
- The signed download URL (`/s/<token>.<fmt>`) is not in `/library`; it's fetched
  lazily from the per-book detail page inside `Download()`.
- A redirect to `/sign_in` is turned into the typed `errSessionExpired` error
  (expired cookie).

---

## 8. Credentials: keychain + TOML

Credentials are **split across two stores**: secrets go to the OS keychain;
non-sensitive identifiers stay in `credentials.toml`.

```mermaid
flowchart TD
    subgraph Save["SaveCredentials(creds)"]
        direction TB
        In[Full Credentials] --> Loop{for each secretField}
        Loop -->|empty value| Del["secretStore.Delete<br/>(clear stale entry)"]
        Loop -->|value present| Set["secretStore.Set(account, val)"]
        Set -->|ok| Strip["strip from the struct going to the file"]
        Set -->|ErrUnavailable| Fallback["keep in TOML +<br/>report affected platform"]
        Strip --> Write["writeCredentialsFile (0600)"]
        Fallback --> Write
    end

    subgraph Load["LoadCredentials()"]
        direction TB
        RT["read credentials.toml"] --> Overlay{for each secretField}
        Overlay -->|"Get ok"| Apply["overwrite with keychain value"]
        Overlay -->|"ErrNotFound / ErrUnavailable"| Keep["keep TOML value (legacy fallback)"]
    end
```

**Field routing** (`secretFields` in `internal/config/config.go`):

```mermaid
flowchart LR
    subgraph Sensitive["→ OS Keychain (service 'grimoire')"]
        S1["manning.password"]
        S2["pragprog.password"]
        S3["casa_do_codigo.order_number"]
        S4["humble_bundle.session_cookie"]
        S5["leanpub.cookie"]
    end
    subgraph NonSensitive["→ credentials.toml (0600)"]
        N1["emails"]
    end
```

**Design:**

- `secretStore` is a package `var` of type `secret.Store`, swappable for an
  in-memory implementation in tests (production uses `secret.OSStore`).
- **Tolerant read:** any secret missing from the keychain falls back to the TOML
  value — legacy plain-text setups keep working.
- **Write with fallback:** if the keychain is unavailable (e.g. headless SSH with
  no Secret Service), the secret stays in the TOML and the wizard names the
  affected platforms.
- The `config migrate-to-keychain` command re-saves existing credentials, moving
  secrets from the TOML into the keychain.

---

## 9. Download: retry and atomic writes

`internal/download` is a generic HTTP downloader with backoff, atomic writes, and
a Bubble Tea progress bar.

```mermaid
flowchart TD
    Start([WithRetry fn]) --> Try["attempt = 1"]
    Try --> Run["fn() → download.File"]
    Run --> Ok{success?}
    Ok -->|Yes| Done([return attempt count, nil])
    Ok -->|No| Last{attempt == 3?}
    Last -->|Yes| Fail([return 3, error])
    Last -->|No| Wait["wait 2^attempt s<br/>(or abort if ctx cancelled)"]
    Wait --> Inc["attempt++"]
    Inc --> Run

    subgraph File["download.File(url, destPath)"]
        direction TB
        Mk["MkdirAll of the directory (0755)"] --> Req["GET with context"]
        Req --> St{status 200?}
        St -->|No| Err["error 'unexpected status'"]
        St -->|Yes| Tmp["create destPath.tmp"]
        Tmp --> Copy["io.Copy → MultiWriter(file, progress)"]
        Copy --> Rename["os.Rename(.tmp → destPath)<br/>atomic write"]
    end
```

**Guarantees:**

- **Atomic write:** downloads to `destPath.tmp` and only then renames. An
  interrupted sync never leaves a half-written book file under the canonical name.
- **Exponential backoff:** 2s, 4s between the 3 attempts; respects `context`
  cancellation.
- `retryDelay` is a `var` (exposed via the `RetryDelay` pointer) so tests can
  zero the backoff without touching production code.
- Progress runs in a separate-goroutine Bubble Tea program, fed by a
  `progressWriter` that counts bytes written.

---

## 10. Notifications

At the end of each `sync`, a one-line summary is posted to an optional channel.

```mermaid
flowchart TD
    Stats["[]platformStats<br/>(downloaded, updated, available, failed, fetchError)"] --> Sum["summariseRun()"]
    Sum --> Empty{all zero?}
    Empty -->|Yes| Low["'no changes' + LOW priority"]
    Empty -->|No| Def["e.g. 'manning +2 ~1 ?3 (1 fail)' + DEFAULT priority"]
    Low --> Send
    Def --> Send["notify.Sender.Send(ctx, msg, prio)"]
    Send --> Ch{channel configured?}
    Ch -->|No| Noop["silent no-op"]
    Ch -->|Yes| Post["POST text to URL (ntfy.sh)"]
    Post --> Fail{failed?}
    Fail -->|Yes| Warn["local warning — never fails the sync"]
    Fail -->|No| Ok([delivered])
```

**Design:**

- The channel is addressed **by URL**, not an enum, so future backends
  (Pushover, Telegram, email) can be added without breaking the config.
- "Quiet" syncs (nothing downloaded, nothing failed) go at **low** priority — the
  user can silence the weekly tick without losing the loud alerts.
- A notification that fails **never** brings down the sync: it becomes a local
  warning.

---

## 11. Command surface (Cobra)

```mermaid
flowchart TD
    root["grimoire (root.go)"]
    root --> sync["sync [platform] --force --verbose"]
    root --> list["list [platform] --verbose"]
    root --> status["status"]
    root --> doctor["doctor --deep"]
    root --> config["config"]
    config --> setc["set-credentials [platform] (wizard)"]
    config --> rmc["remove-credentials &lt;platform&gt;"]
    config --> show["show"]
    config --> setk["set &lt;key&gt; &lt;value&gt;"]
    config --> mig["migrate-to-keychain"]
```

| Command | Touches the network? | Role |
|---|---|---|
| `sync` | Yes | Downloads everything missing or outdated. |
| `list` | Yes | Lists each platform's library books. |
| `status` | **No** | Read-only inventory: config + books on disk per platform. |
| `doctor` | Yes | Checks credentials/auth/environment (`nginx -t` style). `--deep` boots the browser. |
| `config` | No* | Credentials wizard (all platforms or one), `remove-credentials`, `show`, `set`, and keychain migration. |

\* `config` writes to the keychain and TOML, but makes no network requests.

**About `doctor`:** it runs one check per line with `OK`/`WARN`/`FAIL`/`SKIP`
status. Exits with code 1 if there is any `FAIL` (but not on `WARN`), so it can
be chained: `grimoire doctor && grimoire sync`.

---

## 12. Filesystem layout

```mermaid
flowchart TD
    subgraph Config["~/.config/grimoire/  (or the OS equivalent)"]
        cfg["config.toml<br/>(formats, library_dir, delay,<br/>edition_detection, update_policy, notifications)"]
        cred["credentials.toml (0600)<br/>(emails)"]
        rprog["reader-progress.json (0600)<br/>(reading position, opened/updated timestamps)"]
        rcov["reader-covers/<br/>(cached EPUB cover images)"]
    end

    subgraph Keychain["OS Keychain — service 'grimoire'"]
        kc["passwords, order_number,<br/>session_cookie, leanpub cookie"]
    end

    subgraph Library["~/Books/grimoire/"]
        subgraph man["manning/"]
            mbooks["*.epub / *.pdf"]
            mside[".grimoire/*.json"]
        end
        subgraph others["pragprog/ · casa-do-codigo/ · humble-bundle/ · leanpub/"]
            obooks["*.epub / *.pdf<br/>(no .grimoire/ — no Edition)"]
        end
    end
```

The config and library directories resolve to the appropriate OS location:

| | Linux | macOS | Windows |
|---|---|---|---|
| **Config** | `~/.config/grimoire` | `~/Library/Application Support/grimoire` | `%APPDATA%\grimoire` |
| **Library** | `~/Books/grimoire` | `~/Books/grimoire` | `C:\Users\<user>\Books\grimoire` |

Within each platform the library is **flat** (`{title}.{ext}`), with the hidden
`.grimoire/` only for platforms that track Edition. The reader's own state
(`reader-progress.json`, `reader-covers/`) lives in the **config** directory,
never inside the Library — same separation
[ADR-0002](adr/0002-sidecar-edition-metadata.md) draws for sidecars, kept
consistent by [ADR-0003](adr/0003-reader-catalog-and-progress-storage.md).

---

## 13. Data model

The main structures and how they relate.

```mermaid
erDiagram
    CONFIG ||--|| NOTIFICATION_CONFIG : contains
    CREDENTIALS ||--o{ PLATFORM_CREDENTIALS : "manning and pragprog"
    CREDENTIALS ||--|| CASADOCODIGO_CREDS : casa_do_codigo
    CREDENTIALS ||--|| HUMBLE_CREDS : humble_bundle
    CREDENTIALS ||--|| LEANPUB_CREDS : leanpub

    PLATFORM ||--o{ BOOK : "Books produces"
    BOOK ||--o| SIDECAR : "generates if it has EditionSignal"

    BOOK {
        string Title
        string ID
        string_list Formats
        string_map URLs
        string EditionSignal
    }
    SIDECAR {
        string platform
        string book_id
        string format
        string edition_signal
        string downloaded_at
    }
    CONFIG {
        string_list Formats
        string LibraryDir
        int DelayBetweenRequests
        bool EditionDetection
        string UpdatePolicy
    }
```

---

## 14. Cross-cutting decisions

Patterns that show up throughout the code and are worth knowing before you
contribute.

```mermaid
mindmap
  root((grimoire conventions))
    Testability
      Scraping URLs are var not const
        tests point them at httptest
      secretStore is a swappable var
        in-memory secret.Store in tests
      retryDelay via a pointer
        tests zero the backoff
      No network browser or keychain in tests
    Robustness
      Atomic write tmp then rename
        books and sidecars
      Retry with exponential backoff
      Failure isolated per platform
        one store down does not abort the sync
      Self-healing sidecar
    Security
      Secrets in the OS keychain
      credentials.toml at 0600
      verbose dumps at 0600
      Never echo cookies or secrets in errors
    Portability
      Rod and Chromium only for 2 platforms
      Paths resolved per OS
      Octal modes like 0o600
    Extensibility
      Three-method Platform interface
      Notification channel by URL
      Opaque EditionSignal no schema
```

**Cross-references:**

- Why different scraping strategies per platform →
  [ADR-0001](adr/0001-hybrid-scraping-strategy.md).
- Why JSON sidecars instead of a central index / mtime / xattr →
  [ADR-0002](adr/0002-sidecar-edition-metadata.md).
- Why the Reader scans on demand and stores progress as JSON →
  [ADR-0003](adr/0003-reader-catalog-and-progress-storage.md); why it's a
  desktop app → [ADR-0004](adr/0004-desktop-reader-app.md).
- Glossary of every domain term → [`CONTEXT.md`](../CONTEXT.md).
- Code conventions, build/lint/test commands → [`CLAUDE.md`](../CLAUDE.md).
- Planned features → [`docs/ROADMAP.md`](ROADMAP.md).

### How to add a new platform (summary)

```mermaid
flowchart LR
    A["1. Create internal/platform/&lt;name&gt;<br/>implementing Platform"] --> B["2. Wire into<br/>cmd/sync.go platformSpecs"] --> C["3. Add &lt;name&gt;_test.go<br/>via httptest.NewServer"] --> D["4. Document in CONTEXT.md<br/>+ ADR if non-obvious"]
```

---

## 15. The Reader

**Grimoire Reader**, an optional desktop app (`desktop/`, Wails v3 — see
[ADR-0004](adr/0004-desktop-reader-app.md)), reads the same `library_dir`
`sync` already populates, so EPUB, MOBI/AZW3 and PDF books are readable
without a third-party app. Its backend is `internal/reader`: an HTTP handler
the app mounts as its webview's in-process asset server, so no TCP port is
ever opened. The UI is the React app in `web/`, embedded with the `embedweb`
tag. See [ADR-0003](adr/0003-reader-catalog-and-progress-storage.md) for the
catalog and progress design behind the sections below. (It began as a
localhost web mode, `grimoire reader` plus a Docker image; those were
retired once the desktop app reached parity.)

### 15.1 Catalog: on-demand scan, not a persisted index

```mermaid
flowchart TD
    Start(["Server start, or POST /api/rescan"]) --> Scan["Scan(libraryDir)"]
    Scan --> Loop{for each of the<br/>5 known platform slugs}
    Loop --> RD["os.ReadDir(libraryDir/slug)"]
    RD --> Filter["keep .epub / .pdf / .mobi / .azw3 only<br/>(skip dirs incl. .grimoire/)"]
    Filter --> Title["recover title from filename<br/>(_ → space, best effort)"]
    Title --> ID["Book.ID = slug/filename"]
    ID --> Cache["cache []Book in memory<br/>behind sync.RWMutex"]
```

There is no catalog file on disk to go stale or get corrupted — the
filesystem `grimoire sync` writes to is the only source of truth. A rescan is
cheap enough at personal-library scale to run synchronously; no filesystem
watcher is used (see ADR-0003's alternatives).

### 15.2 Path resolution: the security-critical function

Every handler that touches a file on disk — serving it, extracting a cover —
goes through **one** function, `internal/reader/id.go`'s `resolvePath`.

```mermaid
flowchart TD
    In(["id = 'slug/filename' from the URL"]) --> Split["split on first /"]
    Split --> SlugCheck{slug in the fixed<br/>5-platform allow-list?}
    SlugCheck -->|No| NF["404"]
    SlugCheck -->|Yes| NameCheck{filename has no extra '/'<br/>AND ext readable?}
    NameCheck -->|No| NF
    NameCheck -->|Yes| Join["filepath.Join(libraryDir, slug, filename)"]
    Join --> Resolve["filepath.Abs + EvalSymlinks<br/>on both the candidate and libraryDir"]
    Resolve --> Prefix{resolved path still<br/>inside libraryDir?}
    Prefix -->|No| NF
    Prefix -->|Yes| OK(["path is safe to open"])
```

Any failure at any step returns **404**, never 403 — the API never confirms
or denies that a path *would* exist outside the library, it just behaves as
if nothing is there. `id_test.go` drives this with adversarial cases
(`../` traversal, unknown slugs, disallowed extensions, a symlink planted to
escape `t.TempDir()`) — see [`docs/TESTING.md`](TESTING.md).

**Scripts inside books.** EPUB and MOBI sections are rendered by foliate-js
(ADR-0005) from same-origin `blob:` URLs, in iframes that must carry
`allow-scripts` (a WebKit bug ties their events to it), so the iframe sandbox
can't stop JavaScript a book embeds. Every response therefore carries a
`Content-Security-Policy` (`withSecurityHeaders` in `server.go`) whose
`script-src` admits only the Reader's own bundle; `blob:` documents inherit it.
The e2e suite plants an inline `<script>` in its fixture EPUB and asserts it
never runs. The policy deliberately has no `frame-ancestors`: the section
documents inherit it, and WebKit enforces an inherited `frame-ancestors`, so
`'none'` made every section refuse to load in the reader's own iframe;
`X-Frame-Options: DENY` (not inherited by `blob:` documents) covers
clickjacking instead.

### 15.3 HTTP API

```mermaid
flowchart LR
    Mux["http.ServeMux"] --> Books["GET /api/books"]
    Mux --> Book["GET /api/books/{id...}"]
    Mux --> File["GET /api/books/file/{id...}<br/>http.ServeContent (Range support)"]
    Mux --> Cover["GET /api/books/cover/{id...}<br/>EPUB: image or 404 · PDF: always 404"]
    Mux --> Prog["PUT /api/books/progress/{id...}<br/>debounced from the reader UI"]
    Mux --> Opened["POST /api/books/opened/{id...}<br/>fired once per page-open"]
    Mux --> Rescan["POST /api/rescan"]
    Mux --> Health["GET /healthz"]
    Mux --> API404["/api/  (catch-all)<br/>http.NotFound"]
    Mux --> SPA["/  (static UI, embedweb only)"]
```

Action keywords (`file`, `cover`, `progress`, `opened`) come **before** the
`{id...}` wildcard, because Go's `net/http.ServeMux` requires a multi-segment
wildcard to be the final path element — the ID contains `/` (`slug/filename`),
so it has to be last.

**The `/api/` catch-all matters for security, not just routing.**
`ServeMux` cleans `..` out of request paths via redirect *before* matching a
route; without an explicit `/api/` catch-all registered ahead of the bare
`/` static-file route, a cleaned traversal attempt could fall through to the
SPA handler instead of hitting `resolvePath`'s defenses. `static_test.go`
has a regression test for exactly this, independent of the `embedweb` tag.

### 15.4 Progress and covers

Two independent stores, both under `config.Dir()` (never the Library
directory):

- **`reader-progress.json`** — one JSON file, loaded into memory at start,
  rewritten atomically (temp + rename, [ADR-0002](adr/0002-sidecar-edition-metadata.md)'s
  pattern) on every save. Tracks `Location` (CFI for EPUB, page number for
  PDF), `Fraction` (0–1, the Shelf's progress bar) and `UpdatedAt` per file
  for "Continue reading", and a separate `OpenedAt` — updated
  independently, since opening a book doesn't imply reading progressed (the
  Shelf counts either as activity when picking which file of a Book to
  reopen).
- **`reader-settings.json`** — the Reader's global typography (page colour,
  font, size, line spacing, margins, justification, flow, spread), `GET`/`PUT
  /api/settings`, plus each PDF's own view (fit, zoom, single page or
  continuous) keyed by book ID, `PUT /api/settings/pdf/{id}` — separate
  routes, so saving one never overwrites the other; an invalid PDF entry is
  dropped on load without touching the rest. Validated against closed sets on write; an unreadable or
  out-of-range file reads as the defaults instead of failing startup. The
  frontend maps each value onto foliate-js's paginator attributes and the
  stylesheet it injects into every section (`lib/readerSettings.ts`,
  `lib/readerStyles.ts`).
- **`reader-annotations.json`** — bookmarks, highlights and notes per file
  (`GET`/`PUT /api/books/annotations/{id}`; the UI PUTs the file's whole
  list after each change, debounced). Validated on write (closed kinds and
  colours, RFC 3339 times, size caps, unique IDs). Unlike settings, an
  unreadable file is never reset: the Reader still opens, but annotation
  routes answer 503 and nothing is written until the file is fixed — they're
  the reader's own writing. EPUB highlights are drawn by foliate-js's
  overlayer from their range CFIs; PDF highlights carry `rects` (the
  selection's boxes as fractions of the page) and are drawn over the
  rendered page, so they hold at any zoom.
- **Notebooks** (`notebook.go`, `vault.go`, ADR-0008) — each Book's
  highlights and notes as one Markdown file in the user's Vault Folder
  (`vault_dir` in `reader-settings.json`, set via `PUT /api/settings/vault`;
  the desktop app's native chooser answers `POST /api/settings/vault/pick`).
  Rewritten after every annotations `PUT` and, by `SyncNotebooks`, when the
  app starts or the folder changes — only when the region between
  `%% grimoire:start %%` and `%% grimoire:end %%` changed. A Notebook is
  found by its `grimoire_book` frontmatter property (the BookKey) anywhere
  under the folder; files without it are never touched, nothing is ever
  deleted, and a failed write is kept as the Notebook's status
  (`GET /api/books/notebook/{id}`, which also gives the Markdown the
  panel's Copy/Download use) rather than failing the save.
- **Declared metadata** — title, authors and publisher, read from the EPUB
  package document or the MOBI/AZW3 EXTH header at scan time
  (`metadata.go`, `mobi.go`) and kept in memory per file while its size and
  mtime are unchanged. PDFs keep the filename-derived title; the Shelf groups
  a title's formats by `book_key` (`{platform}/{filename without
  extension}`), so a PDF shows its EPUB sibling's metadata.
- **`reader-covers/`** — EPUB, MOBI and AZW3 covers, extracted server-side
  (`archive/zip` + `encoding/xml`, no new dependency) and cached to disk
  keyed by the source file's mtime. PDFs never get a server-side cover
  (`GET .../cover` always 404s for them) — the thumbnail is rendered
  client-side instead, in the browser, and cached in IndexedDB. See
  ADR-0003 for why: a real PDF rasterizer needs cgo or an external binary,
  which the Reader's cross-platform backend avoids.

### 15.5 Who builds what

```mermaid
flowchart LR
    WebBuild["web/dist<br/>(npm run build)"] -->|make reader-web-embed| Embed["internal/reader/webdist<br/>(//go:build embedweb)"]
    Embed --> Desktop["desktop/ — Grimoire Reader<br/>cgo, separate Go module,<br/>native installers"]
    Embed --> Dev["internal/reader/devserver<br/>loopback HTTP, dev + e2e only"]
    CLI["grimoire CLI<br/>CGO_ENABLED=0, no tag"] -.->|never embeds the UI| Embed
```

The CLI (`make build`, goreleaser) never carries the `embedweb` tag and has
no reader command — its size and behavior are unaffected by the Reader. The
desktop app and the development server are the only builds with the tag.
`internal/reader/webdist/` holds the `//go:build embedweb` embed; without the
tag the handler serves the API only and answers `/` with an explanation
rather than an empty UI.

The development server (`make reader-dev`) serves the same handler on a
loopback port so a browser can drive it: Vite's dev server proxies to it, and
the Playwright e2e suite runs against it on Chromium and WebKit. It refuses
any non-loopback address — the API has no authentication — and isn't part
of any release. Releases attach the desktop installers next to the CLI
archives (`.github/workflows/release.yml`, `desktop/build/README.md`).
