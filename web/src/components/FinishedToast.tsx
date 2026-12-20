import { useEffect } from "react";
import { useI18n } from "../i18n";

const SHOWN_FOR_MS = 8000;

// "Marked as finished · Undo", shown when the reader reaches the last page
// (ADR-0009). The undo covers someone who only jumped to the end to look.
export default function FinishedToast({
  onUndo,
  onDismiss,
}: {
  onUndo: () => void;
  onDismiss: () => void;
}) {
  const { t } = useI18n();
  useEffect(() => {
    const timer = setTimeout(onDismiss, SHOWN_FOR_MS);
    return () => clearTimeout(timer);
  }, [onDismiss]);
  return (
    <div
      role="status"
      className="absolute bottom-16 left-1/2 z-30 flex -translate-x-1/2 items-center gap-3 rounded-full bg-ink-900 py-1.5 pl-4 pr-1.5 text-[12.5px] text-parchment-100 shadow-lg dark:bg-parchment-dark-100 dark:text-midnight-900"
    >
      <span>{t.finished.marked}</span>
      <button
        type="button"
        onClick={onUndo}
        className="rounded-full px-2.5 py-1 font-semibold text-arcane-200 hover:bg-white/10 dark:text-arcane-600 dark:hover:bg-black/10"
      >
        {t.finished.undo}
      </button>
    </div>
  );
}
