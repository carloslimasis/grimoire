# ADR 0007 — Humble Bundle: read the rebuilt Next.js site, not an API

**Status:** Accepted (pending verification against a live account)

In November 2026 Humble rebuilt its site on Next.js and removed the JSON API
grimoire used (`/api/v1/order/<key>` now answers 404). There is no replacement
public API. grimoire now reads the same pages the browser does, over plain
HTTP, still with no browser automation:

- **Auth** — the session is an Ory Kratos cookie named `ory_session_<suffix>`,
  where the suffix varies per account. The user pastes it as `name=value` and
  grimoire sends it verbatim. The old `_simpleauth_sess` value no longer
  authenticates, so a bare value is rejected with a hint.
- **Library** — `GET /home/library` with `RSC: 1` returns the React Server
  Components ("flight") payload, which lists every purchase under
  `bundleItems`. Order Keys are no longer needed and `order_keys` is ignored.
- **Purchase** — `GET /home/library/<id>` embeds the flight payload in
  `self.__next_f.push(...)` calls; `userLibraryItem.entitlements.downloads[]`
  carries the products. Ebooks are the `download_drm_free` entries with files
  whose `platform` is `ebook` (checked against a live library on 2026-12-19;
  humble-cli's fixtures suggested `key`, which actually holds the product's
  machine name).
- **Download links** — the page lists relative file paths. Signed CDN URLs
  (valid about a day, no cookie needed) come from the page itself when present,
  else from `/home/library/content/<product>`, else from the
  `getSignedUrlsForEntitlements` server action. The action's ID is a hash that
  changes on every Humble deploy, so it is found by name in the page's
  JavaScript chunks once per run.
- **Expired session** — Humble never sends a 401 for this: the library comes
  back 200 with a guest payload (no `bundleItems`), or the request redirects to
  the login host. Both read as "session expired".

The strategy follows [smbl64/humble-cli](https://github.com/smbl64/humble-cli)
v2 (MIT), which adapted first; grimoire reimplements it rather than copying
code or shelling out to that binary.

## Considered Options

- **Wrap humble-cli** — adds an external binary to install and version-track,
  and we would still depend on Humble's internals through it.
- **Rod browser automation** — would survive some markup changes, but makes
  Chromium a requirement for Humble too and runs into the same anti-bot stack
  that ruled out scripted login in ADR-0001.

## Consequences

- grimoire depends on undocumented Next.js internals (flight row format, key
  names, the router-state header, the action name). The next redesign will
  break it again; the code fails with "Humble's site may have changed" or a
  session error rather than silently syncing nothing.
- The payload shapes were taken from humble-cli and Humble's public JS, not
  yet from a captured page of a real account; the fixtures in
  `internal/platform/humblebundle` encode those assumptions.
- A sync reads one page per purchase, spaced out by a short delay, so large
  libraries take longer to list than with the old per-key API.
