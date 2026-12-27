import { Link } from "react-router-dom";
import { useI18n } from "../i18n";
import type { ShelfBook } from "../lib/shelf";
import { readerPath } from "../routes";
import BookCover from "./BookCover";
import BookMenu from "./BookMenu";

/** How far through a Book the reader is: a thin line and the percentage. */
export function BookProgressBar({ book }: { book: ShelfBook }) {
  const { t } = useI18n();
  if (book.fraction === undefined) return null;
  const percent = Math.round(book.fraction * 100);
  return (
    <div className="flex items-center gap-2.5">
      <div
        role="progressbar"
        aria-label={t.shelf.progressOf(book.title)}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="h-0.5 flex-1 overflow-hidden rounded-full bg-parchment-200 dark:bg-midnight-600"
      >
        <div
          className="h-full rounded-full bg-arcane-500 dark:bg-arcane-300"
          style={{ width: `${percent}%` }}
        />
      </div>
      <span className="text-[11.5px] tabular-nums text-ink-500 dark:text-parchment-dark-500">
        {percent}%
      </span>
    </div>
  );
}

/** One small link per format file of a Book, and its "⋯" menu. */
export function BookActions({
  book,
  onToggleFinished,
  linkClassName,
  menuClassName,
}: {
  book: ShelfBook;
  onToggleFinished: (book: ShelfBook) => void;
  linkClassName: string;
  menuClassName: string;
}) {
  const { t } = useI18n();
  return (
    <>
      <ul className="flex flex-wrap gap-1" aria-label={t.shelf.formatsOf(book.title)}>
        {book.files.map((f) => (
          <li key={f.id}>
            <Link
              to={readerPath(f)}
              aria-label={t.shelf.openAs(book.title, f.format.toUpperCase())}
              className={`block rounded px-1.5 py-0.5 text-[10.5px] font-medium uppercase tracking-wide transition focus-visible:outline-2 ${linkClassName}`}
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
        buttonClassName={`flex items-center justify-center rounded text-[13px] transition focus-visible:outline-2 ${menuClassName}`}
      />
    </>
  );
}

// One Book on the Shelf: the cover and title open the file read last (or the
// preferred format). No box around it — the cover carries the colour. The
// formats and the menu wait on a strip along the cover's lower edge, shown on
// hover, when the keyboard reaches them, and always where nothing can hover.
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
  return (
    <article className="group relative flex flex-col gap-2">
      <Link
        to={readerPath(book.primary)}
        className="flex flex-col gap-2.5 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-arcane-500 dark:focus-visible:outline-arcane-300"
      >
        <span className="relative">
          <BookCover title={book.title} files={book.files} />
          {book.finished && (
            <span
              aria-hidden="true"
              className="absolute right-1.5 top-1.5 rounded bg-gold-soft-light px-1.5 py-0.5 text-[10.5px] font-semibold text-gold-700 shadow-sm transition duration-200 group-hover:-translate-y-1"
            >
              {t.finished.badge}
            </span>
          )}
        </span>
        <span className="flex flex-col gap-0.5">
          <span className="line-clamp-2 font-display text-[14.5px] leading-snug text-ink-900 dark:text-parchment-dark-100">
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

      {showProgress && <BookProgressBar book={book} />}

      {/* The cover's own box, laid over it: links can't nest in the link above. */}
      <div className="pointer-events-none absolute inset-x-0 top-0 flex aspect-[2/3] items-end">
        <div className="pointer-events-auto flex w-full items-center justify-between gap-1 rounded-b-[3px] bg-midnight-900/95 px-1.5 py-1.5 opacity-0 transition duration-200 group-focus-within:opacity-100 group-hover:-translate-y-1 group-hover:opacity-100 [@media(hover:none)]:opacity-100">
          <BookActions
            book={book}
            onToggleFinished={onToggleFinished}
            linkClassName="bg-white/10 text-parchment-dark-100 hover:bg-white/20 focus-visible:outline-arcane-300"
            menuClassName="h-6 w-7 text-parchment-dark-100 hover:bg-white/20 focus-visible:outline-arcane-300"
          />
        </div>
      </div>
    </article>
  );
}
