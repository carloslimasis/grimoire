// The reflowable reading canvas's light/dark colours — used both inside the
// book (readerStyles.ts, injected into every section) and by the page around
// it (EpubReaderPage), so the two layers never drift apart into two slightly
// different "off-white". codeBackground / link / rule replace the publisher's
// hard-coded code boxes and link colours, which are unreadable on the dark
// canvas.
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
