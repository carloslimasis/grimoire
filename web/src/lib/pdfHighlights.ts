import type { PageRect } from "../types";

// PDF highlights are stored as geometry, not text: pdf.js's text layer
// splits a passage into separately positioned runs, so a stored passage
// can't be found again reliably, but the boxes the selection covered can be
// redrawn exactly — at any zoom, as fractions of the page.

const MAX_RECTS = 500;
/** Boxes thinner than this (as a fraction of the page) are selection noise. */
const MIN_SIZE = 0.002;

type Box = { left: number; top: number; width: number; height: number };

/** The selection's boxes relative to `page`, clipped to it, de-duplicated. */
export function selectionRects(boxes: Iterable<Box>, page: Box): PageRect[] {
  const out: PageRect[] = [];
  const seen = new Set<string>();
  for (const b of boxes) {
    const left = Math.max(b.left, page.left);
    const top = Math.max(b.top, page.top);
    const right = Math.min(b.left + b.width, page.left + page.width);
    const bottom = Math.min(b.top + b.height, page.top + page.height);
    const r: PageRect = {
      x: (left - page.left) / page.width,
      y: (top - page.top) / page.height,
      w: (right - left) / page.width,
      h: (bottom - top) / page.height,
    };
    if (r.w < MIN_SIZE || r.h < MIN_SIZE) continue;
    const key = [r.x, r.y, r.w, r.h].map((n) => n.toFixed(4)).join();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(r);
    if (out.length === MAX_RECTS) break;
  }
  return out;
}
