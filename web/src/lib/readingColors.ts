// The EPUB reading canvas's light/dark colors — shared between
// EpubReaderPage (applied inside the iframe via rendition.themes.override)
// and readerChromeStyle (applied to react-reader's own outer chrome), so
// the two layers never drift apart into two slightly different "off-white".
//
// codeBackground / link / rule reach public/reader-theme.css as CSS custom
// properties (see readingThemeOverrides): publishers hard-code light-grey
// code boxes and dark link colours that become unreadable on the dark canvas,
// so the stylesheet replaces them with these per-theme values.
export const READING_COLORS = {
  light: {
    color: "#362b1d",
    background: "#fbf6ea",
    codeBackground: "#f1e8d6",
    link: "#5b3a8e",
    rule: "#e0d3bb",
  },
  dark: {
    color: "#e7dac0",
    background: "#16110c",
    codeBackground: "#241b13",
    link: "#c9b2ef",
    rule: "#3a2e20",
  },
} as const;

/** Property/value pairs to pass to epub.js's rendition.themes.override. */
export function readingThemeOverrides(theme: "light" | "dark"): [string, string][] {
  const c = READING_COLORS[theme];
  return [
    ["color", c.color],
    ["background", c.background],
    ["--grimoire-code-bg", c.codeBackground],
    ["--grimoire-link", c.link],
    ["--grimoire-rule", c.rule],
  ];
}
