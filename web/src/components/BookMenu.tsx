import { useEffect, useId, useRef, useState } from "react";
import { useI18n } from "../i18n";

// The "⋯" menu of a Book, on its Shelf card and in the reader: for now, mark
// it Finished or not (ADR-0009). Closes on a choice, Escape or a click
// elsewhere.
export default function BookMenu({
  label,
  finished,
  onToggleFinished,
  align = "right",
  buttonClassName,
}: {
  /** The button's accessible name. */
  label: string;
  finished: boolean;
  onToggleFinished: () => void;
  align?: "left" | "right";
  buttonClassName: string;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      // Escape closes the menu, not the panel or full screen behind it.
      e.stopPropagation();
      setOpen(false);
    };
    document.addEventListener("pointerdown", onPointer);
    window.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      window.removeEventListener("keydown", onKey, true);
    };
  }, [open]);

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((o) => !o)}
        className={buttonClassName}
      >
        <span aria-hidden="true" className="leading-none tracking-[0.08em]">
          ···
        </span>
      </button>
      {open && (
        <div
          id={menuId}
          role="menu"
          className={`absolute top-full z-40 mt-1 min-w-44 rounded-lg border border-parchment-200 bg-white py-1 shadow-lg dark:border-midnight-600 dark:bg-midnight-700 ${
            align === "right" ? "right-0" : "left-0"
          }`}
        >
          <button
            type="button"
            role="menuitem"
            // Focus the only item, so the keyboard lands in the menu.
            ref={(el) => el?.focus()}
            onClick={() => {
              setOpen(false);
              onToggleFinished();
            }}
            className="block w-full px-3 py-1.5 text-left text-[13px] text-ink-700 hover:bg-parchment-200/60 focus:bg-parchment-200/60 focus:outline-none dark:text-parchment-dark-300 dark:hover:bg-midnight-800 dark:focus:bg-midnight-800"
          >
            {finished ? t.finished.markUnread : t.finished.markFinished}
          </button>
        </div>
      )}
    </div>
  );
}
