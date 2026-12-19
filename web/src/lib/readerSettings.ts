import type { Typography } from "../types";
import type { READING_COLORS } from "./readingColors";

// What each reading setting means for foliate-js's paginator. The values are
// the closed sets internal/reader/settings.go validates.

export const DEFAULT_TYPOGRAPHY: Typography = {
  font: "serif",
  font_size: 100,
  line_height: 1.7,
  margins: "normal",
  justify: false,
  flow: "paginated",
  spread: "auto",
  theme: "auto",
};

export const MIN_FONT_SIZE = 70;
export const MAX_FONT_SIZE = 200;
const FONT_SIZE_STEP = 10;

/** Labels come from the Interface Language (settings.lineHeights). */
export const LINE_HEIGHTS = [
  { value: 1.4, key: "compact" },
  { value: 1.7, key: "normal" },
  { value: 2.0, key: "relaxed" },
] as const;

export type Palette = keyof typeof READING_COLORS;

/** The page colours to read with: the chosen theme, or the app's mode for "auto". */
export function resolvePalette(theme: Typography["theme"], appTheme: "light" | "dark"): Palette {
  return theme === "auto" ? appTheme : theme;
}

export function stepFontSize(size: number, direction: 1 | -1): number {
  return Math.min(MAX_FONT_SIZE, Math.max(MIN_FONT_SIZE, size + direction * FONT_SIZE_STEP));
}

const MARGINS = {
  narrow: { gap: "4%", maxInlineSize: "900px" },
  normal: { gap: "7%", maxInlineSize: "720px" },
  wide: { gap: "12%", maxInlineSize: "580px" },
} as const;

/** The paginator attributes (foliate-js paginator.js) for these settings. */
export function rendererAttributes(t: Typography): Record<string, string> {
  const m = MARGINS[t.margins];
  return {
    flow: t.flow,
    margin: "48px",
    gap: m.gap,
    "max-inline-size": m.maxInlineSize,
    "max-column-count": t.spread === "single" ? "1" : "2",
  };
}
