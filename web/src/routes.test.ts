import { describe, expect, it } from "vitest";
import { readerPath } from "./routes";
import type { BookWithProgress } from "./types";

function book(overrides: Partial<BookWithProgress> = {}): BookWithProgress {
  return {
    id: "manning/some-book.epub",
    book_key: "manning/some-book",
    title: "Some Book",
    platform: "manning",
    format: "epub",
    size_bytes: 1024,
    mod_time: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

describe("readerPath", () => {
  it("builds a /read/{format}/{platform}/{filename} path", () => {
    expect(readerPath(book())).toBe("/read/epub/manning/some-book.epub");
  });

  it("percent-encodes a filename containing special characters", () => {
    const path = readerPath(book({ id: "manning/a book (vol 2)#1.pdf", format: "pdf" }));
    expect(path).toBe("/read/pdf/manning/a%20book%20(vol%202)%231.pdf");
  });

  it("reconstructs the filename by stripping only the platform prefix", () => {
    // Confirms the filename itself may contain "/"-adjacent-looking content
    // without being mistaken for the platform segment.
    const b = book({ id: "casa-do-codigo/title-with-dashes.epub", platform: "casa-do-codigo" });
    expect(readerPath(b)).toBe("/read/epub/casa-do-codigo/title-with-dashes.epub");
  });
});
