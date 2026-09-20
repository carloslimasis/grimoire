import BookCard from "./BookCard";
import type { BookWithProgress } from "../types";

export default function BookCarousel({
  title,
  books,
  badge,
}: {
  title: string;
  books: BookWithProgress[];
  badge?: "continue" | "opened";
}) {
  if (books.length === 0) {
    return null;
  }

  return (
    <section>
      <div className="mb-3 flex items-baseline gap-3">
        <h2 className="font-display text-lg font-semibold text-ink-900 dark:text-parchment-dark-100">{title}</h2>
        <span className="h-px flex-1 bg-parchment-200 dark:bg-midnight-600" aria-hidden="true" />
      </div>
      <div className="flex gap-5 overflow-x-auto pb-2">
        {books.map((book) => (
          <div key={book.id} className="w-40 flex-none sm:w-44">
            <BookCard book={book} badge={badge} />
          </div>
        ))}
      </div>
    </section>
  );
}
