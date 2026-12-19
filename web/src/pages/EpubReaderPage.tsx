// Registers the <foliate-view> custom element as a side effect.
import "foliate-js/view.js";
import type { RelocateDetail, TOCItem, View } from "foliate-js/view.js";
import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { fileURL, getBook, markOpened } from "../api/client";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  ListIcon,
  MoonIcon,
  SunIcon,
} from "../components/icons";
import TocPanel from "../components/TocPanel";
import { useDarkMode } from "../hooks/useDarkMode";
import { useKeyboardNav } from "../hooks/useKeyboardNav";
import { useProgressSaver } from "../hooks/useProgressSaver";
import { loadBook } from "../lib/foliateBook";
import { readerCSS } from "../lib/readerStyles";
import { createWheelPager } from "../lib/wheelPager";

// The reader for reflowable books — EPUB, plus MOBI/AZW3 — rendered by
// foliate-js (ADR-0005). foliate-js does the layout (CSS multi-column
// pagination, touch swipes, link handling, search highlighting); this page
// owns everything around it: header, table of contents, search, page-turn
// controls and progress.

type LoadState = "loading" | "ready" | "error";

const IFRAME_KEYS: Record<string, "prev" | "next"> = { ArrowLeft: "prev", ArrowRight: "next" };

export default function EpubReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();
  const [theme, toggleTheme] = useDarkMode();

  const [metaReady, setMetaReady] = useState(false);
  const [title, setTitle] = useState("");
  // The position saved last time, fixed once loaded: where the book opens
  // and the progress saver's starting anchor.
  const [savedLocation, setSavedLocation] = useState<string | null>(null);
  const [loadState, setLoadState] = useState<LoadState>("loading");
  const [toc, setToc] = useState<TOCItem[]>([]);
  const [tocOpen, setTocOpen] = useState(false);
  const [chapter, setChapter] = useState<RelocateDetail["tocItem"]>(null);
  const [fraction, setFraction] = useState<number | null>(null);
  const [searchResults, setSearchResults] = useState<InBookSearchResult[]>([]);
  const [searching, setSearching] = useState(false);

  const containerRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<View | null>(null);
  const themeRef = useRef(theme);
  themeRef.current = theme;
  const searchToken = useRef(0);
  const progress = useProgressSaver(id, savedLocation, metaReady);

  useEffect(() => {
    let cancelled = false;
    getBook(id)
      .then((book) => {
        if (cancelled) return;
        setTitle(book.title);
        setSavedLocation(book.progress?.location ?? null);
      })
      .catch(() => {
        // The book file itself may still open; loadBook reports real failures.
      })
      .finally(() => {
        if (!cancelled) setMetaReady(true);
      });
    markOpened(id).catch(() => {
      // Best-effort — losing "recently opened" for one visit isn't worth
      // surfacing to the reader.
    });
    return () => {
      cancelled = true;
    };
  }, [id]);

  // Open the book once its saved position is known, so it opens directly
  // there instead of flashing the first page and then jumping.
  useEffect(() => {
    const container = containerRef.current;
    if (!metaReady || !container) return;

    let cancelled = false;
    const view = document.createElement("foliate-view") as View;
    view.style.display = "block";
    view.style.height = "100%";
    container.append(view);
    viewRef.current = view;

    const turn = (direction: "prev" | "next") => {
      void (direction === "prev" ? view.goLeft() : view.goRight());
    };
    const onWheel = createWheelPager({
      onNext: () => void view.next(),
      onPrev: () => void view.prev(),
    });
    // Keys and wheel events inside a section's iframe never reach the page's
    // own listeners, so each loaded section gets them too.
    const onSectionKeyDown = (e: KeyboardEvent) => {
      const direction = IFRAME_KEYS[e.key];
      if (direction) turn(direction);
    };
    const onLoad = (e: Event) => {
      const { doc } = (e as CustomEvent<{ doc: Document }>).detail;
      doc.addEventListener("keydown", onSectionKeyDown);
      doc.addEventListener("wheel", onWheel, { passive: true });
    };
    const onRelocate = (e: Event) => {
      const detail = (e as CustomEvent<RelocateDetail>).detail;
      setChapter(detail.tocItem ?? null);
      setFraction(detail.fraction ?? null);
    };
    view.addEventListener("load", onLoad);
    view.addEventListener("relocate", onRelocate);
    container.addEventListener("wheel", onWheel, { passive: true });

    (async () => {
      try {
        const book = await loadBook(fileURL(id));
        if (cancelled) return;
        await view.open(book);
        if (cancelled) return;

        const { renderer } = view;
        renderer.setAttribute("flow", "paginated");
        renderer.setAttribute("margin", "48px");
        renderer.setAttribute("gap", "6%");
        renderer.setAttribute("max-inline-size", "720px");
        renderer.setAttribute("max-column-count", "2");
        renderer.setStyles(readerCSS(themeRef.current));
        // Persist only real navigation. When the window resizes, the
        // paginator re-lays out the section and scrolls back to its anchor
        // (reason "anchor"); the visible range it then reports starts
        // earlier than where the reader was, and saving it is what used to
        // walk the saved position backwards.
        renderer.addEventListener("relocate", (re) => {
          if ((re as CustomEvent<{ reason?: string }>).detail.reason === "anchor") return;
          const cfi = view.lastLocation?.cfi;
          if (cfi) progress.current?.onLocation(cfi, view.lastLocation?.fraction);
        });

        setToc(book.toc ?? []);
        await view.init({ lastLocation: savedLocation, showTextStart: !savedLocation });
        if (!cancelled) setLoadState("ready");
      } catch {
        if (!cancelled) setLoadState("error");
      }
    })();

    return () => {
      cancelled = true;
      view.removeEventListener("load", onLoad);
      view.removeEventListener("relocate", onRelocate);
      container.removeEventListener("wheel", onWheel);
      view.close();
      view.remove();
      if (viewRef.current === view) viewRef.current = null;
    };
  }, [id, metaReady, savedLocation, progress]);

  useEffect(() => {
    viewRef.current?.renderer?.setStyles(readerCSS(theme));
  }, [theme]);

  const goPrev = useCallback(() => void viewRef.current?.goLeft(), []);
  const goNext = useCallback(() => void viewRef.current?.goRight(), []);
  useKeyboardNav({ onPrev: goPrev, onNext: goNext });

  const goTo = useCallback((target: string) => {
    void viewRef.current?.goTo(target);
  }, []);
  const closeToc = useCallback(() => setTocOpen(false), []);

  // foliate-js walks every section and yields matches grouped by chapter; it
  // also draws an outline around each match in the text.
  const handleSearch = useCallback(async (query: string) => {
    const view = viewRef.current;
    if (!view) return;
    const token = ++searchToken.current;
    setSearching(true);
    const results: InBookSearchResult[] = [];
    try {
      for await (const r of view.search({ query })) {
        if (token !== searchToken.current) return;
        if (r === "done") break;
        if ("subitems" in r) {
          for (const { cfi, excerpt } of r.subitems) {
            results.push({
              target: cfi,
              label: r.label || undefined,
              excerpt: `${excerpt.pre}${excerpt.match}${excerpt.post}`,
            });
          }
        }
      }
    } finally {
      if (token === searchToken.current) {
        setSearchResults(results);
        setSearching(false);
      }
    }
  }, []);

  const percent = fraction === null ? null : Math.round(fraction * 100);

  return (
    <div className="flex h-screen flex-col bg-[#fbf6ea] dark:bg-[#16110c]">
      <header className="flex items-center gap-4 border-b border-parchment-200 bg-white px-6 py-3 dark:border-midnight-600 dark:bg-midnight-700">
        <button
          type="button"
          onClick={() => navigate("/")}
          className="flex items-center gap-1.5 text-[13.5px] font-medium text-arcane-500 hover:text-arcane-600 dark:text-arcane-300 dark:hover:text-arcane-200"
        >
          <ChevronLeftIcon className="h-[15px] w-[15px]" />
          Shelf
        </button>
        <span className="text-parchment-300 dark:text-midnight-600" aria-hidden="true">
          /
        </span>
        <h1 className="flex-1 truncate font-display text-[15px] font-semibold text-ink-900 dark:text-parchment-dark-100">
          {title}
        </h1>
        <button
          type="button"
          onClick={() => setTocOpen((open) => !open)}
          aria-label="Table of contents"
          aria-expanded={tocOpen}
          className="flex h-[34px] w-[34px] flex-none items-center justify-center rounded-full border border-parchment-200 bg-white text-ink-700 transition hover:bg-parchment-200/60 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-300 dark:hover:bg-midnight-800"
        >
          <ListIcon className="h-[15px] w-[15px]" />
        </button>
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={goTo}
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

      <div className="relative flex-1 overflow-hidden">
        <div ref={containerRef} className="absolute inset-0" />

        {loadState === "loading" && (
          <p className="absolute inset-0 flex items-center justify-center text-[13px] text-ink-500 dark:text-parchment-dark-500">
            Opening book…
          </p>
        )}
        {loadState === "error" && (
          <div
            role="alert"
            className="absolute inset-0 flex flex-col items-center justify-center gap-3 text-ink-700 dark:text-parchment-dark-300"
          >
            <p className="text-[15px] font-medium">This book couldn't be opened.</p>
            <button
              type="button"
              onClick={() => navigate("/")}
              className="text-[13px] font-medium text-arcane-500 hover:text-arcane-600 dark:text-arcane-300"
            >
              Back to the Shelf
            </button>
          </div>
        )}

        {tocOpen && (
          <TocPanel
            toc={toc}
            currentHref={chapter?.href}
            onSelect={(href) => {
              goTo(href);
              setTocOpen(false);
            }}
            onClose={closeToc}
          />
        )}

        <button
          type="button"
          aria-label="Previous page"
          onClick={goPrev}
          className="absolute left-4 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900"
        >
          <ChevronLeftIcon className="h-5 w-5" />
        </button>
        <button
          type="button"
          aria-label="Next page"
          onClick={goNext}
          className="absolute right-4 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900"
        >
          <ChevronRightIcon className="h-5 w-5" />
        </button>
      </div>

      <footer className="flex h-8 items-center justify-between gap-4 border-t border-parchment-200 px-6 text-[12px] text-ink-500 dark:border-midnight-600 dark:text-parchment-dark-500">
        <span className="truncate">{chapter?.label ?? ""}</span>
        {percent !== null && <span className="flex-none tabular-nums">{percent}%</span>}
      </footer>
    </div>
  );
}
