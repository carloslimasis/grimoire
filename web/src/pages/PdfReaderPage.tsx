import "../lib/mapPolyfill"; // must run before any pdf.js code — see that file
import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { Document, Page, pdfjs } from "react-pdf";
import type { PDFDocumentProxy } from "pdfjs-dist";
import pdfWorkerSrc from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import "react-pdf/dist/Page/AnnotationLayer.css";
import "react-pdf/dist/Page/TextLayer.css";
import { fileURL, getBook, markOpened, saveProgress } from "../api/client";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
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

  return (
    <div className="flex h-screen flex-col">
      <header className="flex items-center gap-3 border-b border-neutral-200 bg-white px-4 py-2 dark:border-neutral-800 dark:bg-neutral-900">
        <button
          type="button"
          onClick={() => navigate("/")}
          className="text-sm font-medium text-sky-600 hover:underline dark:text-sky-400"
        >
          ← Library
        </button>
        <h1 className="flex-1 truncate text-sm font-medium">{title}</h1>
        {numPages !== null && (
          <span className="text-xs text-neutral-500 dark:text-neutral-400">
            Page {pageNumber} / {numPages}
          </span>
        )}
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={(target) => goToPage(() => Number(target))}
        />
      </header>

      <div
        {...swipeHandlers}
        className="flex flex-1 items-center justify-center overflow-auto bg-neutral-200 dark:bg-neutral-950"
      >
        {ready && (
          <Document
            file={fileURL(id)}
            options={DOCUMENT_OPTIONS}
            onLoadSuccess={(doc) => {
              docRef.current = doc;
              setNumPages(doc.numPages);
            }}
            loading={<p className="text-sm text-neutral-500 dark:text-neutral-400">Loading PDF…</p>}
            error={
              <p className="text-sm text-red-600 dark:text-red-400">Couldn't load this PDF.</p>
            }
          >
            <Page pageNumber={pageNumber} />
          </Document>
        )}
      </div>

      <div className="flex items-center justify-center gap-4 border-t border-neutral-200 bg-white py-2 dark:border-neutral-800 dark:bg-neutral-900">
        <button
          type="button"
          onClick={() => goToPage((p) => p - 1)}
          disabled={pageNumber <= 1}
          className="rounded-md border border-neutral-300 px-3 py-1 text-sm font-medium text-neutral-700 disabled:opacity-40 dark:border-neutral-700 dark:text-neutral-200"
        >
          ← Prev
        </button>
        <button
          type="button"
          onClick={() => goToPage((p) => p + 1)}
          disabled={numPages !== null && pageNumber >= numPages}
          className="rounded-md border border-neutral-300 px-3 py-1 text-sm font-medium text-neutral-700 disabled:opacity-40 dark:border-neutral-700 dark:text-neutral-200"
        >
          Next →
        </button>
      </div>
    </div>
  );
}
