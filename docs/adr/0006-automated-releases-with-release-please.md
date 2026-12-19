# ADR 0006 — Releases are cut by a release-please PR; versions come from Conventional Commits

**Status:** Accepted

Releases used to be manual: someone wrote an annotated `vX.Y.Z` tag and pushed
it, and `release.yml` built and published everything. That happened three
times (v0.1.0–v0.2.1, July 2026), and then 22 merged PRs, security bumps
included, sat unreleased because nobody got round to tagging. Every subject on
`main` was already a Conventional Commit, so the version and the notes could
be derived instead of decided by hand.

## Decision

- **A bot-maintained release PR** ([release-please]). On every push to `main`,
  `release-please.yml` opens or updates one PR that bumps
  `.release-please-manifest.json` and `CHANGELOG.md`. Merging it creates the
  tag and the GitHub Release. A human still decides *when* to release, by
  merging that PR.
- **The version comes from Conventional Commits, with 0.x rules:** `fix`/`perf`
  → patch; `feat` → minor; `feat!` / `BREAKING CHANGE` → minor while we're
  below 1.0 (`bump-minor-pre-major`). On their own, `docs`, `ci`, `test`,
  `build`, `chore`, `refactor` and `style` don't produce a release.
- **The convention is enforced:** the repo only allows squash merges, the PR
  title becomes the commit subject, and `pr-title.yml` fails any PR whose
  title isn't a Conventional Commit. That's a workflow of its own, not a job
  in `ci.yml`, because it has to re-run on `edited` and retitling a PR
  shouldn't re-run the whole CI. The private free-plan repo has no branch
  protection, so this check is advisory: don't merge red.
- **One version for everything.** The CLI, the reader image and the desktop
  app share one `vX.Y.Z` tag. There are no per-component tags.
- **`GITHUB_TOKEN` only, no PAT or App.** Tags and releases created with
  `GITHUB_TOKEN` don't trigger other workflows, so `release.yml` also accepts
  `workflow_call` (with a `tag` input), and `release-please.yml` calls it when
  `release_created`. The `push: tags` trigger stays as a manual fallback.
  Accepted cost: the release PR, being opened by `GITHUB_TOKEN`, gets no CI.
  It only touches `CHANGELOG.md` and the manifest, and `verify` still gates the
  build.
- **release-please is the only source of release notes.** goreleaser's
  changelog is disabled, and `release.mode: keep-existing` makes goreleaser
  upload into the release release-please created without rewriting it.
- **The tag is the only source of the version number.** Binaries get it via
  ldflags, and the desktop packaging fills `Info.plist`/nfpm from `VERSION`.
  The `release-type` is `go`, so release-please writes no version file. The
  one leftover literal, `web/package.json`, is set to `0.0.0` (a private,
  never-published package) and means nothing.
- **Bootstrap:** the manifest starts at `0.2.1` and `bootstrap-sha` points at
  `v0.2.1`, so the first release PR proposes v0.3.0 with only the changes made
  since then.

## Alternatives considered

- **Keep tagging by hand.** This is what produced the five-month backlog.
- **Tag automatically on every releasable merge** (semantic-release style).
  It takes away the choice of when to release and spreads half-finished
  multi-PR features over several versions.
- **A PAT or GitHub App token**, so that the release PR gets CI and the tag
  push fires `release.yml` unchanged. That's one more long-lived secret to
  rotate and protect, for a PR that only changes the changelog.
- **Keep goreleaser's notes.** Then `CHANGELOG.md` and the release body would
  come from two generators with different grouping rules.

## Consequences

- To release, merge the open `chore(main): release X.Y.Z` PR. To force a
  specific version, put `Release-As: X.Y.Z` in a commit body.
- A PR whose title says `chore:` but ships user-visible changes won't produce a
  release. The title is the release decision, so pick the type with care.
- Repo settings this depends on (applied by hand, outside the code): squash
  only, squash title = PR title, and "Allow GitHub Actions to create and
  approve pull requests" turned on.
- The manual fallback (`git push origin vX.Y.Z`) still works. goreleaser then
  creates the release itself, with an empty body, and the manifest has to be
  bumped by hand to match.

[release-please]: https://github.com/googleapis/release-please
