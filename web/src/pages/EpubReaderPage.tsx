import type { Rendition } from "epubjs";
import { useCallback, useEffect, useRef, useState } from "react";
import { ReactReader } from "react-reader";
import { useNavigate, useParams } from "react-router-dom";
import { fileURL, getBook, markOpened, saveProgress } from "../api/client";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
import { ChevronLeftIcon, ChevronRightIcon, MoonIcon, SunIcon } from "../components/icons";
import { useDarkMode } from "../hooks/useDarkMode";
import { readerChromeStyle } from "../lib/readerChromeStyle";
import { READING_COLORS } from "../lib/readingColors";

const SAVE_DEBOUNCE_MS = 1000;

export default function EpubReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();
  const [theme, toggleTheme] = useDarkMode();

  const [ready, setReady] = useState(false);
  const [title, setTitle] = useState("");
  const [location, setLocation] = useState<string | number | null>(null);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<InBookSearchResult[]>([]);
  const [searching, setSearching] = useState(false);

  const renditionRef = useRef<Rendition | null>(null);
  const saveTimer = useRef<number | undefined>(undefined);

  // Load the book's title and any saved reading position before rendering
  // ReactReader at all, so it opens directly at the right place instead of
  // flashing page 1 and then jumping.
  useEffect(() => {
    let cancelled = false;
    getBook(id)
      .then((book) => {
        if (cancelled) return;
        setTitle(book.title);
        setLocation(book.progress?.location ?? null);
      })
      .finally(() => {
        if (!cancelled) setReady(true);
      });
    markOpened(id).catch(() => {
      // Best-effort — losing "recently opened" for one visit isn't worth
      // surfacing to the reader.
    });
    return () => {
      cancelled = true;
      window.clearTimeout(saveTimer.current);
    };
  }, [id]);

  // Colors alone are re-applied whenever the app's light/dark theme changes
  // (the initial application happens in getRendition below, once the
  // rendition — and so its first section — actually exists; a rendition
  // theme's stylesheet/overrides only apply to content loaded after they're
  // registered, so doing this from a separate effect keyed on `ready` raced
  // the very first section and silently themed nothing).
  useEffect(() => {
    const rendition = renditionRef.current;
    if (!rendition) return;
    const colors = READING_COLORS[theme];
    rendition.themes.override("color", colors.color);
    rendition.themes.override("background", colors.background);
  }, [theme]);

  const handleLocationChanged = useCallback(
    (epubcfi: string) => {
      setLocation(epubcfi);
      window.clearTimeout(saveTimer.current);
      saveTimer.current = window.setTimeout(() => {
        saveProgress(id, epubcfi).catch(() => {
          // Best-effort — a transient save failure isn't worth interrupting
          // reading; the next page-turn will just try again.
        });
      }, SAVE_DEBOUNCE_MS);
    },
    [id],
  );

  // ReactReader runs the actual search itself (spine iteration + epub.js
  // Section.find under the hood) whenever its searchQuery prop changes,
  // reporting matches back via onSearchResults — this page only plumbs the
  // query in and the results out, no need to reimplement it.
  const handleSearch = useCallback((query: string) => {
    setSearching(true);
    setSearchQuery(query);
  }, []);

  return (
    <div className="flex h-screen flex-col bg-[#fbf6ea] dark:bg-[#16110c]">
      <header className="flex items-center gap-4 border-b border-parchment-200 bg-white px-6 py-3 dark:border-midnight-600 dark:bg-midnight-700">
        <button
          type="button"
          onClick={() => navigate("/")}
          className="flex items-center gap-1.5 text-[13.5px] font-medium text-arcane-500 hover:text-arcane-600 dark:text-arcane-300 dark:hover:text-arcane-200"
        >
          <ChevronLeftIcon className="h-[15px] w-[15px]" />
          Library
        </button>
        <span className="text-parchment-300 dark:text-midnight-600" aria-hidden="true">
          /
        </span>
        <h1 className="flex-1 truncate font-display text-[15px] font-semibold text-ink-900 dark:text-parchment-dark-100">
          {title}
        </h1>
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={(cfi) => renditionRef.current?.display(cfi)}
        />
        <button
          type="button"
          onClick={toggleTheme}
          aria-label="Toggle dark mode"
          className="flex h-[34px] w-[34px] flex-none items-center justify-center rounded-full border border-parchment-200 bg-white text-ink-700 transition hover:bg-parchment-200/60 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
        >
          {theme === "dark" ? (
            <SunIcon className="h-[15px] w-[15px]" />
          ) : (
            <MoonIcon className="h-[15px] w-[15px]" />
          )}
        </button>
      </header>
      <div className="relative flex-1">
        {ready && (
          <ReactReader
            url={fileURL(id)}
            location={location}
            locationChanged={handleLocationChanged}
            // Built into react-reader via react-swipeable, already a
            // transitive dependency — no new package needed for touch
            // page-turning. Keyboard ArrowLeft/ArrowRight navigation is also
            // built in by default (registered on both the document and the
            // rendition's iframe content, so it works regardless of where
            // focus is) as long as no custom handleKeyPress prop is passed.
            swipeable
            readerStyles={readerChromeStyle(theme)}
            searchQuery={searchQuery}
            contextLength={40}
            onSearchResults={(results) => {
              setSearchResults(results.map((r) => ({ target: r.cfi, excerpt: r.excerpt })));
              setSearching(false);
            }}
            getRendition={(rendition) => {
              renditionRef.current = rendition;
              rendition.themes.register("grimoire", "/reader-theme.css");
              rendition.themes.select("grimoire");
              const colors = READING_COLORS[theme];
              rendition.themes.override("color", colors.color);
              rendition.themes.override("background", colors.background);
            }}
          />
        )}
        <button
          type="button"
          aria-label="Previous page"
          onClick={() => renditionRef.current?.prev()}
          className="absolute left-4 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900"
        >
          <ChevronLeftIcon className="h-5 w-5" />
        </button>
        <button
          type="button"
          aria-label="Next page"
          onClick={() => renditionRef.current?.next()}
          className="absolute right-4 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900"
        >
          <ChevronRightIcon className="h-5 w-5" />
        </button>
      </div>
    </div>
  );
}
