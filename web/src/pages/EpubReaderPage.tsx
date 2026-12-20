// Registers the <foliate-view> custom element as a side effect.
import "foliate-js/view.js";
import { collapse } from "foliate-js/epubcfi.js";
import {
  type FootnoteBeforeRenderDetail,
  FootnoteHandler,
  type FootnoteRenderDetail,
} from "foliate-js/footnotes.js";
import { Overlayer } from "foliate-js/overlayer.js";
import type { RelocateDetail, TOCItem, View } from "foliate-js/view.js";
import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { fileURL, getBook, markOpened } from "../api/client";
import AnnotationsPanel from "../components/AnnotationsPanel";
import BookMenu from "../components/BookMenu";
import FinishedToast from "../components/FinishedToast";
import FootnotePopup from "../components/FootnotePopup";
import HistoryNav, { type HistoryStop } from "../components/HistoryNav";
import ImageLightbox from "../components/ImageLightbox";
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
import ReaderSettingsPanel from "../components/ReaderSettingsPanel";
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
import { useReaderSettings } from "../hooks/useReaderSettings";
import { useI18n } from "../i18n";
import { bookmarkAt, HIGHLIGHT_COLORS, newAnnotation } from "../lib/annotations";
import { loadBook } from "../lib/foliateBook";
import { actionForKey, type ReaderAction } from "../lib/readerKeys";
import {
  DEFAULT_TYPOGRAPHY,
  rendererAttributes,
  resolvePalette,
  stepFontSize,
} from "../lib/readerSettings";
import { readerCSS } from "../lib/readerStyles";
import { READING_COLORS } from "../lib/readingColors";
import { ReadingHistory } from "../lib/readingHistory";
import { type ChapterMark, chapterAt, chapterMarks, chapterOfSection } from "../lib/seek";
import { formatMinutes } from "../lib/timeLeft";
import { createWheelPager } from "../lib/wheelPager";
import type { Annotation, HighlightColor } from "../types";

// The reader for reflowable books — EPUB, plus MOBI/AZW3 — rendered by
// foliate-js (ADR-0005). foliate-js does the layout (CSS multi-column
// pagination, touch swipes, link handling, search highlighting); this page
// owns everything around it: header, table of contents, settings, search,
// footnotes, image zoom, full screen, shortcuts, page-turn controls and
// progress.

type LoadState = "loading" | "ready" | "error";

// Closes a foliate view without letting it throw. Leaving the reader before
// the first section has laid out makes foliate-js's paginator destroy() a
// view it never created (TypeError on `undefined.destroy`); thrown during
// React's unmount, that would take the whole app down to a blank page.
function closeView(view: View) {
  try {
    view.close();
  } catch {
    // Nothing was rendered yet, so there's nothing left to release.
  }
  view.remove();
}

// Sets only the paginator attributes that changed: each set makes foliate-js
// lay the section out again.
function applyLayout(renderer: Element, attrs: Record<string, string>) {
  for (const [name, value] of Object.entries(attrs)) {
    if (renderer.getAttribute(name) !== value) renderer.setAttribute(name, value);
  }
}

// The footnote popup fits its note, within these bounds (px).
const FOOTNOTE_MIN_HEIGHT = 72;
const FOOTNOTE_MAX_HEIGHT = 320;

const iconButton =
  "flex h-[34px] w-[34px] flex-none items-center justify-center rounded-full border border-parchment-200 bg-white text-ink-700 transition hover:bg-parchment-200/60 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-300 dark:hover:bg-midnight-800";

const pageTurnButton =
  "absolute top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-parchment-200 bg-white/90 text-ink-500 shadow-sm backdrop-blur transition hover:border-arcane-500 hover:bg-arcane-500 hover:text-parchment-100 dark:border-midnight-600 dark:bg-midnight-700/90 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:bg-arcane-300 dark:hover:text-midnight-900";

export default function EpubReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();
  const { t } = useI18n();
  const [theme, toggleTheme] = useDarkMode();
  const { typography, loaded: settingsLoaded, update: updateTypography } = useReaderSettings();
  const palette = resolvePalette(typography.theme, theme);

  const [metaReady, setMetaReady] = useState(false);
  const [title, setTitle] = useState("");
  // The position saved last time, fixed once loaded: where the book opens
  // and the progress saver's starting anchor.
  const [savedLocation, setSavedLocation] = useState<string | null>(null);
  const [loadState, setLoadState] = useState<LoadState>("loading");
  const [toc, setToc] = useState<TOCItem[]>([]);
  const [chapter, setChapter] = useState<RelocateDetail["tocItem"]>(null);
  const [fraction, setFraction] = useState<number | null>(null);
  const [timeLeft, setTimeLeft] = useState<RelocateDetail["time"]>(undefined);
  const [searchResults, setSearchResults] = useState<InBookSearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  // Top-level chapters as points on the progress bar.
  const [marks, setMarks] = useState<ChapterMark[]>([]);

  const [tocOpen, setTocOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [image, setImage] = useState<{ src: string; alt: string } | null>(null);
  const [footnoteOpen, setFootnoteOpen] = useState(false);
  const [footnoteHeight, setFootnoteHeight] = useState(FOOTNOTE_MIN_HEIGHT);
  const [annotationsOpen, setAnnotationsOpen] = useState(false);
  // The annotation whose note is open for editing in the panel.
  const [focusAnnotation, setFocusAnnotation] = useState<string | null>(null);
  // The visible range, as a CFI — for "is this page bookmarked".
  const [visibleCfi, setVisibleCfi] = useState<string | null>(null);
  // Where to show the menu for a text selection in the book (reading-area
  // coordinates); the selection itself is kept in selectionRef.
  const [selectionMenu, setSelectionMenu] = useState<{ x: number; y: number } | null>(null);

  const rootRef = useRef<HTMLDivElement>(null);
  const headerRef = useRef<HTMLElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const footnoteHostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<View | null>(null);
  const footnoteViewRef = useRef<View | null>(null);
  // Read when the book opens, without making the open effect depend on them.
  const paletteRef = useRef(palette);
  paletteRef.current = palette;
  const typographyRef = useRef(typography);
  typographyRef.current = typography;
  const searchToken = useRef(0);
  const historyRef = useRef<ReadingHistory<unknown> | null>(null);
  const marksRef = useRef(marks);
  marksRef.current = marks;
  // Names where a history entry (an href, CFI, {fraction} or section) leads.
  const describeStop = useCallback((state: unknown): HistoryStop => {
    const fraction = (state as { fraction?: unknown } | null)?.fraction;
    if (typeof fraction === "number")
      return { label: chapterAt(marksRef.current, fraction) ?? `${Math.round(fraction * 100)}%` };
    let index: number | undefined;
    try {
      index = viewRef.current?.resolveNavigation(state)?.index;
    } catch {
      // Not resolvable any more: show a plain "Back".
    }
    return { label: index === undefined ? undefined : chapterOfSection(marksRef.current, index) };
  }, []);
  const historyNav = useHistoryNav(describeStop);
  const onTurnRef = useRef(historyNav.onTurn);
  onTurnRef.current = historyNav.onTurn;
  const selectionRef = useRef<{ doc: Document; index: number; range: Range } | null>(null);
  const {
    annotations,
    available: annotationsAvailable,
    add: addAnnotation,
    update: updateAnnotation,
    remove: removeAnnotation,
    saved: annotationsSaved,
  } = useAnnotations(id);
  const annotationsRef = useRef(annotations);
  annotationsRef.current = annotations;
  // Highlights currently drawn in the view, by id, to redraw only changes.
  const drawnRef = useRef(new Map<string, { location: string; color?: HighlightColor }>());
  const chapterRef = useRef<string | undefined>(undefined);
  const progress = useProgressSaver(id, savedLocation, metaReady);
  const finished = useFinished(id);
  const { init: initFinished } = finished;
  const reachedEndRef = useRef(finished.reachedEnd);
  reachedEndRef.current = finished.reachedEnd;
  const { immersive, controlsVisible, toggle: toggleImmersive, poke } = useImmersive(rootRef);

  useEffect(() => {
    let cancelled = false;
    getBook(id)
      .then((book) => {
        if (cancelled) return;
        setTitle(book.title);
        setSavedLocation(book.progress?.location ?? null);
        initFinished(Boolean(book.finished));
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
  }, [id, initFinished]);

  const closeFootnote = useCallback(() => {
    setFootnoteOpen(false);
    if (footnoteViewRef.current) closeView(footnoteViewRef.current);
    footnoteViewRef.current = null;
  }, []);

  // Every shortcut in one place (lib/readerKeys.ts maps the keys), reached
  // from the page and from inside each section's iframe alike.
  const runAction = useCallback(
    (action: ReaderAction) => {
      const view = viewRef.current;
      switch (action) {
        case "prev":
          void view?.goLeft();
          break;
        case "next":
          void view?.goRight();
          break;
        case "toc":
          setTocOpen((open) => !open);
          break;
        case "settings":
          setSettingsOpen((open) => !open);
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
          updateTypography({ font_size: stepFontSize(typographyRef.current.font_size, 1) });
          break;
        case "zoomOut":
          updateTypography({ font_size: stepFontSize(typographyRef.current.font_size, -1) });
          break;
        case "bookmark":
          toggleBookmarkRef.current();
          break;
        case "annotations":
          if (annotationsAvailableRef.current) setAnnotationsOpen((open) => !open);
          break;
        case "zoomReset":
          updateTypography({ font_size: DEFAULT_TYPOGRAPHY.font_size });
          break;
        case "back":
          historyRef.current?.back();
          break;
        case "forward":
          historyRef.current?.forward();
          break;
      }
    },
    [toggleImmersive, updateTypography],
  );
  const onKeyDown = useCallback(
    (e: KeyboardEvent) => {
      const action = actionForKey(e);
      if (!action) return;
      // Space would also scroll or "click" whatever has focus.
      e.preventDefault();
      runAction(action);
    },
    [runAction],
  );
  const annotationsAvailableRef = useRef(annotationsAvailable);
  annotationsAvailableRef.current = annotationsAvailable;
  // Adds a bookmark where the reader is, or removes the one already there.
  const toggleBookmark = useCallback(() => {
    const view = viewRef.current;
    const visible = view?.lastLocation?.cfi;
    if (!annotationsAvailableRef.current || !view || !visible) return;
    const existing = bookmarkAt(annotationsRef.current, visible);
    if (existing) {
      removeAnnotation(existing.id);
      return;
    }
    const snippet = view.lastLocation?.range?.toString().replace(/\s+/g, " ").trim() ?? "";
    addAnnotation(
      newAnnotation({
        kind: "bookmark",
        location: collapse(visible),
        text: snippet.length > 120 ? `${snippet.slice(0, 120).trimEnd()}…` : snippet || undefined,
        chapter: chapterRef.current,
      }),
    );
  }, [addAnnotation, removeAnnotation]);
  const toggleBookmarkRef = useRef(toggleBookmark);
  toggleBookmarkRef.current = toggleBookmark;
  const onKeyDownRef = useRef(onKeyDown);
  onKeyDownRef.current = onKeyDown;
  const pokeRef = useRef(poke);
  pokeRef.current = poke;

  useEffect(() => {
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onKeyDown]);

  // Open the book once its saved position and the settings are known, so it
  // opens directly there, laid out once, instead of flashing and jumping.
  useEffect(() => {
    const container = containerRef.current;
    if (!metaReady || !settingsLoaded || !container) return;

    let cancelled = false;
    const view = document.createElement("foliate-view") as View;
    view.style.display = "block";
    view.style.height = "100%";
    container.append(view);
    viewRef.current = view;

    // Our own copy of foliate's back/forward stack, which can also say where
    // back leads (lib/readingHistory.ts). foliate reads view.history on each
    // use, so it pushes jumps and replaces page turns into this one.
    const history = new ReadingHistory<unknown>();
    view.history = history;
    historyRef.current = history;
    history.addEventListener("popstate", (e) => {
      const { state } = (e as CustomEvent<{ state: unknown }>).detail;
      void view.renderer.goTo(view.resolveNavigation(state));
    });
    const detachHistory = historyNav.attach(history);

    const pageByWheel = createWheelPager({
      onNext: () => void view.next(),
      onPrev: () => void view.prev(),
    });
    // In scroll mode the wheel scrolls; page turns are for paginated mode.
    const onWheel = (e: WheelEvent) => {
      if (typographyRef.current.flow === "paginated") pageByWheel(e);
    };
    // Keys, wheel and pointer events inside a section's iframe never reach
    // the page's own listeners, so each loaded section gets them too.
    const onSectionKeyDown = (e: KeyboardEvent) => {
      // Panels and popups close on Escape through listeners on the page;
      // pass it on when focus is still inside the book.
      if (e.key === "Escape")
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
      else onKeyDownRef.current(e);
    };
    const onSectionPointerMove = () => pokeRef.current();
    // A click on a picture (one that isn't a link) opens it enlarged.
    const onSectionClick = (e: MouseEvent) => {
      const img = (e.target as Element | null)?.closest?.("img");
      if (!img || img.closest("a[href]")) return;
      setImage({ src: img.currentSrc || img.src, alt: img.alt });
    };
    // A text selection in the book gets the highlight/note/copy menu above it.
    const checkSelection = (doc: Document, index: number) => {
      setTimeout(() => {
        const sel = doc.getSelection();
        const frame = doc.defaultView?.frameElement;
        const area = container.getBoundingClientRect();
        if (!sel || sel.isCollapsed || !sel.toString().trim() || !frame) {
          selectionRef.current = null;
          setSelectionMenu(null);
          return;
        }
        const range = sel.getRangeAt(0).cloneRange();
        const rect = range.getBoundingClientRect();
        const frameRect = frame.getBoundingClientRect();
        selectionRef.current = { doc, index, range };
        setSelectionMenu({
          x: frameRect.left + rect.left + rect.width / 2 - area.left,
          y: frameRect.top + rect.top - area.top,
        });
      }, 0);
    };
    const onLoad = (e: Event) => {
      const { doc, index } = (e as CustomEvent<{ doc: Document; index: number }>).detail;
      doc.addEventListener("pointerup", () => checkSelection(doc, index));
      doc.addEventListener("keyup", () => checkSelection(doc, index));
      doc.addEventListener("keydown", onSectionKeyDown);
      doc.addEventListener("wheel", onWheel, { passive: true });
      doc.addEventListener("pointermove", onSectionPointerMove, { passive: true });
      doc.addEventListener("click", onSectionClick);
    };
    const onRelocate = (e: Event) => {
      const detail = (e as CustomEvent<RelocateDetail>).detail;
      setChapter(detail.tocItem ?? null);
      chapterRef.current = detail.tocItem?.label?.trim() || undefined;
      setFraction(detail.fraction ?? null);
      setTimeLeft(detail.time);
      setVisibleCfi(detail.cfi);
      selectionRef.current = null;
      setSelectionMenu(null);
    };

    // Highlights: foliate-js asks how to draw each one ("draw-annotation"),
    // forgets them when a section is laid out again (so they're re-added on
    // "create-overlay"), and reports clicks on them ("show-annotation").
    drawnRef.current.clear();
    const onDrawAnnotation = (e: Event) => {
      const { draw, annotation } = (
        e as CustomEvent<{
          draw: (f: typeof Overlayer.highlight, o: { color: string }) => void;
          annotation: { color?: HighlightColor };
        }>
      ).detail;
      draw(Overlayer.highlight, { color: HIGHLIGHT_COLORS[annotation.color ?? "yellow"] });
    };
    const onCreateOverlay = () => {
      for (const a of annotationsRef.current) {
        if (a.kind === "highlight") void view.addAnnotation({ value: a.location, color: a.color });
      }
    };
    const onShowAnnotation = (e: Event) => {
      const { value } = (e as CustomEvent<{ value: string }>).detail;
      const hit = annotationsRef.current.find(
        (a) => a.kind === "highlight" && a.location === value,
      );
      if (!hit) return;
      setAnnotationsOpen(true);
      setFocusAnnotation(hit.id);
    };

    // Note references open the note in a popup instead of jumping to it.
    const footnotes = new FootnoteHandler();
    const onLink = (e: Event) => {
      footnotes.handle(view.book, e)?.catch(() => {
        // Not a note after all, or it failed to render: nothing to show.
      });
    };
    footnotes.addEventListener("before-render", (e) => {
      const { view: noteView } = (e as CustomEvent<FootnoteBeforeRenderDetail>).detail;
      if (footnoteViewRef.current) closeView(footnoteViewRef.current);
      footnoteViewRef.current = noteView;
      noteView.style.display = "block";
      noteView.style.height = "100%";
      setFootnoteHeight(FOOTNOTE_MAX_HEIGHT); // room to lay out; shrunk on render
      footnoteHostRef.current?.replaceChildren(noteView);
      // A link inside the note (e.g. its back-link) navigates the book.
      noteView.addEventListener("link", (le) => {
        le.preventDefault();
        void view.goTo((le as CustomEvent<{ href: string }>).detail.href);
        closeFootnote();
      });
      noteView.renderer.setAttribute("flow", "scrolled");
      noteView.renderer.setAttribute("margin", "16px");
      noteView.renderer.setAttribute("gap", "6%");
      noteView.renderer.setStyles(readerCSS(paletteRef.current, typographyRef.current));
    });
    footnotes.addEventListener("render", (e) => {
      const { view: noteView } = (e as CustomEvent<FootnoteRenderDetail>).detail;
      if (noteView !== footnoteViewRef.current) return;
      const doc = noteView.renderer.getContents()[0]?.doc;
      // The note's own height, plus the renderer's top and bottom margin.
      const content = (doc?.body.scrollHeight ?? FOOTNOTE_MAX_HEIGHT) + 32;
      setFootnoteHeight(Math.min(FOOTNOTE_MAX_HEIGHT, Math.max(FOOTNOTE_MIN_HEIGHT, content)));
      setFootnoteOpen(true);
    });

    view.addEventListener("load", onLoad);
    view.addEventListener("relocate", onRelocate);
    view.addEventListener("draw-annotation", onDrawAnnotation);
    view.addEventListener("create-overlay", onCreateOverlay);
    view.addEventListener("show-annotation", onShowAnnotation);
    view.addEventListener("link", onLink);
    container.addEventListener("wheel", onWheel, { passive: true });

    (async () => {
      try {
        const book = await loadBook(fileURL(id));
        if (cancelled) return;
        await view.open(book);
        if (cancelled) return;

        const { renderer } = view;
        applyLayout(renderer, rendererAttributes(typographyRef.current));
        renderer.setStyles(readerCSS(paletteRef.current, typographyRef.current));
        // Persist only real navigation. When the window resizes, the
        // paginator re-lays out the section and scrolls back to its anchor
        // (reason "anchor"); the visible range it then reports starts
        // earlier than where the reader was, and saving it is what used to
        // walk the saved position backwards.
        renderer.addEventListener("relocate", (re) => {
          const { reason } = (re as CustomEvent<{ reason?: string }>).detail;
          if (reason === "anchor") return;
          if (reason === "page" || reason === "scroll" || reason === "snap") onTurnRef.current();
          const cfi = view.lastLocation?.cfi;
          if (cfi) progress.current?.onLocation(cfi, view.lastLocation?.fraction);
          // The last page finishes the Book (ADR-0009).
          if ((renderer as { atEnd?: boolean }).atEnd) reachedEndRef.current();
        });

        setToc(book.toc ?? []);
        setMarks(
          chapterMarks(
            book.toc ?? [],
            (href) => {
              try {
                return view.resolveNavigation(href)?.index;
              } catch {
                return undefined;
              }
            },
            view.getSectionFractions(),
          ),
        );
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
      view.removeEventListener("link", onLink);
      view.removeEventListener("draw-annotation", onDrawAnnotation);
      view.removeEventListener("create-overlay", onCreateOverlay);
      view.removeEventListener("show-annotation", onShowAnnotation);
      container.removeEventListener("wheel", onWheel);
      closeFootnote();
      detachHistory();
      closeView(view);
      if (viewRef.current === view) viewRef.current = null;
      if (historyRef.current === history) historyRef.current = null;
    };
  }, [id, metaReady, settingsLoaded, savedLocation, progress, closeFootnote, historyNav.attach]);

  useEffect(() => {
    const css = readerCSS(palette, typography);
    const renderer = viewRef.current?.renderer;
    if (renderer) {
      applyLayout(renderer, rendererAttributes(typography));
      renderer.setStyles(css);
    }
    footnoteViewRef.current?.renderer?.setStyles(css);
  }, [palette, typography]);

  // Keeps the drawn highlights in step with the list: removed or moved ones
  // come off, new or recoloured ones go on.
  useEffect(() => {
    const view = viewRef.current;
    if (!view || loadState !== "ready") return;
    const drawn = drawnRef.current;
    const current = new Map(
      annotations.filter((a) => a.kind === "highlight").map((a) => [a.id, a] as const),
    );
    for (const [aid, was] of drawn) {
      const now = current.get(aid);
      if (!now || now.location !== was.location) {
        void view.deleteAnnotation({ value: was.location });
        drawn.delete(aid);
      }
    }
    for (const [aid, a] of current) {
      const was = drawn.get(aid);
      if (!was || was.color !== a.color) {
        void view.addAnnotation({ value: a.location, color: a.color });
        drawn.set(aid, { location: a.location, color: a.color });
      }
    }
  }, [annotations, loadState]);

  const highlightSelection = useCallback(
    (color: HighlightColor, withNote: boolean) => {
      const view = viewRef.current;
      const sel = selectionRef.current;
      if (!view || !sel) return;
      const text = sel.range.toString().replace(/\s+/g, " ").trim();
      const a = newAnnotation({
        kind: "highlight",
        location: view.getCFI(sel.index, sel.range),
        text: text.slice(0, 4000),
        color,
        chapter: chapterRef.current,
      });
      addAnnotation(a);
      sel.doc.getSelection()?.removeAllRanges();
      selectionRef.current = null;
      setSelectionMenu(null);
      if (withNote) {
        setAnnotationsOpen(true);
        setFocusAnnotation(a.id);
      }
    },
    [addAnnotation],
  );
  const copySelection = useCallback(() => {
    const sel = selectionRef.current;
    if (!sel) return;
    void navigator.clipboard?.writeText(sel.range.toString()).catch(() => {});
    setSelectionMenu(null);
  }, []);
  const goToAnnotation = useCallback((a: Annotation) => {
    void viewRef.current?.goTo(a.location);
  }, []);
  const closeAnnotations = useCallback(() => {
    setAnnotationsOpen(false);
    setFocusAnnotation(null);
  }, []);
  const bookmarkHere =
    annotationsAvailable && visibleCfi ? bookmarkAt(annotations, visibleCfi) : undefined;

  // Esc leaves immersive mode when there's no panel for it to close.
  useEffect(() => {
    if (!immersive) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (tocOpen || settingsOpen || shortcutsOpen || image || footnoteOpen || annotationsOpen)
        return;
      toggleImmersive();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [
    immersive,
    tocOpen,
    settingsOpen,
    shortcutsOpen,
    image,
    footnoteOpen,
    annotationsOpen,
    toggleImmersive,
  ]);

  const goPrev = useCallback(() => void viewRef.current?.goLeft(), []);
  const goNext = useCallback(() => void viewRef.current?.goRight(), []);
  const goTo = useCallback((target: string) => {
    void viewRef.current?.goTo(target);
  }, []);
  const closeToc = useCallback(() => setTocOpen(false), []);
  const closeSettings = useCallback(() => setSettingsOpen(false), []);
  const closeShortcuts = useCallback(() => setShortcutsOpen(false), []);
  const closeImage = useCallback(() => setImage(null), []);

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
  const seekLabel = useCallback(
    (f: number) => {
      const pct = `${Math.round(f * 100)}%`;
      const name = chapterAt(marks, f);
      return name ? `${name} · ${pct}` : pct;
    },
    [marks],
  );
  const seek = useCallback((f: number) => void viewRef.current?.goToFraction(f), []);
  const goBack = useCallback(() => historyRef.current?.back(), []);
  const goForward = useCallback(() => historyRef.current?.forward(), []);
  const pageColors = READING_COLORS[palette];
  // In immersive mode the header and footer float over the page and slide
  // away when the pointer rests.
  const hidden = immersive && !controlsVisible;
  const chrome = immersive ? "absolute inset-x-0 z-20 transition duration-300" : "relative";

  return (
    <div
      ref={rootRef}
      onPointerMove={poke}
      className={`relative flex h-screen flex-col ${hidden ? "cursor-none" : ""}`}
      style={{ background: pageColors.background }}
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
        <button
          type="button"
          data-settings-toggle
          onClick={() => setSettingsOpen((open) => !open)}
          aria-label={t.reader.settings}
          aria-expanded={settingsOpen}
          title={t.reader.settingsTitle}
          className={`${iconButton} font-display text-[14px] font-semibold`}
        >
          Aa
        </button>
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={goTo}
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

      <div className="relative flex-1 overflow-hidden">
        <div ref={containerRef} className="absolute inset-0" />

        {loadState === "loading" && (
          <p
            className="absolute inset-0 flex items-center justify-center text-[13px]"
            style={{ color: pageColors.color }}
          >
            {t.reader.openingBook}
          </p>
        )}
        {loadState === "error" && (
          <div
            role="alert"
            className="absolute inset-0 flex flex-col items-center justify-center gap-3"
            style={{ color: pageColors.color }}
          >
            <p className="text-[15px] font-medium">{t.reader.bookFailed}</p>
            <p className="max-w-sm text-center text-[13px] opacity-75">{t.reader.bookFailedHint}</p>
            <button
              type="button"
              onClick={() => navigate("/")}
              className="text-[13px] font-medium text-arcane-500 hover:text-arcane-600 dark:text-arcane-300"
            >
              {t.common.backToShelf}
            </button>
          </div>
        )}

        {settingsOpen && (
          <ReaderSettingsPanel
            typography={typography}
            onChange={updateTypography}
            onClose={closeSettings}
          />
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

        <FootnotePopup
          ref={footnoteHostRef}
          open={footnoteOpen}
          height={footnoteHeight}
          background={pageColors.background}
          onClose={closeFootnote}
        />
        {image && <ImageLightbox src={image.src} alt={image.alt} onClose={closeImage} />}
        {shortcutsOpen && <ShortcutsDialog onClose={closeShortcuts} />}
        {finished.notice && (
          <FinishedToast onUndo={finished.undo} onDismiss={finished.dismissNotice} />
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
        {selectionMenu && annotationsAvailable && (
          <SelectionMenu
            x={selectionMenu.x}
            y={selectionMenu.y}
            onHighlight={(color) => highlightSelection(color, false)}
            onNote={() => highlightSelection("yellow", true)}
            onCopy={copySelection}
          />
        )}

        <HistoryNav
          back={historyNav.back}
          forward={historyNav.forward}
          onBack={goBack}
          onForward={goForward}
          hidden={hidden}
        />

        <button
          type="button"
          aria-label={t.reader.previousPage}
          onClick={goPrev}
          className={`${pageTurnButton} left-4 ${hidden ? "pointer-events-none opacity-0" : ""}`}
        >
          <ChevronLeftIcon className="h-5 w-5" />
        </button>
        <button
          type="button"
          aria-label={t.reader.nextPage}
          onClick={goNext}
          className={`${pageTurnButton} right-4 ${hidden ? "pointer-events-none opacity-0" : ""}`}
        >
          <ChevronRightIcon className="h-5 w-5" />
        </button>
      </div>

      {/* On the page, so it takes the page's colours, not the app chrome's. */}
      <footer
        className={`${chrome} bottom-0 flex flex-col ${
          hidden ? "pointer-events-none translate-y-full opacity-0" : ""
        }`}
        style={{ background: pageColors.background }}
      >
        <SeekBar
          fraction={fraction}
          marks={marks.length <= 80 ? marks.map((m) => m.fraction).filter((f) => f > 0) : []}
          label={seekLabel}
          onSeek={seek}
          step={0.01}
          ariaLabel={t.reader.progress}
          trackStyle={{ background: pageColors.rule }}
        />
        <div
          className="flex h-8 items-center justify-between gap-4 px-6 text-[12px]"
          style={{ color: pageColors.color, opacity: 0.75 }}
        >
          <span className="truncate">{chapter?.label ?? ""}</span>
          <span className="flex flex-none items-center gap-3 tabular-nums">
            {timeLeft && (
              <span title={t.reader.leftInBook(formatMinutes(timeLeft.total, t.time))}>
                {t.reader.leftInChapter(formatMinutes(timeLeft.section, t.time))}
              </span>
            )}
            {percent !== null && <span>{percent}%</span>}
            <button
              type="button"
              onClick={() => setShortcutsOpen(true)}
              aria-label={t.reader.shortcuts}
              title={t.reader.shortcutsTitle}
              className="rounded px-1 font-semibold hover:opacity-100"
            >
              ?
            </button>
          </span>
        </div>
      </footer>
    </div>
  );
}
