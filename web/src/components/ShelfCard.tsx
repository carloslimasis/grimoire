import { Link } from "react-router-dom";
import { useI18n } from "../i18n";
import type { ShelfBook } from "../lib/shelf";
import { readerPath } from "../routes";
import BookCover from "./BookCover";
import BookMenu from "./BookMenu";

// One Book on the Shelf: the cover and title open the file read last (or the
// preferred format), and each format has its own small link underneath.
// No box around it — the cover carries the colour.
export default function ShelfCard({
  book,
  showProgress = false,
  onToggleFinished,
}: {
  book: ShelfBook;
  showProgress?: boolean;
  onToggleFinished: (book: ShelfBook) => void;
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
        <span className="relative">
          <BookCover title={book.title} files={book.files} />
          {book.finished && (
            <span
              aria-hidden="true"
              className="absolute right-1.5 top-1.5 rounded-full bg-arcane-500 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-parchment-100 shadow dark:bg-arcane-300 dark:text-midnight-900"
            >
              {t.finished.badge}
            </span>
          )}
        </span>
        <span className="flex flex-col gap-0.5">
          <span className="line-clamp-2 text-[13px] font-semibold leading-snug text-ink-900 dark:text-parchment-dark-100">
            {book.title}
            {book.finished && <span className="sr-only">, {t.finished.badge}</span>}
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

      <div className="flex items-start justify-between gap-1">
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
        <BookMenu
          label={t.finished.moreFor(book.title)}
          items={[
            {
              label: book.finished ? t.finished.markUnread : t.finished.markFinished,
              onSelect: () => onToggleFinished(book),
            },
          ]}
          buttonClassName="-mt-0.5 flex h-5 w-6 flex-none items-center justify-center rounded text-[13px] font-bold text-ink-500 transition hover:bg-parchment-200/70 hover:text-ink-900 dark:text-parchment-dark-500 dark:hover:bg-midnight-700 dark:hover:text-parchment-dark-100"
        />
      </div>
    </article>
  );
}
