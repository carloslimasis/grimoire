import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import type { BookWithProgress } from "../types";
import BookCard from "./BookCard";

vi.mock("../lib/pdfThumbnail", () => ({
  getOrGenerateThumbnail: vi.fn().mockResolvedValue(null),
}));

function book(overrides: Partial<BookWithProgress> = {}): BookWithProgress {
  return {
    id: "manning/the-curious-reader.epub",
    title: "The Curious Reader",
    platform: "manning",
    format: "epub",
    size_bytes: 2048,
    mod_time: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

function renderCard(props: Parameters<typeof BookCard>[0]) {
  return render(
    <MemoryRouter>
      <BookCard {...props} />
    </MemoryRouter>,
  );
}

describe("BookCard", () => {
  it("shows the real EPUB cover image by default", () => {
    const { container } = renderCard({ book: book() });
    const img = container.querySelector("img");
    expect(img).not.toBeNull();
    expect(img).toHaveAttribute("src", "/api/books/cover/manning/the-curious-reader.epub");
  });

  it("falls back to the gradient placeholder when the cover image fails to load", () => {
    const { container } = renderCard({ book: book() });
    const img = container.querySelector("img") as HTMLImageElement;

    fireEvent.error(img);

    expect(container.querySelector("img")).toBeNull();
    // The title now appears twice: once as the gradient placeholder's
    // overlay text, once in the card's footer metadata — both are always
    // rendered regardless of cover state.
    expect(screen.getAllByText("The Curious Reader")).toHaveLength(2);
  });

  it("never shows a cover image for a PDF before a thumbnail is ready", () => {
    const { container } = renderCard({ book: book({ format: "pdf" }) });
    expect(container.querySelector("img")).toBeNull();
  });

  it("shows the platform label and format", () => {
    renderCard({ book: book() });
    expect(screen.getByText("Manning")).toBeInTheDocument();
    expect(screen.getByText("epub")).toBeInTheDocument();
  });

  it("falls back to the raw platform slug when it has no friendly label", () => {
    renderCard({ book: book({ platform: "some-new-store" }) });
    expect(screen.getByText("some-new-store")).toBeInTheDocument();
  });

  it("shows a 'Continue reading' badge when asked", () => {
    renderCard({ book: book(), badge: "continue" });
    expect(screen.getByText("Continue reading")).toBeInTheDocument();
  });

  it("shows an 'Opened ...' badge with the relative time when asked", () => {
    renderCard({
      book: book({ progress: { format: "epub", opened_at: new Date().toISOString() } }),
      badge: "opened",
    });
    expect(screen.getByText(/^Opened /)).toBeInTheDocument();
  });

  it("links to the reader page for the book", () => {
    renderCard({ book: book() });
    expect(screen.getByRole("link")).toHaveAttribute(
      "href",
      "/read/epub/manning/the-curious-reader.epub",
    );
  });
});
