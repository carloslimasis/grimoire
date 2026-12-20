import "../lib/mapPolyfill"; // must run before any pdf.js code — see that file
import type { PDFDocumentProxy } from "pdfjs-dist";
import pdfWorkerSrc from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import { type RefObject, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Document, Page, pdfjs } from "react-pdf";
import { useNavigate, useParams } from "react-router-dom";
import "react-pdf/dist/Page/AnnotationLayer.css";
import "react-pdf/dist/Page/TextLayer.css";
import { fileURL, getBook, getSettings, markOpened, savePdfView } from "../api/client";
import AnnotationsPanel from "../components/AnnotationsPanel";
import BookMenu from "../components/BookMenu";
import FinishedToast from "../components/FinishedToast";
import HistoryNav from "../components/HistoryNav";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
import {
  BookmarkIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ExpandIcon,
  ListIcon,
  MoonIcon,
  NotesIcon,
  ShrinkIcon,
  SunIcon,
} from "../components/icons";
import PdfPageHighlights from "../components/PdfPageHighlights";
import SeekBar from "../components/SeekBar";
import SelectionMenu from "../components/SelectionMenu";
import ShortcutsDialog from "../components/ShortcutsDialog";
import TocPanel from "../components/TocPanel";
import { useAnnotations } from "../hooks/useAnnotations";
import { useDarkMode } from "../hooks/useDarkMode";
import { useFinished } from "../hooks/useFinished";
import { useHistoryNav } from "../hooks/useHistoryNav";
import { useImmersive } from "../hooks/useImmersive";
import { useProgressSaver } from "../hooks/useProgressSaver";
import { useSwipe } from "../hooks/useSwipe";
import { useI18n } from "../i18n";
import { bookmarkAt, newAnnotation } from "../lib/annotations";
import { selectionRects } from "../lib/pdfHighlights";
import { searchPdf } from "../lib/pdfSearch";
import {
  currentOutlineHref,
  DEFAULT_PDF_VIEW,
  highlightMatches,
  type OutlineItem,
  outlineLabel,
  resolveOutline,
  scaleFor,
  stepZoom,
} from "../lib/pdfView";
import { actionForKey, type ReaderAction } from "../lib/readerKeys";
import { resolvePalette } from "../lib/readerSettings";
import { ReadingHistory } from "../lib/readingHistory";
import { pageAt } from "../lib/seek";
import type { Annotation, HighlightColor, PageRect, PDFView, Typography } from "../types";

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

const VIEW_SAVE_DEBOUNCE_MS = 400;
/** In continuous scroll, pages this far from the current one aren't drawn. */
const SCROLL_RENDER_RADIUS = 2;

const iconButton =
  "flex h-[34px] w-[34px] flex-none items-center justify-center rounded-full border border-parchment-200 bg-white text-ink-700 transition hover:bg-parchment-200/60 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-300 dark:hover:bg-midnight-800";
const toolButton =
  "rounded-md px-2 py-1 text-[12px] text-ink-700 transition hover:bg-parchment-200/70 disabled:opacity-40 aria-pressed:bg-parchment-200 aria-pressed:font-semibold aria-pressed:text-ink-900 dark:text-parchment-dark-300 dark:hover:bg-midnight-800 dark:aria-pressed:bg-midnight-600 dark:aria-pressed:text-parchment-dark-100";
const pageTurnButton =
  "absolute top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 disabled:pointer-events-none disabled:opacity-30 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900";

type TextRenderer = (layer: { str: string }) => string;

// One page of the continuous-scroll layout: a box the page's size whether or
// not the page is drawn, so the scrollbar is right from the start and only
// pages near the reader cost anything.
function ScrollPage({
  pageNumber,
  scale,
  baseSize,
  render,
  textRenderer,
  highlights,
  onOpenHighlight,
  root,
  onRatio,
  slotRefs,
}: {
  pageNumber: number;
  scale: number;
  baseSize: { width: number; height: number };
  render: boolean;
  textRenderer: TextRenderer | undefined;
  highlights: Annotation[];
  onOpenHighlight: (id: string) => void;
  root: RefObject<HTMLDivElement | null>;
  onRatio: (page: number, ratio: number) => void;
  slotRefs: RefObject<Map<number, HTMLDivElement>>;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    slotRefs.current.set(pageNumber, el);
    const observer = new IntersectionObserver(
      ([entry]) => onRatio(pageNumber, entry.isIntersecting ? entry.intersectionRatio : 0),
      { root: root.current, threshold: [0, 0.1, 0.25, 0.5, 0.75, 1] },
    );
    observer.observe(el);
    return () => {
      observer.disconnect();
      slotRefs.current.delete(pageNumber);
    };
  }, [pageNumber, root, onRatio, slotRefs]);

  return (
    <div
      ref={ref}
      data-page={pageNumber}
      className="mx-auto mb-6 bg-white shadow-[0_20px_40px_-20px_rgba(36,28,20,.35)] dark:shadow-[0_20px_40px_-20px_rgba(0,0,0,.6)]"
      style={{ width: baseSize.width * scale, minHeight: baseSize.height * scale }}
    >
      {render && (
        <div className="relative">
          <Page pageNumber={pageNumber} scale={scale} customTextRenderer={textRenderer} />
          <PdfPageHighlights highlights={highlights} onOpen={onOpenHighlight} />
        </div>
      )}
    </div>
  );
}

export default function PdfReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();
  const { t } = useI18n();
  const [theme, toggleTheme] = useDarkMode();
  // The reading theme set for books (the EPUB settings panel): "auto"
  // follows the app's light/dark mode, as it does for EPUBs.
  const [readerTheme, setReaderTheme] = useState<Typography["theme"]>("auto");
  const palette = resolvePalette(readerTheme, theme);

  const [ready, setReady] = useState(false);
  const [title, setTitle] = useState("");
  const [pageNumber, setPageNumber] = useState(1);
  // The page saved last time, fixed once loaded (the progress saver's anchor).
  const [savedPage, setSavedPage] = useState<string | null>(null);
  const [numPages, setNumPages] = useState<number | null>(null);
  const [baseSize, setBaseSize] = useState<{ width: number; height: number } | null>(null);
  const [area, setArea] = useState({ width: 0, height: 0 });
  const [view, setView] = useState<PDFView>(DEFAULT_PDF_VIEW);
  const [outline, setOutline] = useState<OutlineItem[]>([]);
  const [searchResults, setSearchResults] = useState<InBookSearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [query, setQuery] = useState("");
  const [tocOpen, setTocOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [annotationsOpen, setAnnotationsOpen] = useState(false);
  const [focusAnnotation, setFocusAnnotation] = useState<string | null>(null);
  // A page to bring into view in the scroll layout (navigation, not the
  // reader's own scrolling). The nonce repeats a request for the same page.
  const [scrollRequest, setScrollRequest] = useState<{ page: number; nonce: number } | null>(null);

  const rootRef = useRef<HTMLDivElement>(null);
  const headerRef = useRef<HTMLElement>(null);
  const areaRef = useRef<HTMLDivElement>(null);
  const docRef = useRef<PDFDocumentProxy | null>(null);
  const slotRefs = useRef(new Map<number, HTMLDivElement>());
  const ratios = useRef(new Map<number, number>());
  const { immersive, controlsVisible, toggle: toggleImmersive, poke } = useImmersive(rootRef);
  // Bookmarks are by page; highlights are stored as the selection's boxes on
  // the page (lib/pdfHighlights.ts), since the text layer splits a passage
  // into separately positioned runs that text matching can't find again.
  const {
    annotations,
    available: annotationsAvailable,
    add: addAnnotation,
    update: updateAnnotation,
    remove: removeAnnotation,
    saved: annotationsSaved,
  } = useAnnotations(id);
  const finished = useFinished(id);
  const { init: initFinished } = finished;

  // Load the title, saved page and this PDF's view before rendering it, so it
  // opens directly at the right page and size instead of flashing page 1.
  useEffect(() => {
    let cancelled = false;
    Promise.allSettled([getBook(id), getSettings()]).then(([book, settings]) => {
      if (cancelled) return;
      if (book.status === "fulfilled") {
        setTitle(book.value.title);
        initFinished(Boolean(book.value.finished));
        const saved = Number(book.value.progress?.location);
        if (Number.isFinite(saved) && saved >= 1) {
          setPageNumber(saved);
          setSavedPage(String(saved));
        }
      }
      if (settings.status === "fulfilled") {
        const saved = settings.value.pdf?.[id];
        if (saved) setView(saved);
        setReaderTheme(settings.value.typography?.theme ?? "auto");
      }
      setReady(true);
    });
    markOpened(id).catch(() => {
      // Best-effort — losing "recently opened" for one visit isn't worth
      // surfacing to the reader.
    });
    return () => {
      cancelled = true;
    };
  }, [id, initFinished]);

  // The reading area's size drives "fit width" and "fit page".
  useEffect(() => {
    const el = areaRef.current;
    if (!el) return;
    const observer = new ResizeObserver(([entry]) => {
      setArea({ width: entry.contentRect.width, height: entry.contentRect.height });
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  // Saves the view a moment after the reader settles on it, and on leaving.
  const pendingView = useRef<PDFView | null>(null);
  const viewTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const flushView = useCallback(() => {
    clearTimeout(viewTimer.current);
    const next = pendingView.current;
    pendingView.current = null;
    if (next) savePdfView(id, next).catch(() => {});
  }, [id]);
  useEffect(() => flushView, [flushView]);
  const changeView = useCallback(
    (patch: Partial<PDFView>) => {
      setView((current) => {
        const next = { ...current, ...patch };
        pendingView.current = next;
        return next;
      });
      clearTimeout(viewTimer.current);
      viewTimer.current = setTimeout(flushView, VIEW_SAVE_DEBOUNCE_MS);
    },
    [flushView],
  );

  const scale = baseSize && area.width > 0 ? scaleFor(view, baseSize, area) : 1;
  const zoomBy = useCallback(
    (direction: 1 | -1) => changeView({ fit: "custom", scale: stepZoom(scale, direction) }),
    [changeView, scale],
  );

  // Reported on every page change, driven by pageNumber itself rather than
  // from inside the setPageNumber updater (an updater with side effects is
  // exactly what React StrictMode's double invocation flags). The saver
  // debounces, skips the page the book was opened at, and flushes on leave.
  const progress = useProgressSaver(id, savedPage, ready);
  // The last page finishes the Book (ADR-0009).
  const { reachedEnd } = finished;
  useEffect(() => {
    if (ready && numPages && pageNumber === numPages) reachedEnd();
  }, [ready, numPages, pageNumber, reachedEnd]);
  useEffect(() => {
    if (!ready) return;
    progress.current?.onLocation(
      String(pageNumber),
      numPages ? Math.min(1, pageNumber / numPages) : undefined,
    );
  }, [progress, pageNumber, numPages, ready]);

  const goToPage = useCallback(
    (updater: (current: number) => number) => {
      setPageNumber((current) => {
        const next = Math.min(Math.max(updater(current), 1), numPages ?? Infinity);
        setScrollRequest({ page: next, nonce: Date.now() });
        return next;
      });
    },
    [numPages],
  );

  // Back and forward after a jump (lib/readingHistory.ts), by page number:
  // a jump pushes the page it lands on, and every other page change updates
  // where the reader is now, so back returns to where they had read to.
  const [history] = useState(() => new ReadingHistory<number>());
  const historyNav = useHistoryNav<number>((page) => ({ label: t.pdf.page(page) }));
  // Set while a page change comes from a jump or back/forward, so it isn't
  // counted as the reader turning a page.
  const jumping = useRef(false);
  useEffect(() => historyNav.attach(history), [history, historyNav.attach]);
  useEffect(() => {
    const onPop = (e: Event) => {
      const { state } = (e as CustomEvent<{ state: number }>).detail;
      jumping.current = true;
      goToPage(() => state);
    };
    history.addEventListener("popstate", onPop);
    return () => history.removeEventListener("popstate", onPop);
  }, [history, goToPage]);
  // The page the PDF opens at is where history starts.
  // biome-ignore lint/correctness/useExhaustiveDependencies: once per opened document
  useEffect(() => {
    if (!ready || !numPages) return;
    history.clear();
    history.pushState(pageNumber);
  }, [ready, numPages, history]);
  const onTurn = historyNav.onTurn;
  useEffect(() => {
    history.replaceState(pageNumber);
    if (jumping.current) jumping.current = false;
    else onTurn();
  }, [pageNumber, history, onTurn]);
  const jumpTo = useCallback(
    (page: number) => {
      const target = Math.min(Math.max(page, 1), numPages ?? page);
      if (!Number.isFinite(target) || target === pageNumber) return;
      jumping.current = true;
      history.pushState(target);
      goToPage(() => target);
    },
    [history, goToPage, numPages, pageNumber],
  );

  // Continuous scroll: navigation scrolls the page into view...
  useEffect(() => {
    if (view.layout !== "scroll" || !scrollRequest) return;
    slotRefs.current.get(scrollRequest.page)?.scrollIntoView({ block: "start" });
  }, [scrollRequest, view.layout]);
  // ...and reading moves the current page to whichever shows the most.
  const onRatio = useCallback((page: number, ratio: number) => {
    ratios.current.set(page, ratio);
    let best = page;
    let bestRatio = -1;
    for (const [p, r] of ratios.current) {
      if (r > bestRatio || (r === bestRatio && p < best)) {
        best = p;
        bestRatio = r;
      }
    }
    if (bestRatio > 0) setPageNumber(best);
  }, []);
  // Switching to scroll (or opening in it) starts at the current page.
  // biome-ignore lint/correctness/useExhaustiveDependencies: only on layout or document change
  useEffect(() => {
    if (view.layout === "scroll" && numPages) setScrollRequest({ page: pageNumber, nonce: 0 });
  }, [view.layout, numPages]);

  const bookmarkHere = annotationsAvailable
    ? bookmarkAt(annotations, String(pageNumber))
    : undefined;
  const toggleBookmark = useCallback(() => {
    if (!annotationsAvailable) return;
    const here = bookmarkAt(annotations, String(pageNumber));
    if (here) removeAnnotation(here.id);
    else
      addAnnotation(
        newAnnotation({
          kind: "bookmark",
          location: String(pageNumber),
          chapter: outlineLabel(outline, pageNumber),
        }),
      );
  }, [annotationsAvailable, annotations, pageNumber, outline, addAnnotation, removeAnnotation]);
  const goToAnnotation = useCallback((a: Annotation) => jumpTo(Number(a.location)), [jumpTo]);
  // Highlights: select text on a page to get the highlight/note/copy menu.
  const readingRef = useRef<HTMLDivElement>(null);
  const pdfSelection = useRef<{ page: number; text: string; rects: PageRect[] } | null>(null);
  const [selectionMenu, setSelectionMenu] = useState<{ x: number; y: number } | null>(null);
  const highlightsOn = useCallback(
    (page: number) =>
      annotations.filter((a) => a.kind === "highlight" && a.location === String(page) && a.rects),
    [annotations],
  );
  const openHighlight = useCallback((annotationId: string) => {
    setAnnotationsOpen(true);
    setFocusAnnotation(annotationId);
  }, []);
  const clearSelectionMenu = useCallback(() => {
    pdfSelection.current = null;
    setSelectionMenu(null);
  }, []);
  const checkSelection = useCallback(() => {
    setTimeout(() => {
      const sel = document.getSelection();
      const host = readingRef.current;
      if (!sel || sel.isCollapsed || !sel.toString().trim() || !host) {
        clearSelectionMenu();
        return;
      }
      const range = sel.getRangeAt(0);
      const node = range.commonAncestorContainer;
      const el = node instanceof Element ? node : node.parentElement;
      const pageEl = el?.closest<HTMLElement>(".react-pdf__Page");
      const page = Number(pageEl?.dataset.pageNumber);
      if (!pageEl || !page || !areaRef.current?.contains(pageEl)) {
        clearSelectionMenu();
        return;
      }
      const rects = selectionRects(range.getClientRects(), pageEl.getBoundingClientRect());
      if (rects.length === 0) {
        clearSelectionMenu();
        return;
      }
      const box = range.getBoundingClientRect();
      const area = host.getBoundingClientRect();
      pdfSelection.current = {
        page,
        text: sel.toString().replace(/\s+/g, " ").trim().slice(0, 4000),
        rects,
      };
      setSelectionMenu({ x: box.left + box.width / 2 - area.left, y: box.top - area.top });
    }, 0);
  }, [clearSelectionMenu]);
  // Native listeners: the reading area is a scroll container, not a control.
  useEffect(() => {
    const area = areaRef.current;
    if (!area) return;
    area.addEventListener("pointerup", checkSelection);
    area.addEventListener("keyup", checkSelection);
    area.addEventListener("scroll", clearSelectionMenu, { passive: true });
    return () => {
      area.removeEventListener("pointerup", checkSelection);
      area.removeEventListener("keyup", checkSelection);
      area.removeEventListener("scroll", clearSelectionMenu);
    };
  }, [checkSelection, clearSelectionMenu]);
  const highlightSelection = useCallback(
    (color: HighlightColor, withNote: boolean) => {
      const sel = pdfSelection.current;
      if (!sel) return;
      const a = newAnnotation({
        kind: "highlight",
        location: String(sel.page),
        text: sel.text,
        color,
        rects: sel.rects,
        chapter: outlineLabel(outline, sel.page),
      });
      addAnnotation(a);
      document.getSelection()?.removeAllRanges();
      clearSelectionMenu();
      if (withNote) openHighlight(a.id);
    },
    [addAnnotation, outline, clearSelectionMenu, openHighlight],
  );
  const copySelection = useCallback(() => {
    const text = pdfSelection.current?.text;
    if (text) void navigator.clipboard?.writeText(text).catch(() => {});
    clearSelectionMenu();
  }, [clearSelectionMenu]);

  const closeAnnotations = useCallback(() => {
    setAnnotationsOpen(false);
    setFocusAnnotation(null);
  }, []);

  const runAction = useCallback(
    (action: ReaderAction) => {
      switch (action) {
        case "prev":
          goToPage((p) => p - 1);
          break;
        case "next":
          goToPage((p) => p + 1);
          break;
        case "toc":
          setTocOpen((open) => !open);
          break;
        case "search":
          headerRef.current?.querySelector<HTMLInputElement>('input[type="search"]')?.focus();
          break;
        case "fullscreen":
          toggleImmersive();
          break;
        case "shortcuts":
          setShortcutsOpen((open) => !open);
          break;
        case "zoomIn":
          zoomBy(1);
          break;
        case "zoomOut":
          zoomBy(-1);
          break;
        case "zoomReset":
          changeView({ fit: "width" });
          break;
        case "bookmark":
          toggleBookmark();
          break;
        case "annotations":
          if (annotationsAvailable) setAnnotationsOpen((open) => !open);
          break;
        case "settings":
          break; // no settings panel for PDFs
        case "back":
          history.back();
          break;
        case "forward":
          history.forward();
          break;
      }
    },
    [goToPage, toggleImmersive, zoomBy, changeView, toggleBookmark, annotationsAvailable, history],
  );
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const action = actionForKey(e);
      if (!action) return;
      // In continuous scroll, Space and Page Up/Down scroll the way they do
      // everywhere else; the arrows still jump a page.
      if (view.layout === "scroll" && [" ", "PageUp", "PageDown"].includes(e.key)) return;
      e.preventDefault();
      runAction(action);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [runAction, view.layout]);

  // Esc leaves immersive mode when there's no panel for it to close.
  useEffect(() => {
    if (!immersive) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !tocOpen && !shortcutsOpen && !annotationsOpen) toggleImmersive();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [immersive, tocOpen, shortcutsOpen, annotationsOpen, toggleImmersive]);

  const swipeHandlers = useSwipe({
    onSwipeLeft: () => goToPage((p) => p + 1),
    onSwipeRight: () => goToPage((p) => p - 1),
  });

  const handleSearch = useCallback(async (q: string) => {
    if (!docRef.current) return;
    setQuery(q);
    setSearching(true);
    try {
      const matches = await searchPdf(docRef.current, q);
      setSearchResults(matches.map((m) => ({ target: String(m.pageNumber), excerpt: m.excerpt })));
    } finally {
      setSearching(false);
    }
  }, []);
  // Matches are marked in the page's text layer while a search is active.
  const textRenderer = useMemo<TextRenderer | undefined>(
    () => (query.trim() ? ({ str }) => highlightMatches(str, query) : undefined),
    [query],
  );

  const closeToc = useCallback(() => setTocOpen(false), []);
  const closeShortcuts = useCallback(() => setShortcutsOpen(false), []);

  const progressPct = numPages ? Math.round((pageNumber / numPages) * 100) : null;
  // The pages follow a dark or sepia theme unless this PDF keeps its own.
  const pageColors = palette === "light" || view.original_colors ? undefined : palette;
  // The outline's top level as ticks on the bar, at each chapter's first page.
  const seekMarks = useMemo(
    () =>
      numPages
        ? outline
            .map((item) => (Number(item.href) - 1) / numPages)
            .filter((f) => Number.isFinite(f) && f > 0 && f < 1)
            .slice(0, 80)
        : [],
    [outline, numPages],
  );
  const seekLabel = useCallback(
    (f: number) => {
      if (!numPages) return "";
      const page = pageAt(f, numPages);
      const chapter = outlineLabel(outline, page);
      return chapter ? `${t.pdf.page(page)} · ${chapter}` : t.pdf.page(page);
    },
    [numPages, outline, t],
  );
  const hidden = immersive && !controlsVisible;
  const chrome = immersive ? "absolute inset-x-0 z-20 transition duration-300" : "relative";
  const paged = view.layout === "paged";

  return (
    <div
      ref={rootRef}
      onPointerMove={poke}
      className={`relative flex h-screen flex-col bg-[#ece6da] dark:bg-[#0f0b08] ${hidden ? "cursor-none" : ""}`}
    >
      <header
        ref={headerRef}
        className={`${chrome} top-0 flex items-center gap-4 border-b border-parchment-200 bg-white px-6 py-3 dark:border-midnight-600 dark:bg-midnight-700 ${
          hidden ? "pointer-events-none -translate-y-full opacity-0" : ""
        }`}
      >
        <button
          type="button"
          onClick={() => navigate("/")}
          className="flex items-center gap-1.5 text-[13.5px] font-medium text-arcane-500 hover:text-arcane-600 dark:text-arcane-300 dark:hover:text-arcane-200"
        >
          <ChevronLeftIcon className="h-[15px] w-[15px]" />
          {t.common.shelf}
        </button>
        <span className="text-parchment-300 dark:text-midnight-600" aria-hidden="true">
          /
        </span>
        <h1 className="flex-1 truncate font-display text-[15px] font-semibold text-ink-900 dark:text-parchment-dark-100">
          {title}
        </h1>
        {numPages !== null && (
          <span className="text-xs tabular-nums text-ink-500 dark:text-parchment-dark-500">
            {t.pdf.pageOf(pageNumber, numPages)}
          </span>
        )}
        <button
          type="button"
          onClick={() => setTocOpen((open) => !open)}
          aria-label={t.reader.toc}
          aria-expanded={tocOpen}
          title={t.reader.tocTitle}
          className={iconButton}
        >
          <ListIcon className="h-[15px] w-[15px]" />
        </button>
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={(target) => jumpTo(Number(target))}
        />
        {annotationsAvailable && (
          <>
            <button
              type="button"
              onClick={toggleBookmark}
              aria-label={bookmarkHere ? t.reader.removeBookmark : t.reader.bookmarkThisPage}
              aria-pressed={Boolean(bookmarkHere)}
              title={t.reader.bookmarkTitle}
              className={iconButton}
            >
              <BookmarkIcon filled={Boolean(bookmarkHere)} className="h-[15px] w-[15px]" />
            </button>
            <button
              type="button"
              onClick={() => setAnnotationsOpen((open) => !open)}
              aria-label={t.reader.annotations}
              aria-expanded={annotationsOpen}
              title={t.reader.annotationsTitle}
              className={iconButton}
            >
              <NotesIcon className="h-[15px] w-[15px]" />
            </button>
          </>
        )}
        <BookMenu
          label={t.finished.more}
          finished={finished.finished === true}
          onToggleFinished={() => finished.mark(finished.finished !== true)}
          buttonClassName={`${iconButton} text-[13px] font-bold`}
        />
        <button
          type="button"
          onClick={toggleTheme}
          aria-label={t.common.toggleDarkMode}
          className={iconButton}
        >
          {theme === "dark" ? (
            <SunIcon className="h-[15px] w-[15px]" />
          ) : (
            <MoonIcon className="h-[15px] w-[15px]" />
          )}
        </button>
        <button
          type="button"
          onClick={toggleImmersive}
          aria-label={immersive ? t.reader.exitFullScreen : t.reader.fullScreen}
          aria-pressed={immersive}
          title={t.reader.fullScreenTitle}
          className={iconButton}
        >
          {immersive ? (
            <ShrinkIcon className="h-[15px] w-[15px]" />
          ) : (
            <ExpandIcon className="h-[15px] w-[15px]" />
          )}
        </button>
      </header>

      <div ref={readingRef} className="relative flex-1 overflow-hidden">
        <div
          ref={areaRef}
          {...(paged ? swipeHandlers : {})}
          data-testid="pdf-area"
          data-page-colors={pageColors}
          className={`absolute inset-0 overflow-auto py-6 ${paged ? "flex" : ""}`}
        >
          {ready && (
            <Document
              file={fileURL(id)}
              options={DOCUMENT_OPTIONS}
              onLoadSuccess={(doc) => {
                docRef.current = doc;
                setNumPages(doc.numPages);
                void doc.getPage(1).then((first) => {
                  const { width, height } = first.getViewport({ scale: 1 });
                  setBaseSize({ width, height });
                });
                void resolveOutline(doc).then(setOutline);
              }}
              loading={
                <p className="m-auto font-display text-sm italic text-ink-500 dark:text-parchment-dark-500">
                  {t.pdf.loading}
                </p>
              }
              error={
                <div role="alert" className="m-auto flex flex-col items-center gap-2 text-center">
                  <p className="text-[15px] font-medium text-ink-900 dark:text-parchment-dark-100">
                    {t.pdf.failed}
                  </p>
                  <p className="max-w-sm text-[13px] text-ink-500 dark:text-parchment-dark-500">
                    {t.pdf.failedHint}
                  </p>
                </div>
              }
              className={paged ? "m-auto" : ""}
            >
              {baseSize &&
                (paged ? (
                  <div className="shadow-[0_20px_40px_-20px_rgba(36,28,20,.35)] dark:shadow-[0_20px_40px_-20px_rgba(0,0,0,.6)]">
                    <div className="relative">
                      <Page
                        pageNumber={pageNumber}
                        scale={scale}
                        customTextRenderer={textRenderer}
                      />
                      <PdfPageHighlights
                        highlights={highlightsOn(pageNumber)}
                        onOpen={openHighlight}
                      />
                    </div>
                  </div>
                ) : (
                  Array.from({ length: numPages ?? 0 }, (_, i) => i + 1).map((n) => (
                    <ScrollPage
                      key={n}
                      pageNumber={n}
                      scale={scale}
                      baseSize={baseSize}
                      render={Math.abs(n - pageNumber) <= SCROLL_RENDER_RADIUS}
                      textRenderer={textRenderer}
                      root={areaRef}
                      onRatio={onRatio}
                      slotRefs={slotRefs}
                      highlights={highlightsOn(n)}
                      onOpenHighlight={openHighlight}
                    />
                  ))
                ))}
            </Document>
          )}
        </div>

        {tocOpen && (
          <TocPanel
            toc={outline}
            currentHref={currentOutlineHref(outline, pageNumber)}
            onSelect={(href) => {
              jumpTo(Number(href));
              setTocOpen(false);
            }}
            onClose={closeToc}
          />
        )}
        {shortcutsOpen && <ShortcutsDialog onClose={closeShortcuts} />}
        {finished.notice && (
          <FinishedToast onUndo={finished.undo} onDismiss={finished.dismissNotice} />
        )}
        {selectionMenu && annotationsAvailable && (
          <SelectionMenu
            x={selectionMenu.x}
            y={selectionMenu.y}
            onHighlight={(color) => highlightSelection(color, false)}
            onNote={() => highlightSelection("yellow", true)}
            onCopy={copySelection}
          />
        )}
        {annotationsOpen && (
          <AnnotationsPanel
            bookId={id}
            saved={annotationsSaved}
            annotations={annotations}
            focusId={focusAnnotation}
            onFocus={setFocusAnnotation}
            onGo={goToAnnotation}
            onUpdate={updateAnnotation}
            onRemove={removeAnnotation}
            onClose={closeAnnotations}
          />
        )}

        <HistoryNav
          back={historyNav.back}
          forward={historyNav.forward}
          onBack={() => history.back()}
          onForward={() => history.forward()}
          hidden={hidden}
        />

        {paged && (
          <>
            <button
              type="button"
              aria-label={t.reader.previousPage}
              onClick={() => goToPage((p) => p - 1)}
              disabled={pageNumber <= 1}
              className={`${pageTurnButton} left-4 ${hidden ? "pointer-events-none opacity-0" : ""}`}
            >
              <ChevronLeftIcon className="h-5 w-5" />
            </button>
            <button
              type="button"
              aria-label={t.reader.nextPage}
              onClick={() => goToPage((p) => p + 1)}
              disabled={numPages !== null && pageNumber >= numPages}
              className={`${pageTurnButton} right-4 ${hidden ? "pointer-events-none opacity-0" : ""}`}
            >
              <ChevronRightIcon className="h-5 w-5" />
            </button>
          </>
        )}
      </div>

      <footer
        className={`${chrome} bottom-0 flex flex-col border-t border-parchment-200 bg-white dark:border-midnight-600 dark:bg-midnight-700 ${
          hidden ? "pointer-events-none translate-y-full opacity-0" : ""
        }`}
      >
        <SeekBar
          fraction={numPages ? pageNumber / numPages : null}
          marks={seekMarks}
          label={seekLabel}
          onSeek={(f) => numPages && jumpTo(pageAt(f, numPages))}
          step={numPages ? 1 / numPages : 0.01}
          ariaLabel={t.reader.progress}
          trackClassName="bg-parchment-200 dark:bg-midnight-600"
        />
        <div className="flex h-10 items-center justify-between gap-4 px-4">
          <div role="toolbar" aria-label={t.pdf.pageView} className="flex items-center gap-1">
            <button
              type="button"
              aria-label={t.pdf.zoomOut}
              title={t.pdf.zoomOutTitle}
              onClick={() => zoomBy(-1)}
              className={toolButton}
            >
              −
            </button>
            <output
              aria-label={t.pdf.zoom}
              className="w-12 text-center text-[12px] tabular-nums text-ink-900 dark:text-parchment-dark-100"
            >
              {Math.round(scale * 100)}%
            </output>
            <button
              type="button"
              aria-label={t.pdf.zoomIn}
              title={t.pdf.zoomInTitle}
              onClick={() => zoomBy(1)}
              className={toolButton}
            >
              +
            </button>
            <span
              className="mx-1 h-4 w-px bg-parchment-200 dark:bg-midnight-600"
              aria-hidden="true"
            />
            <button
              type="button"
              aria-pressed={view.fit === "width"}
              onClick={() => changeView({ fit: "width" })}
              className={toolButton}
            >
              {t.pdf.fitWidth}
            </button>
            <button
              type="button"
              aria-pressed={view.fit === "page"}
              onClick={() => changeView({ fit: "page" })}
              className={toolButton}
            >
              {t.pdf.fitPage}
            </button>
            <span
              className="mx-1 h-4 w-px bg-parchment-200 dark:bg-midnight-600"
              aria-hidden="true"
            />
            <button
              type="button"
              aria-pressed={paged}
              onClick={() => changeView({ layout: "paged" })}
              className={toolButton}
            >
              {t.pdf.singlePage}
            </button>
            <button
              type="button"
              aria-pressed={!paged}
              onClick={() => changeView({ layout: "scroll" })}
              className={toolButton}
            >
              {t.pdf.continuous}
            </button>
            {palette !== "light" && (
              <>
                <span
                  className="mx-1 h-4 w-px bg-parchment-200 dark:bg-midnight-600"
                  aria-hidden="true"
                />
                <button
                  type="button"
                  aria-pressed={Boolean(view.original_colors)}
                  onClick={() => changeView({ original_colors: !view.original_colors })}
                  title={t.pdf.originalColorsTitle}
                  className={toolButton}
                >
                  {t.pdf.originalColors}
                </button>
              </>
            )}
          </div>
          <span className="flex items-center gap-3 text-[11.5px] tabular-nums text-ink-500 dark:text-parchment-dark-500">
            {progressPct !== null && <span>{progressPct}%</span>}
            <button
              type="button"
              onClick={() => setShortcutsOpen(true)}
              aria-label={t.reader.shortcuts}
              title={t.reader.shortcutsTitle}
              className="rounded px-1 font-semibold hover:text-ink-900 dark:hover:text-parchment-dark-100"
            >
              ?
            </button>
          </span>
        </div>
      </footer>
    </div>
  );
}
