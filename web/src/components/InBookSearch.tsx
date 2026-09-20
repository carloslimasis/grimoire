import { useState, type FormEvent } from "react";

// "target" is opaque to this component — an EPUB CFI for EpubReaderPage, a
// stringified page number for PdfReaderPage (M6) — the reader page knows how
// to interpret it in onJump.
export interface InBookSearchResult {
  target: string;
  excerpt: string;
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

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!query.trim()) return;
    onSearch(query);
    setOpen(true);
  };

  return (
    <div className="relative">
      <form onSubmit={submit} className="flex items-center gap-2">
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search in book…"
          aria-label="Search in book"
          className="w-36 rounded-md border border-neutral-300 bg-white px-2 py-1 text-sm text-neutral-900 dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-100 sm:w-56"
        />
        <button
          type="submit"
          className="rounded-md border border-neutral-300 px-2 py-1 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-200 dark:hover:bg-neutral-800"
        >
          {searching ? "…" : "Search"}
        </button>
      </form>

      {open && (
        <div className="absolute right-0 z-10 mt-2 max-h-80 w-80 overflow-y-auto rounded-md border border-neutral-200 bg-white p-2 shadow-lg dark:border-neutral-800 dark:bg-neutral-900">
          <div className="mb-1 flex items-center justify-between px-1">
            <span className="text-xs text-neutral-500 dark:text-neutral-400">
              {searching
                ? "Searching…"
                : `${results.length} match${results.length === 1 ? "" : "es"}`}
            </span>
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="text-xs text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200"
            >
              Close
            </button>
          </div>
          <ul className="flex flex-col gap-1">
            {results.map((r, i) => (
              <li key={`${r.target}-${i}`}>
                <button
                  type="button"
                  onClick={() => {
                    onJump(r.target);
                    setOpen(false);
                  }}
                  className="w-full rounded px-2 py-1 text-left text-xs text-neutral-700 hover:bg-neutral-100 dark:text-neutral-300 dark:hover:bg-neutral-800"
                >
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
