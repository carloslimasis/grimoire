# ADR 0004 — The Reader becomes a cross-platform desktop app (Wails), separate from the CLI

**Status:** Accepted — implemented; the web mode was retired at parity

The Reader started as a localhost web UI served by `grimoire reader` (ADR-0003)
so it could ride along in the CLI's single `CGO_ENABLED=0` binary. A desktop
app was never weighed against that; once the goal became a professional
reading experience for a public audience on macOS, Linux and Windows, needing
a terminal command plus a browser tab to read a book became the weak point. We
are moving the Reader to a desktop app built with **Wails v3** (Go + the OS's
native webview), shipped as a **separate binary** from the CLI, and keeping
its scope to **reading the Local Library** — Sync, credentials and platform
logins stay in the CLI.

Scope boundaries that follow from that:

- The app reads the CLI's own `config.toml` (`library_dir`) and shares
  `reader-progress.json` with it; with no config, the **Shelf** explains how to
  run `grimoire sync`. Arbitrary folders and files opened from the OS file
  manager (file associations) are out of scope.
- The localhost web mode (`grimoire reader`, `docker compose`) is **retired once
  the desktop app reaches feature parity**; until then both ship. The
  `/api/*` handler survives internally as the desktop app's asset server.
  (Done: the command, the `grimoire-reader` archive and the GHCR image are
  gone. A loopback-only development server, `internal/reader/devserver`,
  keeps a browser-drivable build for Vite and the Playwright e2e suite; it
  is never released.)
- Distribution is GitHub Releases only; package managers (Homebrew cask,
  winget, Flathub) come later.

## Considered Options

- **Keep the web UI only, made installable as a PWA** — cheapest, gives a
  standalone window and Dock icon, but still requires `grimoire reader` to be
  running first, which is the friction we are removing.
- **Tauri** — small bundles and a mature desktop story, but its shell is Rust,
  so the Go backend would have to run as a sidecar process: two languages and
  an IPC boundary for a one-person project.
- **Electron** — bundles a full Chromium (~150 MB per app) and Node for no
  benefit the OS webview doesn't already give us.
- **Fold the desktop app into the CLI binary** — rejected: Wails needs cgo on
  macOS (WebKit) and Linux (webkit2gtk), which would break the CLI's
  `CGO_ENABLED=0` cross-built single binary that goreleaser relies on.
- **Make the app the whole product (Sync from the UI)** — deferred, not
  rejected. Headless-browser logins (ADR-0001) and keychain prompts inside a
  GUI are a project of their own; the Reader reads what Sync produced.

## Consequences

- Wails reuses the existing React frontend (`web/`) and `internal/reader/`
  largely as-is; the per-OS desktop builds need native CI runners (and, later,
  macOS signing/notarization — initial releases may ship unsigned with
  documented Gatekeeper steps).
- The desktop app needs no TCP listener at all, which removes ADR-0003's
  "bind to 127.0.0.1, no auth" concern for that distribution path.
- `desktop/` is its own Go module, so the CLI module's `./...` checks never
  need cgo or webview libraries; CI builds the app natively per OS.
- On macOS and Linux the UI runs in WebKit, not Chromium, so the e2e suite
  runs on both engines.
- goreleaser can't build it: it cross-compiles from one Linux runner, and
  the app needs cgo against each OS's webview. The release workflow builds
  the installers on native runners (`desktop/build/package.sh`) and attaches
  them to the release goreleaser created: a universal `.dmg`; `.deb`, `.rpm`
  and a `.tar.gz` for Linux (an AppImage was dropped — WebKitGTK spawns
  helper processes from fixed system paths, which AppImages handle poorly);
  a per-user NSIS setup `.exe`, cross-built on Linux since Wails is pure Go
  on Windows. Linux is x86_64 only for now: cgo against WebKitGTK means an
  arm64 package needs an arm64 runner.
- Releases ship unsigned (macOS: ad-hoc signature only), so the README
  documents the Gatekeeper and SmartScreen prompts; Developer ID signing and
  notarization need a paid Apple account and come later.
