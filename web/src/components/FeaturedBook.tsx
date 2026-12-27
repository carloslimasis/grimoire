import { Link } from "react-router-dom";
import { useI18n } from "../i18n";
import type { ShelfBook } from "../lib/shelf";
import { formatMinutes } from "../lib/timeLeft";
import { readerPath } from "../routes";
import BookCover from "./BookCover";
import { BookActions, BookProgressBar } from "./ShelfCard";

// The Book read last, at the head of the Shelf: where the reader was, and one
// button back to it.
export default function FeaturedBook({
  book,
  onToggleFinished,
}: {
  book: ShelfBook;
  onToggleFinished: (book: ShelfBook) => void;
}) {
  const { t } = useI18n();
  const to = readerPath(book.primary);
  const { chapter, chapter_minutes_left: minutes } = book.lastRead?.progress ?? {};
  return (
    <article className="flex items-center gap-6 sm:gap-8">
      {/* The title is the same link, so this one is for the pointer only. */}
      <Link to={to} aria-hidden="true" tabIndex={-1} className="group w-32 flex-none sm:w-48">
        <BookCover title={book.title} files={book.files} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <Link
          to={to}
          className="rounded-sm focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-arcane-500 dark:focus-visible:outline-arcane-300"
        >
          <span className="line-clamp-3 font-display text-[22px] leading-tight text-ink-900 sm:text-[30px] dark:text-parchment-dark-100">
            {book.title}
          </span>
          {book.authors.length > 0 && (
            <span className="mt-1 line-clamp-1 text-[13.5px] text-ink-500 dark:text-parchment-dark-500">
              {book.authors.join(", ")}
            </span>
          )}
        </Link>
        <div className="mt-5 flex max-w-80 flex-col gap-1.5">
          {chapter && (
            <p className="truncate text-[13px] text-ink-900 dark:text-parchment-dark-100">
              {t.shelf.chapter(chapter)}
            </p>
          )}
          <BookProgressBar book={book} />
          {minutes !== undefined && (
            <p className="text-[12px] text-ink-500 dark:text-parchment-dark-500">
              {t.reader.leftInChapter(formatMinutes(minutes, t.time))}
            </p>
          )}
        </div>
        <div className="mt-5 flex flex-wrap items-center gap-3">
          <Link
            to={to}
            aria-label={t.shelf.resumeBook(book.title)}
            className="rounded-lg bg-arcane-500 px-5 py-2 text-[13.5px] font-medium text-parchment-100 transition hover:bg-arcane-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-arcane-500 dark:bg-arcane-300 dark:text-midnight-900 dark:hover:bg-arcane-200 dark:focus-visible:outline-arcane-300"
          >
            {t.shelf.resume}
          </Link>
          <BookActions
            book={book}
            onToggleFinished={onToggleFinished}
            linkClassName="text-ink-500 hover:bg-parchment-200/70 hover:text-ink-900 focus-visible:outline-arcane-500 dark:text-parchment-dark-500 dark:hover:bg-midnight-700 dark:hover:text-parchment-dark-100"
            menuClassName="h-7 w-8 text-ink-500 hover:bg-parchment-200/70 hover:text-ink-900 focus-visible:outline-arcane-500 dark:text-parchment-dark-500 dark:hover:bg-midnight-700 dark:hover:text-parchment-dark-100"
          />
        </div>
      </div>
    </article>
  );
}
