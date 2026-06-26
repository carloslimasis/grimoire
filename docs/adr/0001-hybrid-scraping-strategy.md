# ADR 0001 — Hybrid scraping strategy per platform

**Status:** Accepted

## Context

Grimoire must discover and download ebooks from four platforms. Each platform differs in how it renders its library and exposes download links: some have discoverable internal JSON APIs, some render with JavaScript, some serve static HTML. A single scraping approach cannot be both simple and reliable across all four.

## Decision

Use a different scraping strategy per platform:

- **Manning** — internal JSON API (reverse-engineered from browser network traffic)
- **Pragprog** — internal JSON API (same approach)
- **Casa do Código** — Rod headless browser automation (site is JS-rendered with no clean API)
- **Humble Bundle** — plain HTTP client against static order pages (pages are server-rendered, no login required with an Order Key)

## Alternatives considered

- **Browser automation for all platforms** — Rod everywhere would be uniform but slow, requires Chromium as a runtime dependency for platforms that don't need it, and is harder to debug than a plain HTTP call.
- **HTTP + HTML parser for all platforms** — Breaks on JS-rendered sites (Casa do Código). Manning and Pragprog's APIs are more stable than their HTML markup.

## Consequences

- Three distinct integration patterns to maintain. Platform-specific breakage is isolated — a Manning API change doesn't affect Pragprog.
- Rod (and therefore Chromium) is a required dependency, even though only one platform uses it.
- New platforms must be evaluated individually to pick the right strategy.
