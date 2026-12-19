// The reflowable reader's keyboard shortcuts — one table for both the key
// handling and the "?" overlay that lists them, so the two can't disagree.

export type ReaderAction =
  | "prev"
  | "next"
  | "toc"
  | "settings"
  | "search"
  | "fullscreen"
  | "shortcuts";

export const SHORTCUTS: { keys: string[]; label: string }[] = [
  { keys: ["→", "Page Down", "Space"], label: "Next page" },
  { keys: ["←", "Page Up", "Shift Space"], label: "Previous page" },
  { keys: ["T"], label: "Table of contents" },
  { keys: ["A"], label: "Reading settings" },
  { keys: ["/"], label: "Search in book" },
  { keys: ["F"], label: "Full screen" },
  { keys: ["?"], label: "Show these shortcuts" },
  { keys: ["Esc"], label: "Close a panel" },
];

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
    default:
      return null;
  }
}
