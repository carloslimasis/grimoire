import BookCard from "./BookCard";
import type { BookWithProgress } from "../types";

export default function LibraryGrid({ books }: { books: BookWithProgress[] }) {
  if (books.length === 0) {
    return (
      <p className="py-12 text-center text-sm text-neutral-500 dark:text-neutral-400">
        No books match your search/filter.
      </p>
    );
  }

  return (
    <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
      {books.map((book) => (
        <BookCard key={book.id} book={book} />
      ))}
    </div>
  );
}
