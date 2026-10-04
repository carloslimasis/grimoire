import { describe, expect, it } from "vitest";
import { readerChromeStyle } from "./readerChromeStyle";
import { READING_COLORS } from "./readingColors";

describe("readerChromeStyle", () => {
  it("sets the reader area background to the theme's reading background", () => {
    expect(readerChromeStyle("light").readerArea?.backgroundColor).toBe(
      READING_COLORS.light.background,
    );
    expect(readerChromeStyle("dark").readerArea?.backgroundColor).toBe(
      READING_COLORS.dark.background,
    );
  });

  it("hides react-reader's own title area and prev/next arrows", () => {
    const style = readerChromeStyle("light");
    expect(style.titleArea?.display).toBe("none");
    expect(style.arrow?.display).toBe("none");
  });

  it("uses a different TOC palette per theme", () => {
    const light = readerChromeStyle("light");
    const dark = readerChromeStyle("dark");
    expect(light.tocArea?.background).not.toBe(dark.tocArea?.background);
    expect(light.tocAreaButton?.color).not.toBe(dark.tocAreaButton?.color);
  });
});
