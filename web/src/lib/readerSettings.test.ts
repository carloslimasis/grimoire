import { describe, expect, it } from "vitest";
import {
  DEFAULT_TYPOGRAPHY,
  MAX_FONT_SIZE,
  MIN_FONT_SIZE,
  rendererAttributes,
  resolvePalette,
  stepFontSize,
} from "./readerSettings";

describe("readerSettings", () => {
  it("'auto' follows the app's mode; anything else is used as-is", () => {
    expect(resolvePalette("auto", "dark")).toBe("dark");
    expect(resolvePalette("auto", "light")).toBe("light");
    expect(resolvePalette("sepia", "dark")).toBe("sepia");
  });

  it("steps the font size within bounds", () => {
    expect(stepFontSize(100, 1)).toBe(110);
    expect(stepFontSize(100, -1)).toBe(90);
    expect(stepFontSize(MAX_FONT_SIZE, 1)).toBe(MAX_FONT_SIZE);
    expect(stepFontSize(MIN_FONT_SIZE, -1)).toBe(MIN_FONT_SIZE);
  });

  it("maps layout settings to paginator attributes", () => {
    expect(rendererAttributes(DEFAULT_TYPOGRAPHY)).toEqual({
      flow: "paginated",
      margin: "48px",
      gap: "7%",
      "max-inline-size": "720px",
      "max-column-count": "2",
    });
    const custom = rendererAttributes({
      ...DEFAULT_TYPOGRAPHY,
      flow: "scrolled",
      spread: "single",
      margins: "wide",
    });
    expect(custom).toMatchObject({ flow: "scrolled", "max-column-count": "1", gap: "12%" });
  });
});
