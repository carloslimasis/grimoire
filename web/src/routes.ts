import type { BookWithProgress } from "./types";

// Book IDs ("{platform}/{filename}") contain a "/", which React Router
// route params can't capture in one segment without a wildcard. Splitting
// platform and filename into two path segments avoids that entirely — the
// reader pages (M5/M6) reconstruct the ID as `${platform}/${filename}`.
export function readerPath(book: BookWithProgress): string {
  const filename = book.id.slice(book.platform.length + 1);
  return `/read/${book.format}/${book.platform}/${encodeURIComponent(filename)}`;
}
