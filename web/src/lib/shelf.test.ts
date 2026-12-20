import { describe, expect, it } from "vitest";
import type { BookWithProgress } from "../types";
import {
  continueReading,
  foldText,
  groupBooks,
  matchesQuery,
  matchesStatus,
  type ShelfBook,
  sortBooks,
} from "./shelf";

function file(id: string, extra: Partial<BookWithProgress> = {}): BookWithProgress {
  const [platform, name] = id.split("/");
  const dot = name.lastIndexOf(".");
  return {
    id,
    book_key: `${platform}/${name.slice(0, dot)}`,
    title: name.slice(0, dot).replaceAll("_", " "),
    platform,
    format: name.slice(dot + 1) as BookWithProgress["format"],
    size_bytes: 1,
    mod_time: "2026-01-01T00:00:00Z",
    ...extra,
  };
}

function one(files: BookWithProgress[]): ShelfBook {
  const books = groupBooks(files);
  expect(books).toHaveLength(1);
  return books[0];
}

describe("groupBooks", () => {
  it("groups a title's formats into one Book, named by the format with metadata", () => {
    const book = one([
      file("manning/Go_in_Action.pdf"),
      file("manning/Go_in_Action.epub", {
        title: "Go in Action, 2nd Edition",
        authors: ["Ana Souza"],
        publisher: "Manning",
      }),
    ]);
    expect(book.title).toBe("Go in Action, 2nd Edition");
    expect(book.authors).toEqual(["Ana Souza"]);
    expect(book.publisher).toBe("Manning");
    expect(book.files.map((f) => f.format)).toEqual(["epub", "pdf"]);
  });

  it("keeps different titles, and the same filename on different platforms, apart", () => {
    const books = groupBooks([
      file("manning/A.epub"),
      file("manning/B.epub"),
      file("leanpub/A.epub"),
    ]);
    expect(books).toHaveLength(3);
  });

  it("opens the preferred format when nothing has been read", () => {
    const book = one([file("pragprog/X.pdf"), file("pragprog/X.mobi"), file("pragprog/X.epub")]);
    expect(book.primary.format).toBe("epub");
    expect(book.lastRead).toBeUndefined();
  });

  it("opens and reports progress for the file read most recently", () => {
    const book = one([
      file("manning/X.epub", {
        progress: {
          format: "epub",
          location: "cfi",
          fraction: 0.1,
          updated_at: "2026-03-01T00:00:00Z",
        },
      }),
      file("manning/X.pdf", {
        progress: {
          format: "pdf",
          location: "40",
          fraction: 0.4,
          updated_at: "2026-03-05T00:00:00Z",
        },
      }),
    ]);
    expect(book.primary.format).toBe("pdf");
    expect(book.fraction).toBe(0.4);
    expect(book.lastActivity).toBe("2026-03-05T00:00:00Z");
  });

  it("counts opening a file as activity too", () => {
    const book = one([
      file("manning/X.epub", {
        progress: { format: "epub", location: "cfi", updated_at: "2026-03-01T00:00:00Z" },
      }),
      file("manning/X.pdf", { progress: { format: "pdf", opened_at: "2026-03-02T00:00:00Z" } }),
    ]);
    expect(book.primary.format).toBe("pdf");
  });

  it("uses the newest file as the added date", () => {
    const book = one([
      file("manning/X.epub", { mod_time: "2026-01-01T00:00:00Z" }),
      file("manning/X.pdf", { mod_time: "2026-02-01T00:00:00Z" }),
    ]);
    expect(book.addedAt).toBe("2026-02-01T00:00:00Z");
  });
});

describe("continueReading", () => {
  it("lists books with a saved position, most recent first, leaving out Finished ones", () => {
    const books = groupBooks([
      file("manning/Old.epub", {
        progress: {
          format: "epub",
          location: "a",
          fraction: 0.3,
          updated_at: "2026-01-01T00:00:00Z",
        },
      }),
      file("manning/New.epub", {
        progress: {
          format: "epub",
          location: "b",
          fraction: 0.6,
          updated_at: "2026-02-01T00:00:00Z",
        },
      }),
      file("manning/Done.epub", {
        finished: "2026-03-02T00:00:00Z",
        progress: {
          format: "epub",
          location: "c",
          fraction: 0.4,
          updated_at: "2026-03-01T00:00:00Z",
        },
      }),
      file("manning/Opened.epub", {
        progress: { format: "epub", opened_at: "2026-04-01T00:00:00Z" },
      }),
      file("manning/Never.epub"),
    ]);
    expect(continueReading(books).map((b) => b.title)).toEqual(["New", "Old"]);
  });

  it("keeps a Book read to the end but never marked Finished", () => {
    const books = groupBooks([
      file("manning/End.epub", {
        progress: {
          format: "epub",
          location: "z",
          fraction: 1,
          updated_at: "2026-01-01T00:00:00Z",
        },
      }),
    ]);
    expect(continueReading(books)).toHaveLength(1);
  });
});

describe("Finished", () => {
  it("belongs to the Book: one file marked finishes the whole Book", () => {
    const book = one([
      file("manning/Go.epub", { finished: "2026-05-01T00:00:00Z" }),
      file("manning/Go.pdf"),
    ]);
    expect(book.finished).toBe("2026-05-01T00:00:00Z");
  });

  it.each([
    ["all", true, true],
    ["unread", false, true],
    ["finished", true, false],
  ] as const)("the %s filter: finished %s, unread %s", (status, finished, unread) => {
    expect(
      matchesStatus(one([file("a/Done.epub", { finished: "2026-01-01T00:00:00Z" })]), status),
    ).toBe(finished);
    expect(matchesStatus(one([file("a/Open.epub")]), status)).toBe(unread);
  });
});

describe("search", () => {
  const [book] = groupBooks([
    file("casa-do-codigo/Algoritmos.epub", {
      title: "Algoritmos em Ação",
      authors: ["João Gonçalves"],
      publisher: "Casa do Código",
    }),
  ]);

  it("folds accents and case", () => {
    expect(foldText("Ação Ç É")).toBe("acao c e");
  });

  it.each([
    ["acao", true],
    ["ALGORITMOS joao", true],
    ["goncalves", true],
    ["codigo", true],
    ["  ", true],
    ["python", false],
    ["algoritmos python", false],
  ])("%j matches: %s", (query, expected) => {
    expect(matchesQuery(book, query)).toBe(expected);
  });
});

describe("sortBooks", () => {
  const books = groupBooks([
    file("manning/Book_10.epub", { authors: ["Zed"], mod_time: "2026-01-03T00:00:00Z" }),
    file("manning/Book_9.epub", { mod_time: "2026-01-01T00:00:00Z" }),
    file("manning/apple.epub", {
      authors: ["Amy"],
      mod_time: "2026-01-02T00:00:00Z",
      progress: { format: "epub", opened_at: "2026-05-01T00:00:00Z" },
    }),
  ]);
  const titles = (by: Parameters<typeof sortBooks>[1]) => sortBooks(books, by).map((b) => b.title);

  it("by title: case-insensitive with natural number order", () => {
    expect(titles("title")).toEqual(["apple", "Book 9", "Book 10"]);
  });

  it("by author: books without one last", () => {
    expect(titles("author")).toEqual(["apple", "Book 10", "Book 9"]);
  });

  it("by recently added", () => {
    expect(titles("added")).toEqual(["Book 10", "apple", "Book 9"]);
  });

  it("by recently read: activity first, then the rest by title", () => {
    expect(titles("recent")).toEqual(["apple", "Book 9", "Book 10"]);
  });
});
