import { describe, expect, it } from "vitest";
import type { Annotation } from "../types";
import { bookmarkAt, compareLocations, newAnnotation, sortAnnotations } from "./annotations";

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
