import type { PDFView } from "../types";

// What a PDF's view settings mean in pixels, and the outline it navigates by.

export const DEFAULT_PDF_VIEW: PDFView = { fit: "width", scale: 1, layout: "paged" };

/** Zoom stops for zooming in and out from wherever the reader is. */
const ZOOM_STOPS = [0.25, 0.5, 0.67, 0.8, 1, 1.25, 1.5, 2, 3, 4, 5];

/** Breathing room kept around the page when fitting it to the window (px). */
const FIT_PADDING = 48;

/** The scale that shows a page of `page` size (at scale 1) as `view` asks, in `area`. */
export function scaleFor(
  view: PDFView,
  page: { width: number; height: number },
  area: { width: number; height: number },
): number {
  if (view.fit === "custom") return view.scale;
  const byWidth = Math.max(0.1, (area.width - FIT_PADDING) / page.width);
  if (view.fit === "width") return byWidth;
  const byHeight = Math.max(0.1, (area.height - FIT_PADDING) / page.height);
  return Math.min(byWidth, byHeight);
}

/** The next zoom stop above (1) or below (-1) the current scale. */
export function stepZoom(scale: number, direction: 1 | -1): number {
  if (direction === 1)
    return ZOOM_STOPS.find((s) => s > scale + 0.001) ?? ZOOM_STOPS.at(-1) ?? scale;
  return [...ZOOM_STOPS].reverse().find((s) => s < scale - 0.001) ?? ZOOM_STOPS[0];
}

export interface OutlineItem {
  label: string;
  /** The 1-based page the entry points at, as a string (TocPanel's href). */
  href: string;
  subitems?: OutlineItem[];
}

/** The outline entry the reader is in: the last one, in reading order, starting at or before `page`. */
export function currentOutlineHref(items: OutlineItem[], page: number): string | undefined {
  let current: string | undefined;
  const walk = (list: OutlineItem[]) => {
    for (const item of list) {
      if (Number(item.href) <= page) current = item.href;
      if (item.subitems) walk(item.subitems);
    }
  };
  walk(items);
  return current;
}

/** The label of the outline entry the reader is in, for grouping notes. */
export function outlineLabel(items: OutlineItem[], page: number): string | undefined {
  const href = currentOutlineHref(items, page);
  if (!href) return undefined;
  let label: string | undefined;
  const walk = (list: OutlineItem[]) => {
    for (const item of list) {
      if (item.href === href) label = item.label;
      if (item.subitems) walk(item.subitems);
    }
  };
  walk(items);
  return label;
}

const escapeHTML = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

/**
 * A text-layer string with every case-insensitive match of `query` wrapped
 * in <mark> — react-pdf's customTextRenderer takes HTML, so the text itself
 * is escaped.
 */
export function highlightMatches(text: string, query: string): string {
  const needle = query.trim().toLowerCase();
  if (!needle) return escapeHTML(text);
  const haystack = text.toLowerCase();
  let out = "";
  let from = 0;
  for (let at = haystack.indexOf(needle); at !== -1; at = haystack.indexOf(needle, from)) {
    out += `${escapeHTML(text.slice(from, at))}<mark>${escapeHTML(text.slice(at, at + needle.length))}</mark>`;
    from = at + needle.length;
  }
  return out + escapeHTML(text.slice(from));
}

// The subset of pdf.js's document API resolveOutline uses (kept structural
// so tests don't need a real PDF).
interface OutlineNode {
  title: string;
  dest: string | unknown[] | null;
  items?: OutlineNode[];
}
interface OutlineSource {
  getOutline(): Promise<OutlineNode[] | null>;
  getDestination(id: string): Promise<unknown[] | null>;
  getPageIndex(ref: unknown): Promise<number>;
}

/**
 * The PDF's bookmarks with each entry resolved to its page. Entries that
 * point nowhere (URLs, broken destinations) are kept only as parents of
 * entries that do. A PDF without bookmarks — or with unreadable ones — has
 * an empty outline.
 */
export async function resolveOutline(doc: OutlineSource): Promise<OutlineItem[]> {
  const pageOf = async (dest: OutlineNode["dest"]): Promise<number | null> => {
    const explicit = typeof dest === "string" ? await doc.getDestination(dest) : dest;
    const target = Array.isArray(explicit) ? explicit[0] : null;
    if (typeof target === "number") return target + 1;
    if (target && typeof target === "object") return (await doc.getPageIndex(target)) + 1;
    return null;
  };
  const resolve = async (node: OutlineNode): Promise<OutlineItem | null> => {
    const page = await pageOf(node.dest).catch(() => null);
    const subitems = (await Promise.all((node.items ?? []).map(resolve))).filter(
      (i): i is OutlineItem => i !== null,
    );
    const href = page !== null ? String(page) : subitems[0]?.href;
    if (!href) return null;
    return { label: node.title, href, ...(subitems.length > 0 ? { subitems } : {}) };
  };
  try {
    const outline = await doc.getOutline();
    if (!outline) return [];
    return (await Promise.all(outline.map(resolve))).filter((i): i is OutlineItem => i !== null);
  } catch {
    return [];
  }
}
