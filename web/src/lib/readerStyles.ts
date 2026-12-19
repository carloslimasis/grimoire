import type { Typography } from "../types";
import { DEFAULT_TYPOGRAPHY, type Palette } from "./readerSettings";
import { READING_COLORS } from "./readingColors";

const FONT_STACKS: Record<Typography["font"], string | null> = {
  publisher: null, // keep the book's own fonts
  serif: '"Fraunces", Georgia, serif',
  sans: '"IBM Plex Sans", ui-sans-serif, system-ui, sans-serif',
};

// The stylesheet foliate-js injects into every book section (renderer.
// setStyles), regenerated when the page theme or a typography setting
// changes.
//
// !important is necessary, not just convenient: these rules override
// arbitrary CSS baked into whatever book is open (every publisher ships its
// own fonts, line-heights and colours), and a normal cascade would lose to
// the book's own more specific selectors.
//
// Section documents are blob: URLs, which can't resolve relative URLs, so the
// self-hosted fonts are referenced by absolute URL (same origin, allowed by
// the server's CSP).
export function readerCSS(
  palette: Palette,
  typography: Typography = DEFAULT_TYPOGRAPHY,
  origin: string = window.location.origin,
): string {
  const c = READING_COLORS[palette];
  const font = FONT_STACKS[typography.font];
  const lineHeight = typography.line_height;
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
@font-face {
  font-family: "IBM Plex Sans";
  font-style: normal;
  font-weight: 100 700;
  src: url("${origin}/fonts/ibm-plex-sans-variable.woff2") format("woff2");
}

html {
  color-scheme: ${palette === "dark" ? "dark" : "light"};
  /* Scales every rem/em-based size the book uses. */
  font-size: ${typography.font_size}% !important;
}
html, body {
  color: ${c.color} !important;
  background: ${c.background} !important;
}
body {
  ${font ? `font-family: ${font} !important;` : ""}
  line-height: ${lineHeight} !important;
}
/* Publishers set line-height and alignment on paragraphs, not just body. */
p, li, dd, blockquote {
  line-height: ${lineHeight} !important;
}
p {
  text-align: ${typography.justify ? "justify" : "start"} !important;
  hyphens: ${typography.justify ? "auto" : "manual"} !important;
  -webkit-hyphens: ${typography.justify ? "auto" : "manual"} !important;
}

/* Code listings — the content programming books are read for: a monospace
   stack, a tight line-height (the body's is inherited and double-spaces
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

/* Footnotes open in a popup from their reference (EpubReaderPage), so the
   note itself doesn't also sit in the running text. *| matches the epub:
   namespace without declaring it (@namespace would have to come first). */
aside[*|type~="footnote"], aside[role~="doc-footnote"] {
  display: none !important;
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
