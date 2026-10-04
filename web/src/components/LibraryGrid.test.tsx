import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import type { BookWithProgress } from "../types";
import LibraryGrid from "./LibraryGrid";

vi.mock("../lib/pdfThumbnail", () => ({
  getOrGenerateThumbnail: vi.fn().mockResolvedValue(null),
}));

function book(id: string, title: string): BookWithProgress {
  return {
    id,
    title,
    platform: "manning",
    format: "epub",
    size_bytes: 1,
    mod_time: "2026-01-01T00:00:00Z",
  };
}

function renderGrid(books: BookWithProgress[]) {
  return render(
    <MemoryRouter>
      <LibraryGrid books={books} />
    </MemoryRouter>,
  );
}

describe("LibraryGrid", () => {
  it("shows an empty-state message when there are no books", () => {
    renderGrid([]);
    expect(screen.getByText("No books match your search/filter.")).toBeInTheDocument();
  });

  it("renders one card per book", () => {
    renderGrid([
      book("manning/a.epub", "Book A"),
      book("manning/b.epub", "Book B"),
      book("manning/c.epub", "Book C"),
    ]);

    expect(screen.getAllByRole("link")).toHaveLength(3);
    expect(screen.getByText("Book A")).toBeInTheDocument();
    expect(screen.getByText("Book B")).toBeInTheDocument();
    expect(screen.getByText("Book C")).toBeInTheDocument();
  });
});
