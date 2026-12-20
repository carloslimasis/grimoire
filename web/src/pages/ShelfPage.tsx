import { useCallback, useEffect, useId, useMemo, useState } from "react";
import { getSettings, listBooks, rescanLibrary, saveShelfView, setFinished } from "../api/client";
import AboutDialog from "../components/AboutDialog";
import FilterBar from "../components/FilterBar";
import { MoonIcon, RefreshIcon, SunIcon } from "../components/icons";
import LanguageSetting from "../components/LanguageSetting";
import SearchBar from "../components/SearchBar";
import ShelfCard from "../components/ShelfCard";
import { useI18n } from "../i18n";
import { platformLabel } from "../lib/platforms";
import {
  continueReading,
  groupBooks,
  matchesQuery,
  matchesStatus,
  type ShelfBook,
  type SortKey,
  type StatusKey,
  sortBooks,
} from "../lib/shelf";
import type { BookWithProgress } from "../types";

type GroupKey = "none" | "platform";

const SORT_KEYS: SortKey[] = ["recent", "title", "author", "added"];
const STATUS_KEYS: StatusKey[] = ["all", "unread", "finished"];

const iconButton =
  "flex h-9 w-9 items-center justify-center rounded-full text-ink-700 transition hover:bg-parchment-200/70 disabled:opacity-50 dark:text-parchment-dark-300 dark:hover:bg-midnight-700";

const selectClass =
  "rounded-lg border border-parchment-200 bg-transparent px-2.5 py-1.5 text-[12.5px] text-ink-700 focus:border-arcane-500 focus:outline-none dark:border-midnight-600 dark:text-parchment-dark-300 dark:[color-scheme:dark]";

const GRID =
  "grid grid-cols-2 gap-x-6 gap-y-9 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6";

function SectionHeading({ id, children }: { id: string; children: React.ReactNode }) {
  return (
    <h2
      id={id}
      className="font-display text-lg font-semibold text-ink-900 dark:text-parchment-dark-100"
    >
      {children}
    </h2>
  );
}

// Shown when the library has no books at all: the Reader only reads what
// `grimoire sync` downloaded (ADR-0004), so that's the way forward.
// The empty Shelf over the empty-shelves painting (docs/ASSETS.md), its text
// in the dark lower third the painting keeps free for it. The painting is
// dark in both themes, so the text on it is always light.
function EmptyShelf({ onRescan, rescanning }: { onRescan: () => void; rescanning: boolean }) {
  const { t } = useI18n();
  return (
    <section className="relative mx-auto aspect-[16/9] w-full max-w-5xl overflow-hidden rounded-2xl bg-midnight-900 shadow-xl">
      <img
        src="/art/empty-shelves-1344.webp"
        srcSet="/art/empty-shelves-1344.webp 1344w, /art/empty-shelves-2688.webp 2688w"
        sizes="(min-width: 1024px) 1024px, 100vw"
        alt=""
        className="absolute inset-0 h-full w-full object-cover"
      />
      <div className="absolute inset-0 bg-gradient-to-t from-black/85 via-black/35 to-transparent" />
      <div className="absolute inset-x-0 bottom-0 flex flex-col items-center gap-3 px-6 pb-8 text-center">
        <h2 className="font-display text-2xl font-semibold text-parchment-100">
          {t.shelf.emptyTitle}
        </h2>
        <p className="max-w-md text-sm leading-relaxed text-parchment-200">
          {t.shelf.emptyBefore} <code className="font-mono text-[13px]">grimoire</code>{" "}
          {t.shelf.emptyMiddle}{" "}
          <code className="rounded bg-white/15 px-1.5 py-0.5 font-mono text-[13px]">
            grimoire sync
          </code>{" "}
          {t.shelf.emptyAfter}
        </p>
        <button
          type="button"
          onClick={onRescan}
          disabled={rescanning}
          className="rounded-full bg-arcane-500 px-4 py-2 text-sm font-medium text-parchment-100 transition hover:bg-arcane-600 disabled:opacity-50 dark:bg-arcane-300 dark:text-midnight-900"
        >
          {rescanning ? t.shelf.rescanning : t.shelf.rescan}
        </button>
      </div>
    </section>
  );
}

function BookGrid({
  books,
  label,
  onToggleFinished,
}: {
  books: ShelfBook[];
  label?: string;
  onToggleFinished: (book: ShelfBook) => void;
}) {
  return (
    <ul className={GRID} aria-label={label}>
      {books.map((book) => (
        <li key={book.key}>
          <ShelfCard book={book} onToggleFinished={onToggleFinished} />
        </li>
      ))}
    </ul>
  );
}

export default function ShelfPage({
  theme,
  onToggleTheme,
}: {
  theme: "light" | "dark";
  onToggleTheme: () => void;
}) {
  const [files, setFiles] = useState<BookWithProgress[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [rescanning, setRescanning] = useState(false);
  const [search, setSearch] = useState("");
  const [platform, setPlatform] = useState<string | null>(null);
  const [format, setFormat] = useState<string | null>(null);
  const [sortBy, setSortBy] = useState<SortKey>("recent");
  const [groupBy, setGroupBy] = useState<GroupKey>("none");
  const [status, setStatus] = useState<StatusKey>("all");
  const [aboutOpen, setAboutOpen] = useState(false);
  const closeAbout = useCallback(() => setAboutOpen(false), []);
  const { t } = useI18n();
  const continueId = useId();
  const allId = useId();

  // The books and the remembered sort/grouping arrive together, so the
  // Shelf doesn't reorder itself a moment after appearing.
  useEffect(() => {
    Promise.allSettled([listBooks(), getSettings()]).then(([books, settings]) => {
      if (settings.status === "fulfilled" && settings.value.shelf) {
        setSortBy(settings.value.shelf.sort);
        setGroupBy(settings.value.shelf.group);
      }
      if (books.status === "fulfilled") setFiles(books.value);
      else setError(books.reason instanceof Error ? books.reason.message : String(books.reason));
    });
  }, []);

  // Sort and grouping are remembered (ROADMAP item 12); filters aren't.
  const changeView = (view: { sort: SortKey; group: GroupKey }) => {
    setSortBy(view.sort);
    setGroupBy(view.group);
    saveShelfView(view).catch(() => {
      // Not worth interrupting the reader: it just won't be remembered.
    });
  };

  // Marks a Book Finished or not, at once on the Shelf; put back if saving
  // fails (ADR-0009).
  const toggleFinished = useCallback(async (book: ShelfBook) => {
    const value = book.finished ? undefined : new Date().toISOString();
    const apply = (finished: string | undefined) =>
      setFiles((all) =>
        all ? all.map((f) => ((f.book_key || f.id) === book.key ? { ...f, finished } : f)) : all,
      );
    apply(value);
    try {
      await setFinished(book.primary.id, Boolean(value));
    } catch (err) {
      apply(book.finished);
      setError(err instanceof Error ? err.message : String(err));
    }
  }, []);

  const handleRescan = async () => {
    setRescanning(true);
    setError(null);
    try {
      await rescanLibrary();
      setFiles(await listBooks());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setRescanning(false);
    }
  };

  const books = useMemo(() => groupBooks(files ?? []), [files]);
  const platforms = useMemo(
    () => Array.from(new Set(books.map((b) => b.platform))).sort(),
    [books],
  );
  const formats = useMemo(
    () => Array.from(new Set((files ?? []).map((f) => f.format))).sort(),
    [files],
  );
  const reading = useMemo(() => continueReading(books).slice(0, 12), [books]);

  const shown = useMemo(
    () =>
      sortBooks(
        books.filter(
          (b) =>
            (!platform || b.platform === platform) &&
            (!format || b.files.some((f) => f.format === format)) &&
            matchesStatus(b, status) &&
            matchesQuery(b, search),
        ),
        sortBy,
      ),
    [books, platform, format, status, search, sortBy],
  );

  const groups = useMemo(() => {
    if (groupBy === "none") return null;
    const byPlatform = new Map<string, ShelfBook[]>();
    for (const b of shown) byPlatform.set(b.platform, [...(byPlatform.get(b.platform) ?? []), b]);
    return Array.from(byPlatform).sort(([a], [b]) =>
      platformLabel(a).localeCompare(platformLabel(b)),
    );
  }, [shown, groupBy]);

  return (
    <div className="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8">
      <header className="mb-8 flex items-center justify-between gap-4">
        <h1 className="font-display text-2xl font-semibold tracking-tight text-ink-900 dark:text-parchment-dark-100">
          {t.shelf.title}
        </h1>
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={handleRescan}
            disabled={rescanning}
            aria-label={t.shelf.rescan}
            title={t.shelf.rescan}
            className={iconButton}
          >
            <RefreshIcon className={`h-[15px] w-[15px] ${rescanning ? "animate-spin" : ""}`} />
          </button>
          <button
            type="button"
            onClick={onToggleTheme}
            aria-label={t.common.toggleDarkMode}
            title={t.common.toggleDarkMode}
            className={iconButton}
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

      {files === null && !error ? (
        <p className="text-sm text-ink-500 dark:text-parchment-dark-500">{t.shelf.loading}</p>
      ) : files !== null && files.length === 0 ? (
        <EmptyShelf onRescan={handleRescan} rescanning={rescanning} />
      ) : (
        <div className="flex flex-col gap-12">
          {reading.length > 0 && (
            <section aria-labelledby={continueId} className="flex flex-col gap-4">
              <SectionHeading id={continueId}>{t.shelf.continueReading}</SectionHeading>
              <div className="-mx-1 flex gap-6 overflow-x-auto px-1 pb-2">
                {reading.map((book) => (
                  <div key={book.key} className="w-32 flex-none sm:w-36">
                    <ShelfCard book={book} showProgress onToggleFinished={toggleFinished} />
                  </div>
                ))}
              </div>
            </section>
          )}

          <section aria-labelledby={allId} className="flex flex-col gap-5">
            <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
              <div className="flex items-baseline gap-3">
                <SectionHeading id={allId}>{t.shelf.allBooks}</SectionHeading>
                <span className="text-[12px] tabular-nums text-ink-500 dark:text-parchment-dark-500">
                  {shown.length === books.length
                    ? books.length
                    : t.shelf.countOf(shown.length, books.length)}
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <SearchBar value={search} onChange={setSearch} />
                <select
                  aria-label={t.shelf.sortBy}
                  value={sortBy}
                  onChange={(e) => changeView({ sort: e.target.value as SortKey, group: groupBy })}
                  className={selectClass}
                >
                  {SORT_KEYS.map((k) => (
                    <option key={k} value={k}>
                      {t.shelf.sort[k]}
                    </option>
                  ))}
                </select>
                <select
                  aria-label={t.shelf.show}
                  value={status}
                  onChange={(e) => setStatus(e.target.value as StatusKey)}
                  className={selectClass}
                >
                  {STATUS_KEYS.map((k) => (
                    <option key={k} value={k}>
                      {t.shelf.status[k]}
                    </option>
                  ))}
                </select>
                <select
                  aria-label={t.shelf.groupBy}
                  value={groupBy}
                  onChange={(e) => changeView({ sort: sortBy, group: e.target.value as GroupKey })}
                  className={selectClass}
                >
                  <option value="none">{t.shelf.noGrouping}</option>
                  <option value="platform">{t.shelf.byPlatform}</option>
                </select>
              </div>
            </div>
            <FilterBar
              platforms={platforms}
              formats={formats}
              activePlatform={platform}
              onPlatformChange={setPlatform}
              activeFormat={format}
              onFormatChange={setFormat}
            />

            {shown.length === 0 ? (
              <p className="py-12 text-center text-sm text-ink-500 dark:text-parchment-dark-500">
                {t.shelf.noMatches}
              </p>
            ) : groups ? (
              groups.map(([slug, group]) => (
                <div key={slug} className="flex flex-col gap-4">
                  <h3 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-ink-500 dark:text-parchment-dark-500">
                    {platformLabel(slug)}
                  </h3>
                  <BookGrid
                    books={group}
                    label={platformLabel(slug)}
                    onToggleFinished={toggleFinished}
                  />
                </div>
              ))
            ) : (
              <BookGrid books={shown} onToggleFinished={toggleFinished} />
            )}
          </section>
        </div>
      )}

      {/* The reading settings panel only exists inside a book, so the
          Interface Language can also be changed from here. */}
      <footer className="mt-16 flex items-end justify-between gap-4 border-t border-parchment-200 pt-6 dark:border-midnight-700">
        <button
          type="button"
          onClick={() => setAboutOpen(true)}
          className="text-[12.5px] font-medium text-ink-500 hover:text-ink-900 dark:text-parchment-dark-500 dark:hover:text-parchment-dark-100"
        >
          {t.about.open}
        </button>
        <LanguageSetting className="w-60" />
      </footer>
      {aboutOpen && <AboutDialog onClose={closeAbout} />}
    </div>
  );
}
