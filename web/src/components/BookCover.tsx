import { useEffect, useState } from "react";
import { coverURL } from "../api/client";
import { useInView } from "../hooks/useInView";
import { gradientForTitle } from "../lib/coverPlaceholder";
import { getOrGenerateThumbnail } from "../lib/pdfThumbnail";
import type { BookWithProgress } from "../types";

const MIN_COVER_WIDTH = 32;

// A Book's cover, from whichever of its files can provide one: the cover
// EPUB/MOBI/AZW3 files declare (extracted server-side, cover.go), else a
// render of a PDF's first page (client-side, lib/pdfThumbnail.ts — see
// ADR-0003). Only when neither exists does it draw a placeholder spine.
//
// The cover keeps its own proportions — no cropping to a fixed ratio — and
// sits on the bottom of its box so a row of covers shares a baseline.
export default function BookCover({ title, files }: { title: string; files: BookWithProgress[] }) {
  const [containerRef, inView] = useInView<HTMLDivElement>();
  const declared = files.find((f) => f.format !== "pdf");
  const pdf = files.find((f) => f.format === "pdf");
  const [declaredFailed, setDeclaredFailed] = useState(false);
  const [pdfThumbnail, setPdfThumbnail] = useState<string | null>(null);

  const wantPdf = pdf !== undefined && (declared === undefined || declaredFailed);
  useEffect(() => {
    if (!wantPdf || !inView || !pdf) return;
    let cancelled = false;
    getOrGenerateThumbnail(pdf).then((url) => {
      if (!cancelled) setPdfThumbnail(url);
      else if (url) URL.revokeObjectURL(url);
    });
    return () => {
      cancelled = true;
    };
  }, [pdf, wantPdf, inView]);

  useEffect(() => {
    return () => {
      if (pdfThumbnail) URL.revokeObjectURL(pdfThumbnail);
    };
  }, [pdfThumbnail]);

  const src = declared && !declaredFailed ? coverURL(declared.id) : wantPdf ? pdfThumbnail : null;
  const [from, to] = gradientForTitle(title);

  return (
    <div ref={containerRef} className="flex aspect-[2/3] w-full items-end justify-center">
      {src ? (
        <img
          src={src}
          alt=""
          loading="lazy"
          onError={() => setDeclaredFailed(true)}
          // A "cover" a few pixels wide (some books declare a 1×1 spacer)
          // would render as a dot; the placeholder reads better.
          onLoad={(e) => {
            if (e.currentTarget.naturalWidth < MIN_COVER_WIDTH) setDeclaredFailed(true);
          }}
          className="max-h-full max-w-full rounded-[3px] shadow-[0_10px_24px_-12px_rgba(20,14,8,.55)] ring-1 ring-black/5 transition duration-200 group-hover:-translate-y-1 group-hover:shadow-[0_18px_32px_-14px_rgba(20,14,8,.6)] dark:ring-white/10"
        />
      ) : (
        <div
          aria-hidden="true"
          className="relative flex h-full w-full items-end rounded-[3px] p-3.5 shadow-[0_10px_24px_-12px_rgba(20,14,8,.55)] transition duration-200 group-hover:-translate-y-1"
          style={{ background: `linear-gradient(160deg, ${from}, ${to})` }}
        >
          <span className="absolute inset-y-0 left-0 w-1.5 rounded-l-[3px] bg-black/25" />
          <span className="font-display text-[13px] italic leading-tight text-parchment-100 line-clamp-5">
            {title}
          </span>
        </div>
      )}
    </div>
  );
}
