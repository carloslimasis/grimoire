// The EPUB reading canvas's light/dark colors — shared between
// EpubReaderPage (applied inside the iframe via rendition.themes.override)
// and readerChromeStyle (applied to react-reader's own outer chrome), so
// the two layers never drift apart into two slightly different "off-white".
export const READING_COLORS = {
  light: { color: "#362b1d", background: "#fbf6ea" },
  dark: { color: "#e7dac0", background: "#16110c" },
} as const;
