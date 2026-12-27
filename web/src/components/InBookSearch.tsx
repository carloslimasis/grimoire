import { type FormEvent, useEffect, useRef, useState } from "react";
import { useI18n } from "../i18n";
import { quietButton } from "../lib/quietButton";
import { SearchIcon } from "./icons";

// "target" is opaque to this component — an EPUB CFI for EpubReaderPage, a
// stringified page number for PdfReaderPage (M6) — the reader page knows how
// to interpret it in onJump.
export interface InBookSearchResult {
  target: string;
  excerpt: string;
  /** Where the match is (chapter title), when the reader knows it. */
  label?: string;
}

// Search in the open book: a header button that opens the field and, once
// searched, the matches under it. Escape or a click elsewhere closes it; the
// query and its matches are still there when it opens again.
export default function InBookSearch({
  open,
  onToggle,
  onSearch,
  results,
  searching,
  onJump,
}: {
  open: boolean;
  onToggle: () => void;
  onSearch: (query: string) => void;
  results: InBookSearchResult[];
  searching: boolean;
  onJump: (target: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [searched, setSearched] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const onToggleRef = useRef(onToggle);
  onToggleRef.current = onToggle;
  const { t } = useI18n();

  useEffect(() => {
    if (!open) return;
    inputRef.current?.select();
    const onPointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) onToggleRef.current();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      // Escape closes the search, not the panel or full screen behind it.
      e.stopPropagation();
      onToggleRef.current();
    };
    document.addEventListener("pointerdown", onPointer);
    window.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      window.removeEventListener("keydown", onKey, true);
    };
  }, [open]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!query.trim()) return;
    onSearch(query);
    setSearched(true);
  };

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={onToggle}
        aria-label={t.search.label}
        aria-expanded={open}
        title={t.search.title}
        className={quietButton}
      >
        <SearchIcon className="h-4 w-4" />
      </button>

      {open && (
        <div className="absolute right-0 top-full z-40 mt-1 w-[22rem] max-w-[90vw] rounded-xl border border-parchment-200 bg-parchment-50 p-2 text-ink-900 shadow-lg dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-100">
          <form onSubmit={submit} className="relative flex items-center gap-2">
            <SearchIcon className="pointer-events-none absolute left-3 h-[14px] w-[14px] text-ink-500 dark:text-parchment-dark-500" />
            <input
              ref={inputRef}
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t.search.placeholder}
              aria-label={t.search.label}
              className="min-w-0 flex-1 rounded-lg border border-parchment-200 bg-transparent py-1.5 pl-8 pr-2 text-[13px] placeholder:text-ink-500 focus:border-arcane-500 focus:outline-none focus:ring-2 focus:ring-arcane-500/15 dark:border-midnight-600 dark:placeholder:text-parchment-dark-500 dark:focus:border-arcane-300 dark:focus:ring-arcane-300/20"
            />
            <button
              type="submit"
              className="rounded-lg px-2.5 py-1.5 text-[13px] font-medium text-arcane-500 transition hover:bg-parchment-200/60 dark:text-arcane-300 dark:hover:bg-midnight-800"
            >
              {t.search.submit}
            </button>
          </form>

          {searched && (
            <>
              <p
                aria-live="polite"
                className="px-2 pb-1 pt-2.5 text-xs text-ink-500 dark:text-parchment-dark-500"
              >
                {searching ? t.search.searching : t.search.matches(results.length)}
              </p>
              {/* results is always replaced wholesale on a new search, never
                  reordered in place, and two matches can share the same
                  page/CFI target (e.g. several hits on one PDF page) — an
                  index-based tiebreaker in the key is safe here. */}
              <ul className="flex max-h-80 flex-col gap-1 overflow-y-auto">
                {results.map((r, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: see comment above the list
                  <li key={`${r.target}-${i}`}>
                    <button
                      type="button"
                      onClick={() => {
                        onJump(r.target);
                        onToggle();
                      }}
                      className="w-full rounded-lg px-2 py-1.5 text-left text-xs text-ink-700 hover:bg-parchment-200/60 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
                    >
                      {r.label && (
                        <span className="mb-0.5 block truncate text-[11px] font-medium text-ink-500 dark:text-parchment-dark-500">
                          {r.label}
                        </span>
                      )}
                      …{r.excerpt}…
                    </button>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </div>
  );
}
