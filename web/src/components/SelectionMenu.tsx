import { useI18n } from "../i18n";
import { HIGHLIGHT_COLORS } from "../lib/annotations";
import type { HighlightColor } from "../types";

const COLORS = Object.keys(HIGHLIGHT_COLORS) as HighlightColor[];

// The small toolbar over a text selection in the book: highlight in a colour,
// highlight and write a note, or copy. Positioned (in the reading area's
// coordinates) above the selection, centred on it.
export default function SelectionMenu({
  x,
  y,
  onHighlight,
  onNote,
  onCopy,
}: {
  x: number;
  y: number;
  onHighlight: (color: HighlightColor) => void;
  onNote: () => void;
  onCopy: () => void;
}) {
  const { t } = useI18n();
  return (
    <div
      role="toolbar"
      aria-label={t.annotations.selection}
      className="absolute z-30 flex -translate-x-1/2 -translate-y-full items-center gap-1 rounded-xl border border-parchment-200 bg-white px-2 py-1.5 shadow-lg dark:border-midnight-600 dark:bg-midnight-700"
      style={{ left: x, top: Math.max(y - 8, 44) }}
      // Keeps the click from collapsing the book's selection first.
      onPointerDown={(e) => e.preventDefault()}
    >
      {COLORS.map((c) => (
        <button
          key={c}
          type="button"
          aria-label={t.annotations.highlightIn(t.annotations.colors[c])}
          onClick={() => onHighlight(c)}
          className="h-5 w-5 rounded-full border border-black/10 transition hover:scale-110"
          style={{ background: HIGHLIGHT_COLORS[c] }}
        />
      ))}
      <span className="mx-1 h-4 w-px bg-parchment-200 dark:bg-midnight-600" aria-hidden="true" />
      <button
        type="button"
        onClick={onNote}
        className="rounded px-1.5 py-0.5 text-[12px] font-medium text-ink-700 hover:bg-parchment-200/70 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
      >
        {t.annotations.note}
      </button>
      <button
        type="button"
        onClick={onCopy}
        className="rounded px-1.5 py-0.5 text-[12px] font-medium text-ink-700 hover:bg-parchment-200/70 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
      >
        {t.common.copy}
      </button>
    </div>
  );
}
