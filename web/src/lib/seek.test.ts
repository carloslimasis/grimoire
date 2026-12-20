import { describe, expect, it } from "vitest";
import { chapterAt, chapterMarks, chapterOfSection, pageAt } from "./seek";

const toc = [
  { label: "Cover", href: "cover.xhtml" },
  { label: " One ", href: "ch1.xhtml" },
  { label: "One, again", href: "ch1.xhtml#part" },
  { label: "Two", href: "ch2.xhtml" },
  { label: "Missing", href: "nope.xhtml" },
];
const sections: Record<string, number> = { "cover.xhtml": 0, "ch1.xhtml": 1, "ch2.xhtml": 3 };
const sectionOf = (href: string) => sections[href.split("#")[0] ?? ""];
const starts = [0, 0.1, 0.4, 0.6];

describe("chapterMarks", () => {
  it("places each top-level chapter at the start of its section", () => {
    expect(chapterMarks(toc, sectionOf, starts)).toEqual([
      { fraction: 0, index: 0, label: "Cover" },
      { fraction: 0.1, index: 1, label: "One" },
      { fraction: 0.6, index: 3, label: "Two" },
    ]);
  });

  it("is empty for a book without a table of contents", () => {
    expect(chapterMarks([], sectionOf, starts)).toEqual([]);
  });
});

describe("chapterAt / chapterOfSection", () => {
  const marks = chapterMarks(toc, sectionOf, starts);

  it.each([
    [0, "Cover"],
    [0.05, "Cover"],
    [0.1, "One"],
    [0.59, "One"],
    [0.9, "Two"],
  ])("%d is in %s", (fraction, label) => {
    expect(chapterAt(marks, fraction)).toBe(label);
  });

  it("names the chapter a section belongs to", () => {
    expect(chapterOfSection(marks, 2)).toBe("One");
    expect(chapterOfSection(marks, 3)).toBe("Two");
  });

  it("has no chapter before the first mark", () => {
    expect(chapterAt([{ fraction: 0.2, index: 2, label: "Late" }], 0.1)).toBeUndefined();
  });
});

describe("pageAt", () => {
  it.each([
    [0, 1],
    [0.1, 1],
    [0.11, 2],
    [0.3, 3],
    [0.95, 10],
    [1, 10],
  ])("%d of 10 pages is page %d", (fraction, page) => {
    expect(pageAt(fraction, 10)).toBe(page);
  });
});
