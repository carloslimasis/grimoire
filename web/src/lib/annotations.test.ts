import { describe, expect, it } from "vitest";
import ptBR from "../i18n/pt-BR";
import type { Annotation } from "../types";
import {
  annotationsToMarkdown,
  bookmarkAt,
  compareLocations,
  newAnnotation,
  sortAnnotations,
} from "./annotations";

const at = "2026-12-19T10:00:00Z";
const a = (fields: Partial<Annotation> & Pick<Annotation, "kind" | "location">): Annotation => ({
  id: fields.location,
  created_at: at,
  updated_at: at,
  ...fields,
});

describe("newAnnotation", () => {
  it("gets an id and second-precision timestamps", () => {
    const n = newAnnotation(
      { kind: "bookmark", location: "3" },
      new Date("2026-12-19T10:00:00.123Z"),
    );
    expect(n.id).toMatch(/^[0-9a-f-]{36}$/);
    expect(n.created_at).toBe("2026-12-19T10:00:00Z");
    expect(n.updated_at).toBe(n.created_at);
  });
});

describe("ordering", () => {
  it("orders PDF pages numerically and CFIs by position", () => {
    expect(compareLocations("9", "10")).toBeLessThan(0);
    expect(compareLocations("epubcfi(/6/4!/4/2/1:0)", "epubcfi(/6/10!/4/2/1:0)")).toBeLessThan(0);
    expect(compareLocations("epubcfi(/6/4!/4/8/1:0)", "epubcfi(/6/4!/4/2/1:0)")).toBeGreaterThan(0);
  });

  it("sorts a mixed list into reading order", () => {
    const list = [
      a({ kind: "bookmark", location: "epubcfi(/6/10!/4/2/1:0)" }),
      a({ kind: "highlight", location: "epubcfi(/6/4!/4/2,/1:0,/1:5)" }),
    ];
    expect(sortAnnotations(list).map((x) => x.kind)).toEqual(["highlight", "bookmark"]);
  });
});

describe("bookmarkAt", () => {
  const list = [
    a({ kind: "bookmark", location: "epubcfi(/6/4!/4/8/1:0)" }),
    a({ kind: "bookmark", location: "7" }),
    a({ kind: "highlight", location: "epubcfi(/6/4!/4/2,/1:0,/1:5)" }),
  ];

  it("finds a bookmark inside the visible EPUB range", () => {
    expect(bookmarkAt(list, "epubcfi(/6/4!/4,/2/1:0,/10/1:0)")?.location).toBe(
      "epubcfi(/6/4!/4/8/1:0)",
    );
  });
  it("is undefined when none is visible, and ignores highlights", () => {
    expect(bookmarkAt(list, "epubcfi(/6/4!/4,/12/1:0,/20/1:0)")).toBeUndefined();
    expect(bookmarkAt(list, "epubcfi(/6/4!/4,/2/1:0,/2/1:9)")).toBeUndefined();
  });
  it("matches PDF bookmarks by page", () => {
    expect(bookmarkAt(list, "7")?.location).toBe("7");
    expect(bookmarkAt(list, "8")).toBeUndefined();
  });
});

describe("annotationsToMarkdown", () => {
  it("groups by chapter in reading order, quoting highlights", () => {
    const md = annotationsToMarkdown({ title: "The Hidden Passage", authors: ["Ada Quill"] }, [
      a({
        kind: "bookmark",
        location: "epubcfi(/6/6!/4/2/1:0)",
        chapter: "Two",
        text: "The cellar",
      }),
      a({
        kind: "highlight",
        location: "epubcfi(/6/4!/4/2,/1:0,/1:5)",
        chapter: "One",
        text: "a hidden\\npassage",
        note: "Mira finds it",
        color: "yellow",
      }),
      a({
        kind: "highlight",
        location: "epubcfi(/6/4!/4/4,/1:0,/1:5)",
        chapter: "One",
        text: "dust",
        color: "blue",
      }),
    ]);
    expect(md).toBe(
      [
        "# The Hidden Passage",
        "*Ada Quill*",
        "## One",
        "> a hidden\\npassage",
        "Mira finds it",
        "> dust",
        "## Two",
        "- 🔖 The cellar",
      ].join("\n\n") + "\n",
    );
  });

  it("splits multi-line highlights into one quote line each, and names PDF pages", () => {
    const md = annotationsToMarkdown({ title: "Ledger" }, [
      a({ kind: "highlight", location: "2", text: "line one\nline two", color: "pink" }),
      a({ kind: "bookmark", location: "5", note: "come back" }),
    ]);
    expect(md).toContain("> line one\n> line two");
    expect(md).toContain("- 🔖 page 5 — come back");
  });

  it("writes its own words in the Interface Language, never the reader's text", () => {
    const md = annotationsToMarkdown(
      { title: "Ledger" },
      [
        a({ kind: "bookmark", location: "5", note: "come back" }),
        a({ kind: "bookmark", location: "epubcfi(/6/4!/4/2/1:0)" }),
      ],
      ptBR.annotations,
    );
    expect(md).toContain("- 🔖 página 5 — come back");
    expect(md).toContain("- 🔖 marcador");
  });
});
