import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { coverURL } from "../api/client";
import { useInView } from "../hooks/useInView";
import { getOrGenerateThumbnail } from "../lib/pdfThumbnail";
import { readerPath } from "../routes";
import type { BookWithProgress } from "../types";

const platformLabels: Record<string, string> = {
  manning: "Manning",
  pragprog: "Pragprog",
  "casa-do-codigo": "Casa do Código",
  "humble-bundle": "Humble Bundle",
  leanpub: "Leanpub",
};

// BookCard shows a real cover for EPUBs (extracted server-side, see
// cover.go) and a real first-page thumbnail for PDFs (rendered client-side
// on demand, see lib/pdfThumbnail.ts and docs/adr/0003 for why), falling
// back to a flat placeholder tile with the title whenever neither is
// available — the grid never waits on or breaks around a missing image.
export default function BookCard({ book }: { book: BookWithProgress }) {
  const [containerRef, inView] = useInView<HTMLDivElement>();
  const [coverFailed, setCoverFailed] = useState(false);
  const [pdfThumbnail, setPdfThumbnail] = useState<string | null>(null);

  useEffect(() => {
    if (book.format !== "pdf" || !inView) return;
    let cancelled = false;
    getOrGenerateThumbnail(book).then((url) => {
      if (!cancelled) setPdfThumbnail(url);
      else if (url) URL.revokeObjectURL(url);
    });
    return () => {
      cancelled = true;
    };
  }, [book, inView]);

  useEffect(() => {
    return () => {
      if (pdfThumbnail) URL.revokeObjectURL(pdfThumbnail);
    };
  }, [pdfThumbnail]);

  const showEpubCover = book.format === "epub" && !coverFailed;
  const showPdfThumbnail = book.format === "pdf" && pdfThumbnail !== null;

  return (
    <Link
      to={readerPath(book)}
      className="group flex flex-col overflow-hidden rounded-lg border border-neutral-200 bg-white transition hover:border-sky-400 hover:shadow-md dark:border-neutral-800 dark:bg-neutral-900 dark:hover:border-sky-500"
    >
      <div ref={containerRef} className="aspect-[2/3] w-full bg-neutral-100 dark:bg-neutral-800">
        {showEpubCover ? (
          <img
            src={coverURL(book.id)}
            alt=""
            loading="lazy"
            className="h-full w-full object-cover"
            onError={() => setCoverFailed(true)}
          />
        ) : showPdfThumbnail ? (
          <img src={pdfThumbnail} alt="" className="h-full w-full object-cover" />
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
