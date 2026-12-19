# ADR 0001 — Hybrid scraping strategy per platform

**Status:** Accepted

## Context

Grimoire must discover and download ebooks from four platforms. Each platform differs in how it renders its library and exposes download links: some have discoverable internal JSON APIs, some render with JavaScript, some serve static HTML. A single scraping approach cannot be both simple and reliable across all four.

## Decision

Use a different Scraping Strategy per Platform, picking whichever is the cheapest reliable option for that Platform:

- **Manning** — HTTP client + HTML fragment parsing. CAS form login at `login.manning.com/cas/login`; the dashboard exposes purchased books via `getLicensesAjax`, which returns bare `<tr>` rows that we wrap in a `<table>` and parse with `golang.org/x/net/html`.
- **Pragprog** — Rod headless browser. After Pragprog's 2020 migration to SendOwl, the customer portal is JS-rendered and there is no public JSON API; the order list is embedded in `#ordersjson[data-orders]` and each order's download links live on a separate per-order page.
- **Casa do Código** — Rod headless browser. Site is JS-rendered with no public API; login uses email + order number, and the library page is reached only after the Java EE server rewrites URLs with a `;jsessionid=` path parameter.
- **Humble Bundle** — HTTP client against the JSON API at `humblebundle.com/api/v1/order/{key}`. Requires a Session Cookie (`_simpleauth_sess`) supplied by the user via `credentials.toml`; scripted login is unreliable because of Humble's anti-bot stack. *Superseded for Humble by ADR-0007 (November 2026): the API is gone; still plain HTTP with a pasted cookie, now reading the site's Next.js payloads.*

## Alternatives considered

- **Browser automation for all platforms** — uniform but slow, makes Chromium a runtime dependency even for Platforms that don't need it, and harder to debug than a plain HTTP call.
- **HTTP + HTML parser for all platforms** — breaks on JS-rendered sites (Casa do Código and post-2020 Pragprog). Even on Manning, the markup is more volatile than the licenses endpoint's shape.
- **Scripted login for Humble Bundle** — pursued briefly, abandoned. Humble's Cloudflare-fronted login flow detects automation reliably; manual cookie copy via DevTools is the practical compromise (see CONTEXT.md `Session Cookie`).

## Consequences

- Three distinct integration patterns to maintain (HTTP+HTML, Rod, HTTP+JSON). Platform-specific breakage is isolated — a Manning markup change does not affect Pragprog.
- Rod (and therefore Chromium) is a required runtime dependency, used by two of four current Platforms.
- Two Rod-based Platforms must follow the launch-work-close pattern in `New()` so we never hold two browsers concurrently — having both alive at once causes the upstream sessions to invalidate each other. The constraint is enforced in code, not in this ADR; see `internal/platform/pragprog/pragprog.go` and `internal/platform/casadocodigo/casadocodigo.go`.
- New Platforms (e.g., the planned Leanpub addition) must be evaluated individually to pick the right strategy.
