import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ReactReader } from "react-reader";
import type { Rendition } from "epubjs";
import { fileURL, getBook, markOpened, saveProgress } from "../api/client";
import InBookSearch, { type InBookSearchResult } from "../components/InBookSearch";

const SAVE_DEBOUNCE_MS = 1000;

export default function EpubReaderPage() {
  const { platform = "", filename = "" } = useParams();
  const id = `${platform}/${decodeURIComponent(filename)}`;
  const navigate = useNavigate();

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
        <InBookSearch
          onSearch={handleSearch}
          results={searchResults}
          searching={searching}
          onJump={(cfi) => renditionRef.current?.display(cfi)}
        />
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
            searchQuery={searchQuery}
            contextLength={40}
            onSearchResults={(results) => {
              setSearchResults(results.map((r) => ({ target: r.cfi, excerpt: r.excerpt })));
              setSearching(false);
            }}
            getRendition={(rendition) => {
              renditionRef.current = rendition;
            }}
          />
        )}
      </div>
    </div>
  );
}
