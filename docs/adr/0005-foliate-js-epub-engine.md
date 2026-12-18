# ADR 0005 — foliate-js renders EPUB (and Kindle formats); pdf.js keeps PDF

**Status:** Accepted (implementation pending)

The Reader rendered EPUB through react-reader on top of epub.js. epub.js has
been effectively unmaintained since 0.3.93, and react-reader's built-in chrome
caused the worst usability defects found in review (an invisible swipe overlay
that blocks links and text selection, a stock TOC sidebar we can't style). We
are replacing both with **foliate-js** (MIT, the engine behind the Foliate and
Readest readers) under a Reader-owned UI. foliate-js publishes no releases and
warns its API may change, so we **pin a specific commit** and upgrade
deliberately. Its PDF adapter is experimental, so **PDF stays on pdf.js**
(react-pdf).

## Considered Options

- **Keep epub.js, drop react-reader** — removes the chrome problems but keeps
  an engine nobody maintains, and annotations (planned for v1.1) would be built
  on it.
- **Readium (the engine behind Thorium)** — the most complete, but far heavier
  and more complex than a single-user reader needs.

## Consequences

- foliate-js also reads MOBI/AZW3, which removes the technical reason
  ADR-0003 gave for skipping `.mobi` files in the catalog; the Shelf shows and
  opens them from v1.
- Saved EPUB positions are EPUB CFIs in both engines, so existing
  `reader-progress.json` entries should carry over.
