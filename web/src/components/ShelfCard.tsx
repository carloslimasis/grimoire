import { Link } from "react-router-dom";
import { useI18n } from "../i18n";
import type { ShelfBook } from "../lib/shelf";
import { readerPath } from "../routes";
import BookCover from "./BookCover";

// One Book on the Shelf: the cover and title open the file read last (or the
// preferred format), and each format has its own small link underneath.
// No box around it — the cover carries the colour.
export default function ShelfCard({
  book,
  showProgress = false,
}: {
  book: ShelfBook;
  showProgress?: boolean;
}) {
  const { t } = useI18n();
  const percent =
    showProgress && book.fraction !== undefined ? Math.round(book.fraction * 100) : null;

  return (
    <article className="flex flex-col gap-2.5">
      <Link
        to={readerPath(book.primary)}
        className="group flex flex-col gap-2.5 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-arcane-500"
      >
        <BookCover title={book.title} files={book.files} />
        <span className="flex flex-col gap-0.5">
          <span className="line-clamp-2 text-[13px] font-semibold leading-snug text-ink-900 dark:text-parchment-dark-100">
            {book.title}
          </span>
          {book.authors.length > 0 && (
            <span className="line-clamp-1 text-[12px] text-ink-500 dark:text-parchment-dark-500">
              {book.authors.join(", ")}
            </span>
          )}
        </span>
      </Link>

      {percent !== null && (
        <div className="flex items-center gap-2">
          <div
            role="progressbar"
            aria-label={t.shelf.progressOf(book.title)}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={percent}
            className="h-1 flex-1 overflow-hidden rounded-full bg-parchment-200 dark:bg-midnight-600"
          >
            <div
              className="h-full rounded-full bg-arcane-500 dark:bg-arcane-300"
              style={{ width: `${percent}%` }}
            />
          </div>
          <span className="text-[11px] tabular-nums text-ink-500 dark:text-parchment-dark-500">
            {percent}%
          </span>
        </div>
      )}

      <ul className="flex flex-wrap gap-1.5" aria-label={t.shelf.formatsOf(book.title)}>
        {book.files.map((f) => (
          <li key={f.id}>
            <Link
              to={readerPath(f)}
              aria-label={t.shelf.openAs(book.title, f.format.toUpperCase())}
              className="rounded border border-parchment-200 px-1.5 py-px text-[10px] font-medium uppercase tracking-wide text-ink-500 transition hover:border-arcane-500 hover:text-arcane-500 dark:border-midnight-600 dark:text-parchment-dark-500 dark:hover:border-arcane-300 dark:hover:text-arcane-200"
            >
              {f.format}
            </Link>
          </li>
        ))}
      </ul>
    </article>
  );
}
