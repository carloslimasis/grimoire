import { READING_COLORS } from "./readingColors";

type Theme = "light" | "dark";

// The stylesheet foliate-js injects into every book section (renderer.
// setStyles), regenerated when the theme changes.
//
// !important is necessary, not just convenient: these rules override
// arbitrary CSS baked into whatever book is open (every publisher ships its
// own fonts, line-heights and colours), and a normal cascade would lose to
// the book's own more specific selectors.
//
// Section documents are blob: URLs, which can't resolve relative URLs, so the
// self-hosted fonts are referenced by absolute URL (same origin, allowed by
// the server's CSP).
export function readerCSS(theme: Theme, origin: string = window.location.origin): string {
  const c = READING_COLORS[theme];
  return `
@font-face {
  font-family: "Fraunces";
  font-style: normal;
  font-weight: 300 700;
  src: url("${origin}/fonts/fraunces-variable.woff2") format("woff2");
}
@font-face {
  font-family: "Fraunces";
  font-style: italic;
  font-weight: 300 700;
  src: url("${origin}/fonts/fraunces-italic-variable.woff2") format("woff2");
}

html {
  color-scheme: ${theme};
}
html, body {
  color: ${c.color} !important;
  background: ${c.background} !important;
}
body {
  font-family: "Fraunces", Georgia, serif !important;
  line-height: 1.8 !important;
}

/* Code listings — the content programming books are read for: a monospace
   stack, a tight line-height (the body's 1.8 is inherited and double-spaces
   code), soft-wrapping inside the column instead of overflowing into the next
   one, and the reader's own code colours instead of the publisher's
   light-grey boxes, which are unreadable on the dark canvas. */
pre, code, kbd, samp, tt {
  font-family: ui-monospace, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace !important;
  line-height: 1.45 !important;
  color: inherit !important;
}
pre {
  white-space: pre-wrap !important;
  overflow-wrap: anywhere !important;
  max-width: 100% !important;
  box-sizing: border-box !important;
  background: ${c.codeBackground} !important;
  border-color: ${c.rule} !important;
  padding: 0.6em 0.8em;
  border-radius: 4px;
}
:not(pre) > code {
  background: ${c.codeBackground} !important;
  padding: 0.1em 0.3em;
  border-radius: 3px;
}
pre code {
  background: transparent !important;
}

a {
  color: ${c.link} !important;
}

/* Publisher heading colours are chosen for a white page; follow the canvas. */
h1, h2, h3, h4, h5, h6 {
  color: inherit !important;
}

/* Tables and sidebars ship with light backgrounds baked in. */
table, th, td, aside, blockquote {
  background: transparent !important;
  color: inherit !important;
  border-color: ${c.rule} !important;
}
`;
}
