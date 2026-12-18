import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { listBooks, rescanLibrary } from "../api/client";
import BookCarousel from "../components/BookCarousel";
import FilterBar from "../components/FilterBar";
import { BookIcon, MoonIcon, RefreshIcon, SunIcon } from "../components/icons";
import LibraryGrid from "../components/LibraryGrid";
import SearchBar from "../components/SearchBar";
import type { BookWithProgress } from "../types";

export default function LibraryPage({
  theme,
  onToggleTheme,
}: {
  theme: "light" | "dark";
  onToggleTheme: () => void;
}) {
  const [books, setBooks] = useState<BookWithProgress[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [rescanning, setRescanning] = useState(false);
  const [search, setSearch] = useState("");
  const [platform, setPlatform] = useState<string | null>(null);
  const [format, setFormat] = useState<string | null>(null);

  useEffect(() => {
    listBooks()
      .then(setBooks)
      .catch((err: unknown) => setError(err instanceof Error ? err.message : String(err)));
  }, []);

  const handleRescan = async () => {
    setRescanning(true);
    try {
      await rescanLibrary();
      setBooks(await listBooks());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setRescanning(false);
    }
  };

  const platforms = useMemo(
    () => Array.from(new Set((books ?? []).map((b) => b.platform))).sort(),
    [books],
  );
  const formats = useMemo(
    () => Array.from(new Set((books ?? []).map((b) => b.format))).sort(),
    [books],
  );

  // "Continue reading" (has a saved position) and "recently opened" (was
  // ever opened) are independently derived from the same fetched list — see
  // internal/reader/progress.go for why they're two separate signals.
  const continueReading = useMemo(
    () =>
      (books ?? [])
        .filter((b) => b.progress?.location)
        .sort((a, b) => (b.progress?.updated_at ?? "").localeCompare(a.progress?.updated_at ?? ""))
        .slice(0, 12),
    [books],
  );
  const recentlyOpened = useMemo(
    () =>
      (books ?? [])
        .filter((b) => b.progress?.opened_at)
        .sort((a, b) => (b.progress?.opened_at ?? "").localeCompare(a.progress?.opened_at ?? ""))
        .slice(0, 12),
    [books],
  );

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (books ?? []).filter((b) => {
      if (platform && b.platform !== platform) return false;
      if (format && b.format !== format) return false;
      if (q && !b.title.toLowerCase().includes(q)) return false;
      return true;
    });
  }, [books, search, platform, format]);

  return (
    <div className="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8">
      <header className="mb-8 flex items-center justify-between gap-4 border-b border-parchment-200 pb-6 dark:border-midnight-600">
        <Link to="/welcome" className="flex items-center gap-3">
          <span className="flex h-10 w-10 flex-none items-center justify-center rounded-[10px] bg-arcane-500 text-parchment-100 dark:bg-arcane-300 dark:text-midnight-900">
            <BookIcon className="h-5 w-5" />
          </span>
          <span className="flex flex-col leading-tight">
            <span className="font-display text-xl font-semibold tracking-tight text-ink-900 dark:text-parchment-dark-100">
              grimoire
            </span>
            <span className="text-[11px] font-medium uppercase tracking-[0.16em] text-ink-500 dark:text-parchment-dark-500">
              reader
            </span>
          </span>
        </Link>
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={handleRescan}
            disabled={rescanning}
            aria-label="Rescan library"
            className="flex h-9 w-9 items-center justify-center rounded-full border border-parchment-200 bg-white text-ink-700 transition hover:bg-parchment-200/60 disabled:opacity-50 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
          >
            <RefreshIcon className={`h-[15px] w-[15px] ${rescanning ? "animate-spin" : ""}`} />
          </button>
          <button
            type="button"
            onClick={onToggleTheme}
            aria-label="Toggle dark mode"
            className="flex h-9 w-9 items-center justify-center rounded-full border border-parchment-200 bg-white text-ink-700 transition hover:bg-parchment-200/60 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
          >
            {theme === "dark" ? (
              <SunIcon className="h-[15px] w-[15px]" />
            ) : (
              <MoonIcon className="h-[15px] w-[15px]" />
            )}
          </button>
        </div>
      </header>

      {error && (
        <p className="mb-4 rounded-md border border-red-300 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-900 dark:bg-red-950 dark:text-red-300">
          {error}
        </p>
      )}

      {books === null && !error ? (
        <p className="font-display text-sm italic text-ink-500 dark:text-parchment-dark-500">
          Loading your library…
        </p>
      ) : (
        <div className="flex flex-col gap-9">
          <BookCarousel title="Continue reading" books={continueReading} badge="continue" />
          <BookCarousel title="Recently opened" books={recentlyOpened} badge="opened" />

          <section className="flex flex-col gap-4" aria-label="All books">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <SearchBar value={search} onChange={setSearch} />
              <FilterBar
                platforms={platforms}
                formats={formats}
                activePlatform={platform}
                onPlatformChange={setPlatform}
                activeFormat={format}
                onFormatChange={setFormat}
              />
            </div>
            <LibraryGrid books={filtered} />
          </section>
        </div>
      )}
    </div>
  );
}
