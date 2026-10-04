import "../lib/mapPolyfill"; // must run before any pdf.js code — see that file
import type { PDFDocumentProxy } from "pdfjs-dist";
import pdfWorkerSrc from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import { useCallback, useEffect, useRef, useState } from "react";
import { Document, Page, pdfjs } from "react-pdf";
import { useNavigate, useParams } from "react-router-dom";
import "react-pdf/dist/Page/AnnotationLayer.css";
import "react-pdf/dist/Page/TextLayer.css";
import { fileURL, getBook, markOpened, saveProgress } from "../api/client";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
import { ChevronLeftIcon, ChevronRightIcon, MoonIcon, SunIcon } from "../components/icons";
import { useDarkMode } from "../hooks/useDarkMode";
import { useKeyboardNav } from "../hooks/useKeyboardNav";
import { useSwipe } from "../hooks/useSwipe";
import { searchPdf } from "../lib/pdfSearch";

// Must be set in this same module, before any <Document> renders — react-pdf
// requires it (module-execution-order footgun documented in its own README:
// setting it elsewhere risks the default value overwriting this one).
//
// react-pdf's own README recommends `new URL('pdfjs-dist/build/pdf.worker
// .min.mjs', import.meta.url)` instead, but that only works in the
// production build here — Vite's dev server doesn't rewrite `new URL()`
// for a bare package specifier (no leading "./"), so the worker silently
// fails to resolve and react-pdf falls back to a broken "fake worker" in
// `npm run dev`. The explicit `?url` import is Vite's own documented
// mechanism for "resolve this and give me its final URL" and works
// identically in both dev and build.
pdfjs.GlobalWorkerOptions.workerSrc = pdfWorkerSrc;

// Points pdf.js at the cmaps/standard-fonts vite.config.ts copies into the
// build (react-pdf's documented "Support for cMaps" recipe) — without
// this, PDFs with non-Latin/CJK text or certain embedded fonts render
// incorrectly or throw. Defined outside the component: react-pdf's own
// docs warn that recreating this object every render defeats its
// <Document> memoization and reloads the file needlessly.
const DOCUMENT_OPTIONS = {
  cMapUrl: "/cmaps/",
  standardFontDataUrl: "/standard_fonts/",
};

const SAVE_DEBOUNCE_MS = 1000;

export default function PdfReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();
  const [theme, toggleTheme] = useDarkMode();

  const [ready, setReady] = useState(false);
  const [title, setTitle] = useState("");
  const [pageNumber, setPageNumber] = useState(1);
  const [numPages, setNumPages] = useState<number | null>(null);
  const [searchResults, setSearchResults] = useState<InBookSearchResult[]>([]);
  const [searching, setSearching] = useState(false);

  const docRef = useRef<PDFDocumentProxy | null>(null);

  // Load the book's title and any saved page before rendering the PDF, so
  // it opens directly at the right page instead of flashing page 1.
  useEffect(() => {
    let cancelled = false;
    getBook(id)
      .then((book) => {
        if (cancelled) return;
        setTitle(book.title);
        const saved = Number(book.progress?.location);
        if (Number.isFinite(saved) && saved >= 1) {
          setPageNumber(saved);
        }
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

  // Debounced save, driven by pageNumber changing rather than living inside
  // the setPageNumber updater itself: an updater with a side effect (like
  // scheduling a timer) is exactly what React StrictMode's dev-only double-
  // invocation is designed to catch, and it did — goToPage below used to
  // schedule/clear the save timer from inside the updater, which behaved
  // correctly in production but flickered under StrictMode's double-call.
  // A plain effect keyed on the value itself sidesteps the whole class of
  // bug: the updater is now pure, and React's own dependency-array/cleanup
  // machinery gives the debounce for free (a new effect run cancels the
  // previous timer via the cleanup function before scheduling a new one).
  useEffect(() => {
    if (!ready) return;
    const timer = window.setTimeout(() => {
      saveProgress(id, String(pageNumber)).catch(() => {
        // Best-effort — a transient save failure isn't worth interrupting
        // reading; the next page-turn will just try again.
      });
    }, SAVE_DEBOUNCE_MS);
    return () => window.clearTimeout(timer);
  }, [id, pageNumber, ready]);

  const goToPage = useCallback(
    (updater: (current: number) => number) => {
      setPageNumber((current) => {
        const upperBound = numPages ?? Infinity;
        return Math.min(Math.max(updater(current), 1), upperBound);
      });
    },
    [numPages],
  );

  useKeyboardNav({
    onPrev: () => goToPage((p) => p - 1),
    onNext: () => goToPage((p) => p + 1),
  });
  const swipeHandlers = useSwipe({
    onSwipeLeft: () => goToPage((p) => p + 1),
    onSwipeRight: () => goToPage((p) => p - 1),
  });

  const handleSearch = useCallback(async (query: string) => {
    if (!docRef.current) return;
    setSearching(true);
    try {
      const matches = await searchPdf(docRef.current, query);
      setSearchResults(matches.map((m) => ({ target: String(m.pageNumber), excerpt: m.excerpt })));
    } finally {
      setSearching(false);
    }
  }, []);

  const progressPct = numPages ? Math.round((pageNumber / numPages) * 100) : null;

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
        {numPages !== null && (
          <span className="text-xs text-ink-500 dark:text-parchment-dark-500">
            Page {pageNumber} / {numPages}
          </span>
        )}
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={(target) => goToPage(() => Number(target))}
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

      <div
        {...swipeHandlers}
        className="relative flex flex-1 items-center justify-center overflow-auto bg-[#fbf6ea] py-8 dark:bg-[#16110c]"
      >
        {ready && (
          <Document
            file={fileURL(id)}
            options={DOCUMENT_OPTIONS}
            onLoadSuccess={(doc) => {
              docRef.current = doc;
              setNumPages(doc.numPages);
            }}
            loading={
              <p className="font-display text-sm italic text-ink-500 dark:text-parchment-dark-500">
                Loading PDF…
              </p>
            }
            error={
              <p className="text-sm text-red-600 dark:text-red-400">Couldn't load this PDF.</p>
            }
            className="shadow-[0_20px_40px_-20px_rgba(36,28,20,.35)] dark:shadow-[0_20px_40px_-20px_rgba(0,0,0,.6)]"
          >
            <Page pageNumber={pageNumber} />
          </Document>
        )}

        <button
          type="button"
          aria-label="Previous page"
          onClick={() => goToPage((p) => p - 1)}
          disabled={pageNumber <= 1}
          className="absolute left-4 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 disabled:pointer-events-none disabled:opacity-30 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900"
        >
          <ChevronLeftIcon className="h-5 w-5" />
        </button>
        <button
          type="button"
          aria-label="Next page"
          onClick={() => goToPage((p) => p + 1)}
          disabled={numPages !== null && pageNumber >= numPages}
          className="absolute right-4 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 disabled:pointer-events-none disabled:opacity-30 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900"
        >
          <ChevronRightIcon className="h-5 w-5" />
        </button>
      </div>

      {progressPct !== null && (
        <div className="flex flex-none flex-col gap-2 border-t border-parchment-200 bg-white px-6 py-3 dark:border-midnight-600 dark:bg-midnight-700">
          <div className="flex justify-end">
            <span className="text-[11px] text-ink-500 dark:text-parchment-dark-500">
              {progressPct}% · Page {pageNumber} of {numPages}
            </span>
          </div>
          <div className="h-1 overflow-hidden rounded-full bg-parchment-200 dark:bg-midnight-600">
            <div
              className="h-full rounded-full bg-arcane-500 dark:bg-arcane-300"
              style={{ width: `${progressPct}%` }}
            />
          </div>
        </div>
      )}
    </div>
  );
}
