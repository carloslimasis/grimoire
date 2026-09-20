import { useEffect, useMemo, useState } from "react";
import { listBooks, rescanLibrary } from "../api/client";
import BookCarousel from "../components/BookCarousel";
import FilterBar from "../components/FilterBar";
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
      <header className="mb-6 flex items-center justify-between gap-4">
        <h1 className="text-xl font-semibold">grimoire reader</h1>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={handleRescan}
            disabled={rescanning}
            className="rounded-md border border-neutral-300 px-3 py-1.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 disabled:opacity-50 dark:border-neutral-700 dark:text-neutral-200 dark:hover:bg-neutral-800"
          >
            {rescanning ? "Rescanning…" : "Rescan library"}
          </button>
          <button
            type="button"
            onClick={onToggleTheme}
            aria-label="Toggle dark mode"
            className="rounded-md border border-neutral-300 px-3 py-1.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-200 dark:hover:bg-neutral-800"
          >
            {theme === "dark" ? "Light mode" : "Dark mode"}
          </button>
        </div>
      </header>

      {error && (
        <p className="mb-4 rounded-md border border-red-300 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-900 dark:bg-red-950 dark:text-red-300">
          {error}
        </p>
      )}

      {books === null && !error ? (
        <p className="text-sm text-neutral-500 dark:text-neutral-400">Loading your library…</p>
      ) : (
        <div className="flex flex-col gap-8">
          <BookCarousel title="Continue reading" books={continueReading} />
          <BookCarousel title="Recently opened" books={recentlyOpened} />

          <section className="flex flex-col gap-4">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <SearchBar value={search} onChange={setSearch} />
              <FilterBar
                platforms={platforms}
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
