import { useState } from "react";
import { Link } from "react-router-dom";
import { coverURL } from "../api/client";
import { readerPath } from "../routes";
import type { BookWithProgress } from "../types";

const platformLabels: Record<string, string> = {
  manning: "Manning",
  pragprog: "Pragprog",
  "casa-do-codigo": "Casa do Código",
  "humble-bundle": "Humble Bundle",
  leanpub: "Leanpub",
};

// BookCard shows a real cover when the server has one (EPUB only — see
// docs/adr/0003 for why PDFs never get a server-side cover) and otherwise
// falls back to a flat placeholder tile with the title, so the grid never
// waits on or breaks around a missing image.
export default function BookCard({ book }: { book: BookWithProgress }) {
  const [coverFailed, setCoverFailed] = useState(false);
  const showCover = book.format === "epub" && !coverFailed;

  return (
    <Link
      to={readerPath(book)}
      className="group flex flex-col overflow-hidden rounded-lg border border-neutral-200 bg-white transition hover:border-sky-400 hover:shadow-md dark:border-neutral-800 dark:bg-neutral-900 dark:hover:border-sky-500"
    >
      <div className="aspect-[2/3] w-full bg-neutral-100 dark:bg-neutral-800">
        {showCover ? (
          <img
            src={coverURL(book.id)}
            alt=""
            loading="lazy"
            className="h-full w-full object-cover"
            onError={() => setCoverFailed(true)}
          />
        ) : (
          <div className="flex h-full w-full items-center justify-center p-3 text-center text-sm font-medium text-neutral-500 dark:text-neutral-400">
            {book.title}
          </div>
        )}
      </div>
      <div className="flex flex-1 flex-col gap-1 p-3">
        <span className="line-clamp-2 text-sm font-medium text-neutral-900 dark:text-neutral-100">
          {book.title}
        </span>
        <div className="mt-auto flex items-center gap-2 text-xs text-neutral-500 dark:text-neutral-400">
          <span>{platformLabels[book.platform] ?? book.platform}</span>
          <span aria-hidden="true">·</span>
          <span className="uppercase">{book.format}</span>
        </div>
      </div>
    </Link>
  );
}
