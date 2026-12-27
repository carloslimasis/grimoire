import type { CSSProperties, Ref } from "react";
import { useNavigate } from "react-router-dom";
import { useI18n } from "../i18n";
import { quietButton } from "../lib/quietButton";
import BookMenu, { type BookMenuItem } from "./BookMenu";
import InBookSearch, { type InBookSearchResult } from "./InBookSearch";
import { BookmarkIcon, ChevronLeftIcon, ListIcon, NotesIcon } from "./icons";

interface Toggle {
  open: boolean;
  onToggle: () => void;
}

// The line above the page in both readers (ROADMAP item 13). It has the
// page's own colours and no edge of its own, so the book is all there is to
// look at: the way back, the title, and the few controls used while reading.
// Everything else is in the "⋯" menu.
export default function ReaderHeader({
  ref,
  title,
  className,
  style,
  toc,
  settings,
  search,
  bookmark,
  notes,
  menu,
}: {
  ref?: Ref<HTMLElement>;
  title: string;
  className: string;
  style: CSSProperties;
  toc: Toggle;
  /** Reflowable books only. */
  settings?: Toggle;
  search: Toggle & {
    onSearch: (query: string) => void;
    results: InBookSearchResult[];
    searching: boolean;
    onJump: (target: string) => void;
  };
  /** Absent while annotations can't be saved, like notes. */
  bookmark?: { marked: boolean; onToggle: () => void };
  notes?: Toggle;
  menu: BookMenuItem[];
}) {
  const { t } = useI18n();
  const navigate = useNavigate();
  return (
    <header
      ref={ref}
      className={`grid h-12 flex-none grid-cols-[1fr_minmax(0,auto)_1fr] items-center gap-4 px-4 ${className}`}
      style={style}
    >
      <button
        type="button"
        onClick={() => navigate("/")}
        className="flex items-center gap-1.5 justify-self-start rounded-lg py-1.5 pl-1.5 pr-3 text-[13px] font-medium opacity-70 transition hover:bg-current/10 hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-current"
      >
        <ChevronLeftIcon className="h-4 w-4" />
        {t.common.shelf}
      </button>
      <h1 className="truncate font-display text-[14.5px] opacity-80">{title}</h1>
      <div className="flex items-center gap-0.5 justify-self-end">
        <button
          type="button"
          onClick={toc.onToggle}
          aria-label={t.reader.toc}
          aria-expanded={toc.open}
          title={t.reader.tocTitle}
          className={quietButton}
        >
          <ListIcon className="h-[17px] w-[17px]" />
        </button>
        <InBookSearch {...search} />
        {settings && (
          <button
            type="button"
            data-settings-toggle
            onClick={settings.onToggle}
            aria-label={t.reader.settings}
            aria-expanded={settings.open}
            title={t.reader.settingsTitle}
            className={`${quietButton} font-display text-[15px]`}
          >
            Aa
          </button>
        )}
        {bookmark && (
          <button
            type="button"
            onClick={bookmark.onToggle}
            aria-label={bookmark.marked ? t.reader.removeBookmark : t.reader.bookmarkThisPage}
            aria-pressed={bookmark.marked}
            title={t.reader.bookmarkTitle}
            className={quietButton}
          >
            <BookmarkIcon filled={bookmark.marked} className="h-[17px] w-[17px]" />
          </button>
        )}
        {notes && (
          <button
            type="button"
            onClick={notes.onToggle}
            aria-label={t.reader.annotations}
            aria-expanded={notes.open}
            title={t.reader.annotationsTitle}
            className={quietButton}
          >
            <NotesIcon className="h-[17px] w-[17px]" />
          </button>
        )}
        <BookMenu label={t.finished.more} items={menu} buttonClassName={quietButton} />
      </div>
    </header>
  );
}
