// The reflowable reader's keyboard shortcuts — one table for both the key
// handling and the "?" overlay that lists them, so the two can't disagree.

import type { Messages } from "../i18n/en";

export type ReaderAction =
  | "prev"
  | "next"
  | "toc"
  | "settings"
  | "search"
  | "fullscreen"
  | "shortcuts"
  | "bookmark"
  | "annotations"
  | "zoomIn"
  | "zoomOut"
  | "zoomReset";

// A (settings) and T (contents) mean the same in both readers; the PDF
// reader has no settings panel, so A does nothing there.
export function shortcuts(t: Messages["shortcuts"]): { keys: string[]; label: string }[] {
  const k = t.keys;
  return [
    { keys: ["→", k.pageDown, k.space], label: t.nextPage },
    { keys: ["←", k.pageUp, k.shiftSpace], label: t.previousPage },
    { keys: ["T"], label: t.toc },
    { keys: ["A"], label: t.settings },
    { keys: ["/"], label: t.search },
    { keys: ["+", "−"], label: t.size },
    { keys: ["0"], label: t.resetSize },
    { keys: ["F"], label: t.fullScreen },
    { keys: ["B"], label: t.bookmark },
    { keys: ["N"], label: t.annotations },
    { keys: ["?"], label: t.showShortcuts },
    { keys: ["Esc"], label: t.closePanel },
  ];
}

/**
 * The action a keydown asks for, or null. Typing in a field, and chords with
 * Ctrl/Cmd/Alt (the browser's and the OS's own shortcuts), are left alone.
 */
export function actionForKey(e: KeyboardEvent): ReaderAction | null {
  if (e.ctrlKey || e.metaKey || e.altKey) return null;
  const target = e.target as HTMLElement | null;
  if (target?.closest?.("input, textarea, select, [contenteditable='true']")) return null;
  // Space on a focused button or link activates it, as it should.
  if (e.key === " " && target?.closest?.("button, a[href]")) return null;
  switch (e.key) {
    case "ArrowRight":
    case "PageDown":
      return "next";
    case "ArrowLeft":
    case "PageUp":
      return "prev";
    case " ":
      return e.shiftKey ? "prev" : "next";
    case "t":
    case "T":
      return "toc";
    case "a":
    case "A":
      return "settings";
    case "/":
      return "search";
    case "f":
    case "F":
      return "fullscreen";
    case "?":
      return "shortcuts";
    case "b":
    case "B":
      return "bookmark";
    case "n":
    case "N":
      return "annotations";
    case "+":
    case "=":
      return "zoomIn";
    case "-":
      return "zoomOut";
    case "0":
      return "zoomReset";
    default:
      return null;
  }
}
