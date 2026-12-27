import { useEffect, useId, useRef, useState } from "react";

export interface BookMenuItem {
  label: string;
  /** The key that does the same, shown beside the label. */
  shortcut?: string;
  onSelect: () => void;
}

// The "⋯" menu of a Book, on its Shelf card and in the reader. Opens with the
// focus on its first item; the arrow keys, Home and End move through it.
// Closes on a choice, Escape, Tab or a click elsewhere.
export default function BookMenu({
  label,
  items,
  buttonClassName,
}: {
  /** The button's accessible name. */
  label: string;
  items: BookMenuItem[];
  buttonClassName: string;
}) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    const entries = () =>
      Array.from(menuRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? []);
    entries()[0]?.focus();

    const onPointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        // Escape closes the menu, not the panel or full screen behind it.
        e.stopPropagation();
        setOpen(false);
        buttonRef.current?.focus();
        return;
      }
      if (!menuRef.current?.contains(e.target as Node)) return;
      if (e.key === "Tab") {
        setOpen(false);
        return;
      }
      // While the menu has the focus its keys are its own: an arrow moves
      // through it instead of turning the page.
      e.stopPropagation();
      const all = entries();
      const at = all.indexOf(e.target as HTMLElement);
      const to =
        e.key === "ArrowDown"
          ? (at + 1) % all.length
          : e.key === "ArrowUp"
            ? (at - 1 + all.length) % all.length
            : e.key === "Home"
              ? 0
              : e.key === "End"
                ? all.length - 1
                : null;
      if (to === null) return;
      e.preventDefault();
      all[to]?.focus();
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
        ref={buttonRef}
        type="button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((o) => !o)}
        className={buttonClassName}
      >
        <span aria-hidden="true" className="font-bold leading-none tracking-[0.08em]">
          ···
        </span>
      </button>
      {open && (
        <div
          ref={menuRef}
          id={menuId}
          role="menu"
          className="absolute right-0 top-full z-40 mt-1 min-w-44 rounded-lg border border-parchment-200 bg-parchment-50 py-1 shadow-lg dark:border-midnight-600 dark:bg-midnight-700"
        >
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              tabIndex={-1}
              onClick={() => {
                setOpen(false);
                item.onSelect();
              }}
              className="flex w-full items-center justify-between gap-6 whitespace-nowrap px-3 py-1.5 text-left text-[13px] text-ink-700 hover:bg-parchment-200/60 focus:bg-parchment-200/60 focus:outline-none dark:text-parchment-dark-300 dark:hover:bg-midnight-800 dark:focus:bg-midnight-800"
            >
              {item.label}
              {item.shortcut && (
                <span
                  aria-hidden="true"
                  className="font-sans text-[11.5px] text-ink-500 dark:text-parchment-dark-500"
                >
                  {item.shortcut}
                </span>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
