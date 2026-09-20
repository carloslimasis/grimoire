import { ReactReaderStyle, type IReactReaderStyle } from "react-reader";
import { READING_COLORS } from "./readingColors";

// react-reader ships its own inline-styled chrome (a white inset "reader
// area", a centered title, big default prev/next text arrows, a TOC
// hamburger + sidebar) on top of whatever the page around it looks like.
// Left alone it shows through as a plain white box regardless of the app's
// theme, and duplicates controls EpubReaderPage already draws itself (the
// book title in its own header, circular chevron nav buttons calling
// rendition.prev()/next()) — so this reshapes react-reader's own style
// object rather than fighting it with CSS overrides.
const PALETTE = {
  light: {
    tocBg: "#fffdf8",
    tocBorder: "#e6dac3",
    tocText: "#3a311f",
    tocBar: "#6e6152",
  },
  dark: {
    tocBg: "#201812",
    tocBorder: "#382c1e",
    tocText: "#e7dac0",
    tocBar: "#b7a78e",
  },
};

export function readerChromeStyle(theme: "light" | "dark"): IReactReaderStyle {
  const p = PALETTE[theme];
  return {
    ...ReactReaderStyle,
    // Must be opaque, not transparent: react-reader keeps its TOC sidebar
    // in the DOM at all times (it's only ever moved off-screen, never
    // unmounted) sitting directly behind this layer at a lower z-index —
    // a transparent background lets it show through unexpanded, not just
    // hide it like the library's own light/dark backdrop would suggest.
    readerArea: {
      ...ReactReaderStyle.readerArea,
      backgroundColor: READING_COLORS[theme].background,
    },
    reader: {
      ...ReactReaderStyle.reader,
      top: 52,
      left: 24,
      right: 24,
      bottom: 0,
    },
    // The title already lives in EpubReaderPage's own header — showing it
    // again, centered over the page, would just be a duplicate.
    titleArea: {
      ...ReactReaderStyle.titleArea,
      display: "none",
    },
    // EpubReaderPage draws its own circular chevron buttons wired to
    // rendition.prev()/next() — react-reader's large default text arrows
    // would otherwise sit underneath them as a second, unstyled control.
    arrow: {
      ...ReactReaderStyle.arrow,
      display: "none",
    },
    tocArea: {
      ...ReactReaderStyle.tocArea,
      background: p.tocBg,
      borderRight: `1px solid ${p.tocBorder}`,
    },
    tocAreaButton: {
      ...ReactReaderStyle.tocAreaButton,
      color: p.tocText,
      borderBottom: `1px solid ${p.tocBorder}`,
      fontFamily: "'IBM Plex Sans', sans-serif",
    },
    tocButton: {
      ...ReactReaderStyle.tocButton,
      top: 12,
      left: 16,
    },
    tocButtonBar: {
      ...ReactReaderStyle.tocButtonBar,
      background: p.tocBar,
    },
  };
}
