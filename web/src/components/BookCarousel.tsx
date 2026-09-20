import BookCard from "./BookCard";
import type { BookWithProgress } from "../types";

export default function BookCarousel({
  title,
  books,
}: {
  title: string;
  books: BookWithProgress[];
}) {
  if (books.length === 0) {
    return null;
  }

  return (
    <section>
      <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-neutral-500 dark:text-neutral-400">
        {title}
      </h2>
      <div className="flex gap-4 overflow-x-auto pb-2">
        {books.map((book) => (
          <div key={book.id} className="w-36 flex-none sm:w-44">
            <BookCard book={book} />
          </div>
        ))}
      </div>
    </section>
  );
}
