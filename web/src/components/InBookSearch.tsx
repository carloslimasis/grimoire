import { type FormEvent, useState } from "react";
import { useI18n } from "../i18n";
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

export default function InBookSearch({
  onSearch,
  results,
  searching,
  onJump,
}: {
  onSearch: (query: string) => void;
  results: InBookSearchResult[];
  searching: boolean;
  onJump: (target: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const { t } = useI18n();

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!query.trim()) return;
    onSearch(query);
    setOpen(true);
  };

  return (
    <div className="relative">
      <form onSubmit={submit} className="relative flex items-center">
        <SearchIcon className="pointer-events-none absolute left-3.5 h-[14px] w-[14px] text-ink-400 dark:text-parchment-dark-500" />
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t.search.placeholder}
          aria-label={t.search.label}
          className="w-36 rounded-full border border-parchment-200 bg-white py-1.5 pl-9 pr-3 text-[13px] text-ink-900 focus:border-arcane-500 focus:outline-none focus:ring-2 focus:ring-arcane-500/15 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-100 dark:focus:border-arcane-300 dark:focus:ring-arcane-300/20 sm:w-56"
        />
        <button
          type="submit"
          className="ml-2 rounded-full border border-parchment-200 px-3 py-1.5 text-[13px] font-medium text-ink-700 transition hover:bg-parchment-200/60 dark:border-midnight-600 dark:text-parchment-dark-300 dark:hover:bg-midnight-700"
        >
          {searching ? "…" : t.search.submit}
        </button>
      </form>

      {open && (
        <div className="absolute right-0 z-10 mt-2 max-h-80 w-80 overflow-y-auto rounded-xl border border-parchment-200 bg-white p-2 shadow-lg dark:border-midnight-600 dark:bg-midnight-700">
          <div className="mb-1 flex items-center justify-between px-1">
            <span className="text-xs text-ink-500 dark:text-parchment-dark-500">
              {searching ? t.search.searching : t.search.matches(results.length)}
            </span>
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="text-xs text-ink-400 hover:text-ink-700 dark:text-parchment-dark-500 dark:hover:text-parchment-dark-100"
            >
              {t.common.close}
            </button>
          </div>
          {/* results is always replaced wholesale on a new search, never
              reordered in place, and two matches can share the same
              page/CFI target (e.g. several hits on one PDF page) — an
              index-based tiebreaker in the key is safe here. */}
          <ul className="flex flex-col gap-1">
            {results.map((r, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: see comment above the list
              <li key={`${r.target}-${i}`}>
                <button
                  type="button"
                  onClick={() => {
                    onJump(r.target);
                    setOpen(false);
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
        </div>
      )}
    </div>
  );
}
