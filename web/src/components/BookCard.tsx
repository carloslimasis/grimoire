import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { coverURL } from "../api/client";
import { useInView } from "../hooks/useInView";
import { gradientForTitle } from "../lib/coverPlaceholder";
import { getOrGenerateThumbnail } from "../lib/pdfThumbnail";
import { formatRelativeTime } from "../lib/relativeTime";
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
// on demand, see lib/pdfThumbnail.ts and docs/adr/0003 for why). Only when
// neither is available does it fall back to a gradient-plus-title "spine"
// treatment (lib/coverPlaceholder.ts) — deliberately never overlaid on a
// real cover image, which would just obscure real artwork.
export default function BookCard({
  book,
  badge,
}: {
  book: BookWithProgress;
  badge?: "continue" | "opened";
}) {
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
  const [gradientFrom, gradientTo] = gradientForTitle(book.title);

  return (
    <Link
      to={readerPath(book)}
      className="group flex flex-col overflow-hidden rounded-2xl border border-parchment-200 bg-white/80 shadow-sm transition duration-200 hover:-translate-y-1 hover:border-arcane-500 hover:shadow-[0_16px_30px_-14px_rgba(36,28,20,.38)] dark:border-midnight-600 dark:bg-midnight-700 dark:hover:border-arcane-300 dark:hover:shadow-[0_16px_30px_-14px_rgba(0,0,0,.55)]"
    >
      <div
        ref={containerRef}
        className="relative aspect-[2/3] w-full overflow-hidden bg-parchment-200 dark:bg-midnight-600"
      >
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
          <div
            className="flex h-full w-full items-end p-3.5"
            style={{ background: `linear-gradient(160deg, ${gradientFrom}, ${gradientTo})` }}
          >
            <div className="absolute inset-y-0 left-0 w-1.5 bg-black/25" aria-hidden="true" />
            <span className="font-display text-[13px] italic leading-tight text-parchment-100 line-clamp-4">
              {book.title}
            </span>
          </div>
        )}
      </div>
      <div className="flex flex-1 flex-col gap-1.5 p-3">
        <span className="line-clamp-2 font-display text-[13px] font-semibold leading-snug text-ink-900 dark:text-parchment-dark-100">
          {book.title}
        </span>
        <div className="mt-auto flex items-center gap-1.5 text-[10.5px] uppercase tracking-wide text-ink-500 dark:text-parchment-dark-500">
          <span>{platformLabels[book.platform] ?? book.platform}</span>
          <span aria-hidden="true">·</span>
          <span>{book.format}</span>
        </div>
        {badge === "continue" && (
          <span className="mt-0.5 inline-flex w-fit items-center rounded-full bg-arcane-500/10 px-2 py-0.5 text-[10px] font-semibold text-arcane-500 dark:bg-arcane-300/15 dark:text-arcane-200">
            Continue reading
          </span>
        )}
        {badge === "opened" && book.progress?.opened_at && (
          <span className="mt-0.5 inline-flex w-fit items-center rounded-full bg-gold-soft-light px-2 py-0.5 text-[10px] font-semibold text-gold-700 dark:bg-gold-soft-dark dark:text-gold-400">
            Opened {formatRelativeTime(book.progress.opened_at)}
          </span>
        )}
      </div>
    </Link>
  );
}
