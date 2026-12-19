// Registers the <foliate-view> custom element as a side effect.
import "foliate-js/view.js";
import {
  type FootnoteBeforeRenderDetail,
  FootnoteHandler,
  type FootnoteRenderDetail,
} from "foliate-js/footnotes.js";
import type { RelocateDetail, TOCItem, View } from "foliate-js/view.js";
import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { fileURL, getBook, markOpened } from "../api/client";
import FootnotePopup from "../components/FootnotePopup";
import ImageLightbox from "../components/ImageLightbox";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  ExpandIcon,
  ListIcon,
  MoonIcon,
  ShrinkIcon,
  SunIcon,
} from "../components/icons";
import ReaderSettingsPanel from "../components/ReaderSettingsPanel";
import ShortcutsDialog from "../components/ShortcutsDialog";
import TocPanel from "../components/TocPanel";
import { useDarkMode } from "../hooks/useDarkMode";
import { useImmersive } from "../hooks/useImmersive";
import { useProgressSaver } from "../hooks/useProgressSaver";
import { useReaderSettings } from "../hooks/useReaderSettings";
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
import { formatMinutes } from "../lib/timeLeft";
import { createWheelPager } from "../lib/wheelPager";

// The reader for reflowable books — EPUB, plus MOBI/AZW3 — rendered by
// foliate-js (ADR-0005). foliate-js does the layout (CSS multi-column
// pagination, touch swipes, link handling, search highlighting); this page
// owns everything around it: header, table of contents, settings, search,
// footnotes, image zoom, full screen, shortcuts, page-turn controls and
// progress.

type LoadState = "loading" | "ready" | "error";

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

  const [tocOpen, setTocOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [image, setImage] = useState<{ src: string; alt: string } | null>(null);
  const [footnoteOpen, setFootnoteOpen] = useState(false);
  const [footnoteHeight, setFootnoteHeight] = useState(FOOTNOTE_MIN_HEIGHT);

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
  const progress = useProgressSaver(id, savedLocation, metaReady);
  const { immersive, controlsVisible, toggle: toggleImmersive, poke } = useImmersive(rootRef);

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

  const closeFootnote = useCallback(() => {
    setFootnoteOpen(false);
    footnoteViewRef.current?.close();
    footnoteViewRef.current?.remove();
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
        case "zoomReset":
          updateTypography({ font_size: DEFAULT_TYPOGRAPHY.font_size });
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
    const onLoad = (e: Event) => {
      const { doc } = (e as CustomEvent<{ doc: Document }>).detail;
      doc.addEventListener("keydown", onSectionKeyDown);
      doc.addEventListener("wheel", onWheel, { passive: true });
      doc.addEventListener("pointermove", onSectionPointerMove, { passive: true });
      doc.addEventListener("click", onSectionClick);
    };
    const onRelocate = (e: Event) => {
      const detail = (e as CustomEvent<RelocateDetail>).detail;
      setChapter(detail.tocItem ?? null);
      setFraction(detail.fraction ?? null);
      setTimeLeft(detail.time);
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
      footnoteViewRef.current?.close();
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
      view.removeEventListener("link", onLink);
      container.removeEventListener("wheel", onWheel);
      closeFootnote();
      view.close();
      view.remove();
      if (viewRef.current === view) viewRef.current = null;
    };
  }, [id, metaReady, settingsLoaded, savedLocation, progress, closeFootnote]);

  useEffect(() => {
    const css = readerCSS(palette, typography);
    const renderer = viewRef.current?.renderer;
    if (renderer) {
      applyLayout(renderer, rendererAttributes(typography));
      renderer.setStyles(css);
    }
    footnoteViewRef.current?.renderer?.setStyles(css);
  }, [palette, typography]);

  // Esc leaves immersive mode when there's no panel for it to close.
  useEffect(() => {
    if (!immersive) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (tocOpen || settingsOpen || shortcutsOpen || image || footnoteOpen) return;
      toggleImmersive();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [immersive, tocOpen, settingsOpen, shortcutsOpen, image, footnoteOpen, toggleImmersive]);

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
          title="Table of contents (T)"
          className={iconButton}
        >
          <ListIcon className="h-[15px] w-[15px]" />
        </button>
        <button
          type="button"
          data-settings-toggle
          onClick={() => setSettingsOpen((open) => !open)}
          aria-label="Reading settings"
          aria-expanded={settingsOpen}
          title="Reading settings (A)"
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
        <button
          type="button"
          onClick={toggleTheme}
          aria-label="Toggle dark mode"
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
          aria-label={immersive ? "Exit full screen" : "Full screen"}
          aria-pressed={immersive}
          title="Full screen (F)"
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
            Opening book…
          </p>
        )}
        {loadState === "error" && (
          <div
            role="alert"
            className="absolute inset-0 flex flex-col items-center justify-center gap-3"
            style={{ color: pageColors.color }}
          >
            <p className="text-[15px] font-medium">This book couldn't be opened.</p>
            <p className="max-w-sm text-center text-[13px] opacity-75">
              The file may be damaged, or protected by DRM. Try another format of this book from the
              Shelf.
            </p>
            <button
              type="button"
              onClick={() => navigate("/")}
              className="text-[13px] font-medium text-arcane-500 hover:text-arcane-600 dark:text-arcane-300"
            >
              Back to the Shelf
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

        <button
          type="button"
          aria-label="Previous page"
          onClick={goPrev}
          className={`${pageTurnButton} left-4 ${hidden ? "pointer-events-none opacity-0" : ""}`}
        >
          <ChevronLeftIcon className="h-5 w-5" />
        </button>
        <button
          type="button"
          aria-label="Next page"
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
        <div
          role="progressbar"
          aria-label="Progress through the book"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={percent ?? 0}
          className="h-[3px] w-full"
          style={{ background: pageColors.rule }}
        >
          <div
            className="h-full bg-arcane-500 transition-[width] duration-300 dark:bg-arcane-300"
            style={{ width: `${percent ?? 0}%` }}
          />
        </div>
        <div
          className="flex h-8 items-center justify-between gap-4 px-6 text-[12px]"
          style={{ color: pageColors.color, opacity: 0.75 }}
        >
          <span className="truncate">{chapter?.label ?? ""}</span>
          <span className="flex flex-none items-center gap-3 tabular-nums">
            {timeLeft && (
              <span title={`About ${formatMinutes(timeLeft.total)} left in the book`}>
                {formatMinutes(timeLeft.section)} left in chapter
              </span>
            )}
            {percent !== null && <span>{percent}%</span>}
            <button
              type="button"
              onClick={() => setShortcutsOpen(true)}
              aria-label="Keyboard shortcuts"
              title="Keyboard shortcuts (?)"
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
