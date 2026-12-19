# Security Policy

## Reporting a vulnerability

Please report security issues **privately** — do not open a public issue or PR
for anything exploitable.

- Preferred: open a [private security advisory](https://github.com/carloslimasis/grimoire/security/advisories/new)
  (GitHub → the repo's **Security** tab → *Report a vulnerability*).
- Alternatively, email the maintainer at carloslimasis@gmail.com.

Please include enough to reproduce: affected version (`grimoire --version`),
platform, and the steps or a minimal proof of concept. We aim to acknowledge a
report within a few days and will keep you updated as we work on a fix.

Since grimoire handles store credentials, the most valuable reports concern
credential handling (config file, OS keychain), the download path, and the
release/supply-chain pipeline.

## Supported versions

This is a single-binary CLI without long-term support branches. Fixes land on
`main` and ship in the next tagged release; please upgrade to the latest release
before reporting.

## What grimoire does with your secrets

- Store credentials live in the OS keychain, or in `~/.config/grimoire/credentials.toml`
  written with `0600` permissions — never in the repo. `credentials.toml` and
  `*.bak` are git-ignored as defence in depth.
- No credential or token is ever printed; secret-bearing fields are routed
  through `internal/secret`.

## Automated safeguards

Every pull request runs these guardrails in CI (see `.github/workflows/`); the
local one-command equivalent is `make audit`:

- **Tests with the race detector** — `make test-race`.
- **Lint, including `gosec`** — `golangci-lint` (pinned via Docker) runs static
  analysis plus the `gosec` security checker.
- **Vulnerability scan** — `govulncheck` flags dependencies with known CVEs.
- **Secret scan** — `gitleaks` scans the working tree for committed secrets.
- **Workflow lint** — `actionlint` checks the GitHub Actions workflows for
  errors and security smells (e.g. script injection via untrusted input).
- **Dead code** — `deadcode` keeps unreachable code from accumulating.

Reader content isolation: books are untrusted input. The Reader's handler (the
desktop app's in-process asset server) sends a `Content-Security-Policy` that
only allows its own scripts, so JavaScript
embedded in an EPUB or MOBI file never runs (see `docs/ARCHITECTURE.md` §15.2);
the e2e suite verifies it with a fixture book that tries.

Supply-chain hygiene: GitHub Actions are pinned by commit SHA, workflows run
with least-privilege `permissions`, read-only jobs check out with
`persist-credentials: false` so the `GITHUB_TOKEN` isn't left on disk, and
Dependabot keeps Go modules and Actions current.

## Recommended repository settings

These are enforced through GitHub settings rather than files, and complement the
automation above:

- Protect `main` with a ruleset: require the CI checks
  (`test`, `lint`, `vuln`, `deadcode`, `secrets`) to pass, require a pull request
  with review from Code Owners (see `.github/CODEOWNERS`), and block force-pushes.
- Keep GitHub's native secret scanning and push protection enabled.
