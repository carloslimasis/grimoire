// Where a point on the progress bar lands (ROADMAP item 12): chapter marks
// for the EPUB bar and page numbers for the PDF one.

import type { TOCItem } from "foliate-js/view.js";

/** A chapter's start on the bar: its place in the book (0–1) and section. */
export interface ChapterMark {
  fraction: number;
  index: number;
  label: string;
}

/**
 * The top-level chapters of a reflowable book as points on the bar. Each TOC
 * entry is placed at the start of the section it points into (sectionStarts
 * is foliate's getSectionFractions()); entries that don't resolve, or that
 * share a section with the one before, are dropped.
 */
export function chapterMarks(
  toc: TOCItem[],
  sectionOf: (href: string) => number | undefined,
  sectionStarts: number[],
): ChapterMark[] {
  const marks: ChapterMark[] = [];
  for (const item of toc) {
    const index = sectionOf(item.href);
    const label = item.label?.trim();
    if (index === undefined || !label) continue;
    const fraction = sectionStarts[index];
    if (fraction === undefined) continue;
    if (marks.some((m) => m.index === index)) continue;
    marks.push({ fraction: Math.min(1, Math.max(0, fraction)), index, label });
  }
  return marks.sort((a, b) => a.fraction - b.fraction);
}

/** The chapter a point on the bar falls in. */
export function chapterAt(marks: ChapterMark[], fraction: number): string | undefined {
  let label: string | undefined;
  for (const m of marks) {
    if (m.fraction <= fraction) label = m.label;
    else break;
  }
  return label;
}

/** The chapter a section belongs to. */
export function chapterOfSection(marks: ChapterMark[], index: number): string | undefined {
  let label: string | undefined;
  for (const m of [...marks].sort((a, b) => a.index - b.index)) {
    if (m.index <= index) label = m.label;
    else break;
  }
  return label;
}

/**
 * The page a point on the PDF bar falls on. The bar fills to p/n on page p,
 * so page p spans (p−1)/n < f ≤ p/n, and a step of 1/n is one page.
 */
export function pageAt(fraction: number, numPages: number): number {
  // The epsilon keeps float noise (0.3 × 10 = 3.0000000000000004) on its page.
  return Math.min(numPages, Math.max(1, Math.ceil(fraction * numPages - 1e-9)));
}
