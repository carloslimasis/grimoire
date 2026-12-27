import type { BookFormat, BookWithProgress } from "../types";
import { platformLabel } from "./platforms";

// The Shelf shows one entry per Book — a title with one or more format files
// (CONTEXT.md). The API lists files; this groups them by book_key and derives
// everything the Shelf sorts, filters and displays from the group.

/** Preferred format to open when a Book has never been read. */
const FORMAT_ORDER: BookFormat[] = ["epub", "azw3", "mobi", "pdf"];

export interface ShelfBook {
  key: string;
  title: string;
  authors: string[];
  publisher?: string;
  platform: string;
  /** Every format file, in FORMAT_ORDER. */
  files: BookWithProgress[];
  /** The file opened by clicking the Book: the last one read, else the preferred format. */
  primary: BookWithProgress;
  /** The file most recently read or opened, if any. */
  lastRead?: BookWithProgress;
  /** When lastRead was last read or opened (ISO 8601). */
  lastActivity?: string;
  /** How far through lastRead the reader is, 0–1. */
  fraction?: number;
  /** The newest file's modification time (ISO 8601) — "recently added". */
  addedAt: string;
  /** When the Book was marked Finished (ISO 8601), if it is (ADR-0009). */
  finished?: string;
}

export type SortKey = "recent" | "title" | "author" | "added";

export type GroupKey = "none" | "platform";

/** The Shelf's Finished filter. */
export type StatusKey = "all" | "unread" | "finished";

export function matchesStatus(book: ShelfBook, status: StatusKey): boolean {
  if (status === "all") return true;
  return status === "finished" ? Boolean(book.finished) : !book.finished;
}

function formatRank(format: BookFormat): number {
  const i = FORMAT_ORDER.indexOf(format);
  return i === -1 ? FORMAT_ORDER.length : i;
}

function activityOf(file: BookWithProgress): string | undefined {
  const { updated_at: updated, opened_at: opened } = file.progress ?? {};
  if (!updated) return opened;
  if (!opened) return updated;
  return updated > opened ? updated : opened;
}

function maxISO(values: (string | undefined)[]): string | undefined {
  return values.reduce<string | undefined>(
    (max, v) => (v && (!max || v > max) ? v : max),
    undefined,
  );
}

export function groupBooks(files: BookWithProgress[]): ShelfBook[] {
  const groups = new Map<string, BookWithProgress[]>();
  for (const file of files) {
    const key = file.book_key || file.id;
    const group = groups.get(key);
    if (group) group.push(file);
    else groups.set(key, [file]);
  }

  return Array.from(groups, ([key, group]) => {
    const sorted = [...group].sort((a, b) => formatRank(a.format) - formatRank(b.format));
    // The format that declared the most about itself names the Book (PDFs
    // carry only the filename-derived title — see internal/reader/metadata.go).
    const named = sorted.find((f) => f.authors?.length) ?? sorted[0];
    const lastActivity = maxISO(sorted.map(activityOf));
    const lastRead = lastActivity ? sorted.find((f) => activityOf(f) === lastActivity) : undefined;
    return {
      key,
      title: named.title,
      authors: named.authors ?? [],
      publisher: sorted.find((f) => f.publisher)?.publisher,
      platform: named.platform,
      files: sorted,
      primary: lastRead ?? sorted[0],
      lastRead,
      lastActivity,
      fraction: lastRead?.progress?.fraction,
      addedAt: maxISO(sorted.map((f) => f.mod_time)) ?? "",
      finished: maxISO(sorted.map((f) => f.finished)),
    };
  });
}

/** Books with a saved position that aren't Finished, most recent first. */
export function continueReading(books: ShelfBook[]): ShelfBook[] {
  return books
    .filter((b) => b.lastRead?.progress?.location && !b.finished)
    .sort((a, b) => (b.lastActivity ?? "").localeCompare(a.lastActivity ?? ""));
}

/** Lower-cased with accents stripped, so "codigo" finds "Código". */
export function foldText(s: string): string {
  return s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

/** Every word of the query must appear in the title, an author, the publisher or the platform. */
export function matchesQuery(book: ShelfBook, query: string): boolean {
  const words = foldText(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return true;
  const haystack = foldText(
    [book.title, ...book.authors, book.publisher ?? "", platformLabel(book.platform)].join(" "),
  );
  return words.every((w) => haystack.includes(w));
}

const collator = new Intl.Collator(undefined, { sensitivity: "base", numeric: true });

const byTitle = (a: ShelfBook, b: ShelfBook) => collator.compare(a.title, b.title);

export function sortBooks(books: ShelfBook[], by: SortKey): ShelfBook[] {
  const out = [...books];
  switch (by) {
    case "title":
      return out.sort(byTitle);
    case "author":
      // Books without an author go last rather than first.
      return out.sort((a, b) => {
        if (!a.authors.length || !b.authors.length) {
          return Number(!a.authors.length) - Number(!b.authors.length) || byTitle(a, b);
        }
        return collator.compare(a.authors[0], b.authors[0]) || byTitle(a, b);
      });
    case "added":
      return out.sort((a, b) => b.addedAt.localeCompare(a.addedAt) || byTitle(a, b));
    case "recent":
      // Read or opened books by recency, then the never-opened ones by title.
      return out.sort(
        (a, b) => (b.lastActivity ?? "").localeCompare(a.lastActivity ?? "") || byTitle(a, b),
      );
  }
}
