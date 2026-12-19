import type { TOCItem } from "foliate-js/view.js";
import { useEffect, useRef } from "react";
import { useI18n } from "../i18n";

// The book's own table of contents, as a drawer over the left edge of the
// reading area. The entry for the chapter being read is marked with
// aria-current, highlighted, and scrolled into view when the panel opens.
export default function TocPanel({
  toc,
  currentHref,
  onSelect,
  onClose,
}: {
  toc: TOCItem[];
  currentHref: string | undefined;
  onSelect: (href: string) => void;
  onClose: () => void;
}) {
  const navRef = useRef<HTMLElement>(null);
  const { t } = useI18n();
  // Only on open: following the reader around while the panel is open would
  // fight the user's own scrolling.
  useEffect(() => {
    navRef.current
      ?.querySelector('[aria-current="location"]')
      ?.scrollIntoView?.({ block: "center" });
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  return (
    <nav
      ref={navRef}
      aria-label={t.reader.toc}
      className="absolute inset-y-0 left-0 z-20 flex w-80 max-w-[85vw] flex-col border-r border-parchment-200 bg-white shadow-xl dark:border-midnight-600 dark:bg-midnight-700"
    >
      <div className="flex items-center justify-between border-b border-parchment-200 px-4 py-3 dark:border-midnight-600">
        <span className="text-[13px] font-semibold text-ink-900 dark:text-parchment-dark-100">
          {t.toc.title}
        </span>
        <button
          type="button"
          onClick={onClose}
          className="text-xs text-ink-500 hover:text-ink-900 dark:text-parchment-dark-500 dark:hover:text-parchment-dark-100"
        >
          {t.common.close}
        </button>
      </div>
      <div className="flex-1 overflow-y-auto py-2">
        {toc.length === 0 ? (
          <p className="px-4 py-2 text-[13px] text-ink-500 dark:text-parchment-dark-500">
            {t.toc.empty}
          </p>
        ) : (
          <TocList items={toc} depth={0} currentHref={currentHref} onSelect={onSelect} />
        )}
      </div>
    </nav>
  );
}

function TocList({
  items,
  depth,
  currentHref,
  onSelect,
}: {
  items: TOCItem[];
  depth: number;
  currentHref: string | undefined;
  onSelect: (href: string) => void;
}) {
  return (
    <ul>
      {items.map((item, i) => {
        const current = item.href === currentHref;
        return (
          // TOC hrefs aren't guaranteed unique (two labels can point at the
          // same section), and the list is static for an open book.
          // biome-ignore lint/suspicious/noArrayIndexKey: see comment above
          <li key={`${item.href}-${i}`}>
            <button
              type="button"
              aria-current={current ? "location" : undefined}
              onClick={() => onSelect(item.href)}
              style={{ paddingLeft: `${16 + depth * 14}px` }}
              className={`block w-full py-1.5 pr-4 text-left text-[13px] leading-snug transition ${
                current
                  ? "bg-arcane-500/10 font-semibold text-arcane-600 dark:bg-arcane-300/10 dark:text-arcane-200"
                  : "text-ink-700 hover:bg-parchment-200/60 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
              }`}
            >
              {item.label}
            </button>
            {item.subitems && item.subitems.length > 0 && (
              <TocList
                items={item.subitems}
                depth={depth + 1}
                currentHref={currentHref}
                onSelect={onSelect}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}
