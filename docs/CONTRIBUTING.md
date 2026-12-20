# Contributing guide

Practical workflows for extending grimoire. Start with the
[architecture](ARCHITECTURE.md) and the [conventions](CONVENTIONS.md); this
document covers the common *procedures*.

---

## Development workflow

```sh
mise install        # match the Go version (mise.toml)
make build          # build the ./grimoire binary
make test           # fast tests
make lint           # golangci-lint via Docker (needs Docker)
make audit          # test + lint + vuln + deadcode + secrets + workflows — the local equivalent of CI
```

**Don't merge with CI red.** CI runs the audit concerns (test, lint, vuln, deadcode,
secrets, workflows) as separate parallel jobs, plus a `release-check` job, on every PR.

**PR titles are Conventional Commits** (`feat(reader): …`, `fix: …`,
`docs: …`). PRs are squash-merged and the title becomes the commit on `main`,
which is what decides the next version, so `pr-title.yml` fails PRs whose
title doesn't parse. See [Releasing](#releasing).

---

## Releasing

Releases are automated ([ADR-0006](adr/0006-automated-releases-with-release-please.md)):

1. Merge PRs as usual. `release-please.yml` keeps one PR open, titled
   `chore(main): release X.Y.Z`, that bumps `.release-please-manifest.json`
   and `CHANGELOG.md` from the PR titles merged since the last release.
   `fix`/`perf` → patch, `feat` → minor (and so does `feat!` while below
   1.0); `docs`/`ci`/`test`/`build`/`chore`/`refactor`/`style` alone don't
   release.
2. When you want to ship, merge that PR. It creates the `vX.Y.Z` tag and the
   GitHub Release (body = the changelog section), then calls `release.yml`:
   `verify` → goreleaser (CLI archives) → desktop installers, all uploaded
   into that release.
3. To force a version, add `Release-As: X.Y.Z` to a commit body on `main`.

The release PR shows no CI checks. That's expected: it's opened with
`GITHUB_TOKEN`, which doesn't trigger workflows. Fallback if automation is
broken: push an annotated tag by hand (`git tag -a vX.Y.Z && git push origin
vX.Y.Z`), which runs `release.yml` directly; bump the manifest to match
afterwards.

---

## Add a new platform

A platform is a package implementing the three-method
[`platform.Platform`](../internal/platform/platform.go) interface. Steps:

```mermaid
flowchart LR
    A["1. Implement Name, Books, Download<br/>in internal/platform/name/"] --> B["2. Wire into cmd/sync.go<br/>platformSpecs"] --> C["3. Tests via<br/>httptest.NewServer"] --> D["4. Document in<br/>CONTEXT.md + ADR"]
```

1. **Create `internal/platform/<name>/<name>.go`** implementing `Name()`,
   `Books()`, and `Download()`. Pick the cheapest reliable scraping strategy for
   the store (plain HTTP vs. Rod browser — see
   [ADR-0001](adr/0001-hybrid-scraping-strategy.md)) and follow the appropriate
   pattern (live client or snapshot in `New()`).
2. **Wire it into [`cmd/sync.go`](../cmd/sync.go)** by adding a
   `platformSpec` to `platformSpecs`: its `name` (what `grimoire sync <name>`
   matches), a `configured` credentials-present check, and a `build` func that
   calls your `New()`. `initPlatforms` handles the filter and isolates
   failures — a `New()` error is reported and the other platforms still sync.
   Add the same Platform Name to `platformNames` in
   [`cmd/platforms.go`](../cmd/platforms.go) (validation and shell completion)
   and a `credentialForm` to `credentialForms` in
   [`cmd/credentials.go`](../cmd/credentials.go) (the `set-credentials` /
   `remove-credentials` prompts) — `TestPlatformNameListsAgree` fails until the
   three lists match.
3. **Add `<name>_test.go`** exercising `Books()` and `Download()` via
   `httptest.NewServer` (see [TESTING.md](TESTING.md)).
4. **Document** the scraping strategy in [`CONTEXT.md`](../CONTEXT.md) and write
   an ADR if the approach isn't obvious.

If the store needs a browser (Rod), remember the **launch-work-close** pattern so
you never hold two browsers alive at once
([CONVENTIONS.md §7](CONVENTIONS.md#7-browser-platforms)).

If the store exposes an Edition signal, have it populate `Book.EditionSignal` and
sidecars start working automatically
([ADR-0002](adr/0002-sidecar-edition-metadata.md)) — no schema migration.

---

## Add a new secret field

Secrets are routed automatically to the OS keychain by the `secretFields` list
in [`internal/config/config.go`](../internal/config/config.go). To add one:

1. **Add the field** to the relevant struct in `internal/config/config.go`.
2. **Append an entry to `secretFields`** with the keychain account name and the
   `get`/`set` closures — that routes it to the keychain on its own.
3. **Add a `credentialField`** to the Platform's form in
   [`cmd/credentials.go`](../cmd/credentials.go) (`secret: true` so its value is
   never echoed back) so the wizard prompts for it.
4. **Update** the `README.md` example and `CONTEXT.md`.

**Non-**sensitive fields (e.g. emails) stay out of `secretFields` and are
written to `credentials.toml`.

---

## Add a new command

Commands are [Cobra](https://github.com/spf13/cobra) commands in `cmd/`. Create
the `*cobra.Command`, register it with `rootCmd.AddCommand(...)` in an `init()`,
and use the [`internal/ui`](../internal/ui/ui.go) helpers for output. Read-only
commands (like `status`) must not touch the network; verification commands (like
`doctor`) should fail clearly and with an appropriate exit code.

---

## Work on the Reader

The Reader is a Go backend (`internal/reader/`), a React/Tailwind frontend
(`web/`) embedded into it by the `embedweb` build tag, and a desktop shell
(`desktop/`, Wails v3) that mounts the backend's handler in a native window —
see [ADR-0003](adr/0003-reader-catalog-and-progress-storage.md) and
[ADR-0004](adr/0004-desktop-reader-app.md).

```sh
make desktop-run          # builds web/, embeds it, opens the desktop app
make reader-dev           # the same UI + API on http://127.0.0.1:8080, in a browser
```

`make reader-dev` runs `internal/reader/devserver`, a loopback-only server
that exists for development and the e2e suite — it isn't released. Use it
with browser devtools, or for frontend iteration with hot reload:
`make reader-dev` in one terminal and `cd web && npm run dev` in another
(Vite proxies `/api` to it). For backend-only work,
`go run ./internal/reader/devserver` (no `embedweb`) serves just the API.

**Text in the UI** is never written inline: every label, message and
`aria-label` comes from `web/src/i18n/` (`useI18n().t`). Add the English text
to `en.ts` and its Brazilian Portuguese to `pt-BR.ts`; `tsc` fails if
`pt-BR.ts` misses a key. Domain words use the pt-BR names `CONTEXT.md` gives
(Estante, Livro, Marcador…). Dates, numbers and durations follow the same
Interface Language. The e2e suite pins the browser to `en-US`; only
`interface-language.spec.ts` changes it.

**Testing/lint/e2e for `web/`** — see
[`docs/TESTING.md` Pattern 6](TESTING.md#pattern-6--the-frontend-web) for
what each layer covers and why. Day to day:

```sh
cd web
npm test            # Vitest unit tests
npm run typecheck    # tsc --noEmit
npm run lint         # Biome (lint + format check)
npm run deadcode      # knip
npm run e2e:install   # one-time: installs Playwright's Chromium and WebKit
npm run e2e           # builds fixtures, runs Playwright against the built dev server
```

Or via the Makefile from the repo root: `make reader-web-audit` runs
typecheck + lint + vuln + deadcode + test in one go; `make reader-web-e2e`
builds the real `-tags embedweb` binary and runs the Playwright suite
against it separately (needs a browser install first).

**The desktop app** ([ADR-0004](adr/0004-desktop-reader-app.md)) lives in
`desktop/`, a separate Go module so the CLI stays cgo-free: a Wails v3 window
whose webview is served by the same `reader.Server.Handler()` through Wails'
in-process asset server. `make desktop` / `make desktop-run` build and launch
it (cgo; on Linux it needs `libgtk-4-dev` and `libwebkitgtk-6.0-dev`);
`make desktop-vet` and `make desktop-vuln` check it. `make desktop-package`
builds this OS's installers into `build/desktop/dist/` (and `make
desktop-package-windows` the Windows setup `.exe`, from any OS with
`makensis`) — `desktop/build/README.md` covers the packaging files. CI runs
both on every PR and uploads the results as workflow artifacts. Set
`GRIMOIRE_READER_DEBUG=1` to log every request the webview makes. Its UI runs
in WebKit on macOS and Linux, which is why the e2e suite also runs on WebKit.

**If you touch `internal/reader/id.go`** (the path-resolution function every
handler uses to turn a book ID into a filesystem path): this is the most
security-sensitive code in the feature. Any change needs
`id_test.go` extended with the new case, not just the happy path — see the
existing traversal/symlink/unknown-slug tests for the pattern to follow.

**If you touch `cmd/sync.go`'s `sanitize()` or the platform slug list**: the
reader's catalog (`internal/reader/catalog.go`) and ID resolution
(`internal/reader/id.go`) both depend on that exact layout and need updating
in lockstep — the slug allow-list in `id.go` is intentionally hardcoded, not
derived, so a new platform doesn't silently become readable before its
security implications are considered.

---

## When to write an ADR

Record a decision in [`docs/adr/`](adr/) when the approach isn't obvious, has
plausible alternatives you rejected, or imposes a constraint the code alone
doesn't explain (e.g. why only one Rod browser at a time). Follow the existing
ADR format: **Context → Decision → Alternatives considered → Consequences.**

---

**See also:** [`docs/CONVENTIONS.md`](CONVENTIONS.md) ·
[`docs/TESTING.md`](TESTING.md) · [`docs/ARCHITECTURE.md`](ARCHITECTURE.md) ·
[`CONTEXT.md`](../CONTEXT.md) · [`docs/ROADMAP.md`](ROADMAP.md).
