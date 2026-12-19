import { forwardRef, useEffect, useRef } from "react";
import { useI18n } from "../i18n";

// The box a footnote is shown in. foliate-js renders the note into its own
// small <foliate-view> (footnotes.js), which has to be in the document while
// it lays out — so the host element is always mounted and only revealed once
// the note has rendered. EpubReaderPage puts the view into it.
const FootnotePopup = forwardRef<
  HTMLDivElement,
  { open: boolean; height: number; background: string; onClose: () => void }
>(function FootnotePopup({ open, height, background, onClose }, hostRef) {
  const closeRef = useRef<HTMLButtonElement>(null);
  const { t } = useI18n();
  // Focus moves to the popup when a note opens (out of the book's frame).
  useEffect(() => {
    if (open) closeRef.current?.focus();
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  return (
    <div
      role="dialog"
      aria-label={t.footnote}
      aria-hidden={!open}
      className={`absolute inset-x-0 bottom-6 z-30 mx-auto w-[min(36rem,calc(100%-3rem))] overflow-hidden rounded-2xl border border-parchment-200 shadow-[0_18px_40px_-16px_rgba(20,14,8,.5)] dark:border-midnight-600 ${
        open ? "" : "pointer-events-none invisible"
      }`}
      style={{ background }}
    >
      <div ref={hostRef} style={{ height }} />
      <button
        ref={closeRef}
        type="button"
        onClick={onClose}
        className="absolute right-3 top-2 rounded-full px-2 py-1 focus-visible:outline-2 focus-visible:outline-arcane-500 text-[12px] font-medium text-ink-500 hover:text-ink-900 dark:text-parchment-dark-500 dark:hover:text-parchment-dark-100"
      >
        {t.common.close}
      </button>
    </div>
  );
});

export default FootnotePopup;
