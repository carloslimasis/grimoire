import { describe, expect, it } from "vitest";
import {
  currentOutlineHref,
  DEFAULT_PDF_VIEW,
  highlightMatches,
  type OutlineItem,
  outlineLabel,
  resolveOutline,
  scaleFor,
  stepZoom,
} from "./pdfView";

const page = { width: 400, height: 500 };
const area = { width: 848, height: 548 };

describe("scaleFor", () => {
  it("fits the width, minus padding", () => {
    expect(scaleFor(DEFAULT_PDF_VIEW, page, area)).toBe(2);
  });
  it("fits the whole page: the smaller of width and height", () => {
    expect(scaleFor({ ...DEFAULT_PDF_VIEW, fit: "page" }, page, area)).toBe(1);
  });
  it("uses the custom scale as-is", () => {
    expect(scaleFor({ fit: "custom", scale: 1.5, layout: "paged" }, page, area)).toBe(1.5);
  });
});

describe("stepZoom", () => {
  it("moves to the next stop from anywhere", () => {
    expect(stepZoom(1, 1)).toBe(1.25);
    expect(stepZoom(1.1, 1)).toBe(1.25);
    expect(stepZoom(1.1, -1)).toBe(1);
    expect(stepZoom(1, -1)).toBe(0.8);
  });
  it("stops at the ends", () => {
    expect(stepZoom(5, 1)).toBe(5);
    expect(stepZoom(0.25, -1)).toBe(0.25);
  });
});

describe("currentOutlineHref", () => {
  const outline: OutlineItem[] = [
    { label: "One", href: "1", subitems: [{ label: "1.1", href: "3" }] },
    { label: "Two", href: "10" },
  ];
  it("picks the deepest entry at or before the page", () => {
    expect(currentOutlineHref(outline, 1)).toBe("1");
    expect(currentOutlineHref(outline, 5)).toBe("3");
    expect(currentOutlineHref(outline, 12)).toBe("10");
  });
  it("names the entry for grouping notes", () => {
    expect(outlineLabel(outline, 5)).toBe("1.1");
    expect(outlineLabel(outline, 12)).toBe("Two");
    expect(outlineLabel([], 1)).toBeUndefined();
  });

  it("is undefined before the first entry", () => {
    expect(currentOutlineHref([{ label: "Late", href: "4" }], 2)).toBeUndefined();
  });
});

describe("highlightMatches", () => {
  it("marks every case-insensitive match", () => {
    expect(highlightMatches("The Ledger and the ledger", "ledger")).toBe(
      "The <mark>Ledger</mark> and the <mark>ledger</mark>",
    );
  });
  it("escapes the text so a book can't inject markup", () => {
    expect(highlightMatches("<b>a</b> & a", "a")).toBe(
      "&#60;b&#62;<mark>a</mark>&#60;/b&#62; &#38; <mark>a</mark>",
    );
  });
  it("leaves text alone for an empty query", () => {
    expect(highlightMatches("x < y", " ")).toBe("x &#60; y");
  });
});

describe("resolveOutline", () => {
  const ref = { num: 7, gen: 0 };
  const doc = {
    getOutline: async () => [
      { title: "Named", dest: "chap1", items: [{ title: "By ref", dest: [ref, { name: "XYZ" }] }] },
      { title: "By index", dest: [4, { name: "Fit" }] },
      { title: "Web link", dest: null },
      { title: "Group", dest: null, items: [{ title: "Inside", dest: [9] }] },
    ],
    getDestination: async (id: string) => (id === "chap1" ? [0, { name: "XYZ" }] : null),
    getPageIndex: async (r: unknown) => (r === ref ? 2 : 0),
  };

  it("resolves named, referenced and indexed destinations to 1-based pages", async () => {
    expect(await resolveOutline(doc)).toEqual([
      { label: "Named", href: "1", subitems: [{ label: "By ref", href: "3" }] },
      { label: "By index", href: "5" },
      { label: "Group", href: "10", subitems: [{ label: "Inside", href: "10" }] },
    ]);
  });

  it("is empty for a PDF without bookmarks, or with unreadable ones", async () => {
    expect(await resolveOutline({ ...doc, getOutline: async () => null })).toEqual([]);
    expect(
      await resolveOutline({ ...doc, getOutline: () => Promise.reject(new Error("bad")) }),
    ).toEqual([]);
  });
});
