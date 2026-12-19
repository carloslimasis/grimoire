import { collapse, compare } from "foliate-js/epubcfi.js";
import en, { type Messages } from "../i18n/en";
import type { Annotation, HighlightColor } from "../types";

// Bookmarks, highlights and notes (ROADMAP item 10, v1.1): ordering, the
// "is this page bookmarked" test, and the Markdown export.

/** Highlight colours as drawn over the page (at the overlay's 30% opacity). */
export const HIGHLIGHT_COLORS: Record<HighlightColor, string> = {
  yellow: "#f2c53d",
  green: "#6cc070",
  blue: "#5aa0e0",
  pink: "#e57fae",
};

export function newAnnotation(
  fields: Pick<Annotation, "kind" | "location"> & Partial<Annotation>,
  now: Date = new Date(),
): Annotation {
  const at = now.toISOString().replace(/\.\d{3}Z$/, "Z");
  return { id: crypto.randomUUID(), created_at: at, updated_at: at, ...fields };
}

const isPage = (location: string) => /^\d+$/.test(location);

/** Reading order: PDF pages numerically, EPUB CFIs by position. */
export function compareLocations(a: string, b: string): number {
  if (isPage(a) && isPage(b)) return Number(a) - Number(b);
  try {
    return compare(a, b);
  } catch {
    return a.localeCompare(b);
  }
}

export function sortAnnotations(list: Annotation[]): Annotation[] {
  return [...list].sort(
    (a, b) => compareLocations(a.location, b.location) || a.created_at.localeCompare(b.created_at),
  );
}

/**
 * The bookmark on the page the reader is looking at, if any: one whose
 * location falls inside the visible range (an EPUB range CFI), or on the
 * same PDF page.
 */
export function bookmarkAt(list: Annotation[], visible: string): Annotation | undefined {
  const bookmarks = list.filter((a) => a.kind === "bookmark");
  if (isPage(visible)) return bookmarks.find((b) => b.location === visible);
  try {
    const start = collapse(visible);
    const end = collapse(visible, true);
    return bookmarks.find(
      (b) =>
        !isPage(b.location) && compare(b.location, start) >= 0 && compare(b.location, end) <= 0,
    );
  } catch {
    return undefined;
  }
}

const quote = (text: string) =>
  text
    .trim()
    .split(/\n+/)
    .map((line) => `> ${line.trim()}`)
    .join("\n");

/**
 * Everything noted in a book as Markdown, in reading order and grouped by
 * chapter: highlights as quotes followed by their note, bookmarks as list
 * items.
 */
export function annotationsToMarkdown(
  book: { title: string; authors?: string[] },
  list: Annotation[],
  t: Messages["annotations"] = en.annotations,
): string {
  const out: string[] = [`# ${book.title}`];
  if (book.authors?.length) out.push(`*${book.authors.join(", ")}*`);
  let chapter: string | undefined;
  for (const a of sortAnnotations(list)) {
    if (a.chapter && a.chapter !== chapter) {
      chapter = a.chapter;
      out.push(`## ${chapter}`);
    }
    if (a.kind === "highlight") {
      out.push(quote(a.text || "…"));
      if (a.note?.trim()) out.push(a.note.trim());
    } else {
      const where = isPage(a.location) ? t.mdPage(a.location) : a.text?.trim() || t.mdBookmark;
      out.push(`- 🔖 ${where}${a.note?.trim() ? ` — ${a.note.trim()}` : ""}`);
    }
  }
  return `${out.join("\n\n")}\n`;
}
