import { describe, expect, it } from "vitest";
import { DEFAULT_TYPOGRAPHY } from "./readerSettings";
import { readerCSS } from "./readerStyles";
import { READING_COLORS } from "./readingColors";

const ORIGIN = "http://127.0.0.1:8080";

describe("readerCSS", () => {
  it("uses the palette's canvas and code colours", () => {
    const css = readerCSS("dark", DEFAULT_TYPOGRAPHY, ORIGIN);
    expect(css).toContain(`background: ${READING_COLORS.dark.background} !important`);
    expect(css).toContain(`background: ${READING_COLORS.dark.codeBackground} !important`);
    expect(css).toContain("color-scheme: dark");
  });

  it("renders sepia as a light colour scheme with its own colours", () => {
    const css = readerCSS("sepia", DEFAULT_TYPOGRAPHY, ORIGIN);
    expect(css).toContain(`background: ${READING_COLORS.sepia.background} !important`);
    expect(css).toContain("color-scheme: light");
  });

  it("references fonts by absolute URL so blob: section documents can load them", () => {
    const css = readerCSS("light", DEFAULT_TYPOGRAPHY, ORIGIN);
    expect(css).toContain(`url("${ORIGIN}/fonts/fraunces-variable.woff2")`);
    expect(css).toContain(`url("${ORIGIN}/fonts/ibm-plex-sans-variable.woff2")`);
    expect(css).not.toMatch(/url\("\/fonts/);
  });

  it("applies the chosen font, size and line height", () => {
    const css = readerCSS(
      "light",
      { ...DEFAULT_TYPOGRAPHY, font: "sans", font_size: 130, line_height: 2 },
      ORIGIN,
    );
    expect(css).toMatch(/body \{\s*font-family: "IBM Plex Sans"/);
    expect(css).toContain("font-size: 130% !important");
    expect(css).toContain("line-height: 2 !important");
  });

  it("keeps the book's own fonts for 'publisher'", () => {
    const css = readerCSS("light", { ...DEFAULT_TYPOGRAPHY, font: "publisher" }, ORIGIN);
    expect(css).not.toMatch(/body \{\s*font-family/);
  });

  it("justifies paragraphs only when asked", () => {
    expect(readerCSS("light", { ...DEFAULT_TYPOGRAPHY, justify: true }, ORIGIN)).toContain(
      "text-align: justify !important",
    );
    expect(readerCSS("light", DEFAULT_TYPOGRAPHY, ORIGIN)).toContain(
      "text-align: start !important",
    );
  });

  it("hides footnote asides from the running text", () => {
    expect(readerCSS("light", DEFAULT_TYPOGRAPHY, ORIGIN)).toMatch(
      /aside\[\*\|type~="footnote"\], aside\[role~="doc-footnote"\] \{\s*display: none !important;/,
    );
  });

  it("does not style a drop cap", () => {
    expect(readerCSS("light", DEFAULT_TYPOGRAPHY, ORIGIN)).not.toContain("first-letter");
  });
});
