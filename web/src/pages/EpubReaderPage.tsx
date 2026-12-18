import type { Rendition } from "epubjs";
import { useCallback, useEffect, useRef, useState } from "react";
import { ReactReader } from "react-reader";
import { useNavigate, useParams } from "react-router-dom";
import { fileURL, getBook, markOpened } from "../api/client";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
import { ChevronLeftIcon, ChevronRightIcon, MoonIcon, SunIcon } from "../components/icons";
import { useDarkMode } from "../hooks/useDarkMode";
import { useProgressSaver } from "../hooks/useProgressSaver";
import { classifySwipe } from "../hooks/useSwipe";
import { readerChromeStyle } from "../lib/readerChromeStyle";
import { readingThemeOverrides } from "../lib/readingColors";
import { createWheelPager } from "../lib/wheelPager";

function applyReadingColors(rendition: Rendition, theme: "light" | "dark") {
  for (const [property, value] of readingThemeOverrides(theme)) {
    rendition.themes.override(property, value);
  }
}

export default function EpubReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();
  const [theme, toggleTheme] = useDarkMode();

  const [ready, setReady] = useState(false);
  const [title, setTitle] = useState("");
  const [location, setLocation] = useState<string | number | null>(null);
  // The position saved last time, fixed once loaded — the progress saver's
  // starting anchor (location above keeps changing as the reader turns pages).
  const [savedLocation, setSavedLocation] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<InBookSearchResult[]>([]);
  const [searching, setSearching] = useState(false);

  const renditionRef = useRef<Rendition | null>(null);
  const progress = useProgressSaver(id, savedLocation, ready);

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
        setSavedLocation(book.progress?.location ?? null);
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
    };
  }, [id]);

  // A resize re-paginates the book and makes epub.js report a drifting,
  // earlier location; the saver ignores those and hands back the last real
  // position once the layout settles, which is re-displayed here.
  useEffect(() => {
    const onResize = () =>
      progress.current?.onResize((anchor) => {
        if (anchor) renditionRef.current?.display(anchor);
      });
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [progress]);

  // Colors alone are re-applied whenever the app's light/dark theme changes
  // (the initial application happens in getRendition below, once the
  // rendition — and so its first section — actually exists; a rendition
  // theme's stylesheet/overrides only apply to content loaded after they're
  // registered, so doing this from a separate effect keyed on `ready` raced
  // the very first section and silently themed nothing).
  useEffect(() => {
    const rendition = renditionRef.current;
    if (!rendition) return;
    applyReadingColors(rendition, theme);
  }, [theme]);

  const handleLocationChanged = useCallback(
    (epubcfi: string) => {
      setLocation(epubcfi);
      progress.current?.onLocation(epubcfi);
    },
    [progress],
  );

  // Page turns from inside the book's iframe: touch swipes and the mouse
  // wheel / trackpad. These used to come from react-reader's `swipeable`
  // prop, but that lays a transparent full-size <div> over the iframe which
  // swallowed every click and drag — footnote and cross-chapter links didn't
  // work and text (code samples!) couldn't be selected or copied. epub.js
  // already forwards the iframe's touch events through the rendition, so the
  // swipe is detected there instead, with nothing covering the text.
  const attachGestures = useCallback((rendition: Rendition) => {
    let touchStartX: number | null = null;
    rendition.on("touchstart", (e: TouchEvent) => {
      touchStartX = e.touches[0]?.clientX ?? null;
    });
    rendition.on("touchend", (e: TouchEvent) => {
      if (touchStartX === null) return;
      const direction = classifySwipe(touchStartX, e.changedTouches[0]?.clientX ?? touchStartX);
      touchStartX = null;
      if (direction === "left") rendition.next();
      else if (direction === "right") rendition.prev();
    });

    const onWheel = createWheelPager({
      onNext: () => rendition.next(),
      onPrev: () => rendition.prev(),
    });
    rendition.hooks.content.register((contents: { document: Document }) => {
      contents.document.addEventListener("wheel", onWheel, { passive: true });
    });
  }, []);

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
            // No `swipeable`: see attachGestures. Keyboard ArrowLeft/
            // ArrowRight navigation is built into react-reader (registered
            // on both the document and the rendition's iframe content) as
            // long as no custom handleKeyPress prop is passed.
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
              applyReadingColors(rendition, theme);
              attachGestures(rendition);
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
