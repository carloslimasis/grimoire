import { describe, expect, it } from "vitest";
import { readerCSS } from "./readerStyles";
import { READING_COLORS } from "./readingColors";

describe("readerCSS", () => {
  it("uses the theme's canvas and code colours", () => {
    const css = readerCSS("dark", "http://127.0.0.1:8080");
    expect(css).toContain(`background: ${READING_COLORS.dark.background} !important`);
    expect(css).toContain(`background: ${READING_COLORS.dark.codeBackground} !important`);
    expect(css).toContain("color-scheme: dark");
  });

  it("references fonts by absolute URL so blob: section documents can load them", () => {
    const css = readerCSS("light", "http://127.0.0.1:8080");
    expect(css).toContain('url("http://127.0.0.1:8080/fonts/fraunces-variable.woff2")');
    expect(css).not.toMatch(/url\("\/fonts/);
  });

  it("does not style a drop cap", () => {
    expect(readerCSS("light", "http://x")).not.toContain("first-letter");
  });
});
