import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { groupBooks } from "../lib/shelf";
import type { BookWithProgress } from "../types";
import ShelfCard from "./ShelfCard";

vi.mock("../lib/pdfThumbnail", () => ({
  getOrGenerateThumbnail: vi.fn().mockResolvedValue(null),
}));

function file(id: string, extra: Partial<BookWithProgress> = {}): BookWithProgress {
  const format = id.slice(id.lastIndexOf(".") + 1) as BookWithProgress["format"];
  return {
    id,
    book_key: id.slice(0, id.lastIndexOf(".")),
    title: "The Curious Reader",
    platform: "manning",
    format,
    size_bytes: 1,
    mod_time: "2026-01-01T00:00:00Z",
    ...extra,
  };
}

function renderCard(files: BookWithProgress[], showProgress = false, onToggleFinished = vi.fn()) {
  const [book] = groupBooks(files);
  return render(
    <MemoryRouter>
      <ShelfCard book={book} showProgress={showProgress} onToggleFinished={onToggleFinished} />
    </MemoryRouter>,
  );
}

describe("ShelfCard", () => {
  it("marks a Finished Book, and its menu offers to mark it unread", () => {
    const toggle = vi.fn();
    renderCard([file("manning/Curious.epub", { finished: "2026-05-01T00:00:00Z" })], false, toggle);
    expect(screen.getByText("Finished", { selector: "[aria-hidden]" })).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /^The Curious Reader\s*, Finished/ }),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "More for The Curious Reader" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Mark as unread" }));
    expect(toggle).toHaveBeenCalledOnce();
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("offers to mark an unread Book finished", () => {
    renderCard([file("manning/Curious.epub")]);
    fireEvent.click(screen.getByRole("button", { name: "More for The Curious Reader" }));
    expect(screen.getByRole("menuitem", { name: "Mark as finished" })).toBeInTheDocument();
  });

  it("opens the preferred format and links every format separately", () => {
    renderCard([
      file("manning/Curious.pdf"),
      file("manning/Curious.epub", { authors: ["Ana Souza", "Bo Li"] }),
    ]);
    expect(screen.getByRole("link", { name: /^The Curious Reader/ })).toHaveAttribute(
      "href",
      "/read/epub/manning/Curious.epub",
    );
    expect(screen.getByText("Ana Souza, Bo Li")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open The Curious Reader as PDF" })).toHaveAttribute(
      "href",
      "/read/pdf/manning/Curious.pdf",
    );
    expect(
      screen.getByRole("link", { name: "Open The Curious Reader as EPUB" }),
    ).toBeInTheDocument();
  });

  it("shows the declared cover, then the placeholder if it fails to load", () => {
    const { container } = renderCard([file("manning/Curious.epub")]);
    const img = container.querySelector("img");
    expect(img).toHaveAttribute("src", "/api/books/cover/manning/Curious.epub");
    fireEvent.error(img as HTMLImageElement);
    expect(container.querySelector("img")).toBeNull();
  });

  it("shows progress only when asked to", () => {
    const files = [
      file("manning/Curious.epub", {
        progress: {
          format: "epub",
          location: "cfi",
          fraction: 0.423,
          updated_at: "2026-02-01T00:00:00Z",
        },
      }),
    ];
    renderCard(files);
    expect(screen.queryByRole("progressbar")).toBeNull();
    renderCard(files, true);
    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "42");
    expect(screen.getByText("42%")).toBeInTheDocument();
  });
});
