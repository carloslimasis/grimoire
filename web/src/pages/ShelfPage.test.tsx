import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { getSettings, listBooks, saveShelfView } from "../api/client";
import type { BookWithProgress } from "../types";
import ShelfPage from "./ShelfPage";

vi.mock("../api/client", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api/client")>()),
  listBooks: vi.fn(),
  getSettings: vi.fn().mockRejectedValue(new Error("no settings in this test")),
  saveShelfView: vi.fn().mockResolvedValue(undefined),
  rescanLibrary: vi.fn().mockResolvedValue({ books: 0 }),
}));
vi.mock("../lib/pdfThumbnail", () => ({
  getOrGenerateThumbnail: vi.fn().mockResolvedValue(null),
}));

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

async function renderShelf(files: BookWithProgress[]) {
  vi.mocked(listBooks).mockResolvedValue(files);
  render(
    <MemoryRouter>
      <ShelfPage theme="light" onToggleTheme={() => {}} />
    </MemoryRouter>,
  );
}

function allBooks() {
  return screen.getByRole("region", { name: "All books" });
}

describe("ShelfPage", () => {
  beforeEach(() => vi.clearAllMocks());

  it("explains how to get books when the library is empty", async () => {
    await renderShelf([]);
    expect(await screen.findByRole("heading", { name: "Your Shelf is empty" })).toBeInTheDocument();
    expect(screen.getByText("grimoire sync")).toBeInTheDocument();
  });

  it("shows one entry per Book and a Continue reading row", async () => {
    await renderShelf([
      file("manning/Go.epub", {
        authors: ["Ana"],
        progress: {
          format: "epub",
          location: "cfi",
          fraction: 0.5,
          updated_at: "2026-02-01T00:00:00Z",
        },
      }),
      file("manning/Go.pdf"),
      file("leanpub/Rust.pdf"),
    ]);
    await screen.findByRole("heading", { name: "All books" });
    expect(within(allBooks()).getAllByRole("article")).toHaveLength(2);
    const reading = screen.getByRole("region", { name: "Continue reading" });
    expect(within(reading).getByRole("progressbar")).toHaveAttribute("aria-valuenow", "50");
  });

  it("leads with the Book read last: its chapter, the time left, and the way back", async () => {
    const read = (at: string, extra = {}) => ({
      progress: {
        format: "epub" as const,
        location: "cfi",
        fraction: 0.4,
        updated_at: at,
        ...extra,
      },
    });
    await renderShelf([
      file("manning/Go.epub", read("2026-02-01T00:00:00Z")),
      file(
        "manning/Rust.epub",
        read("2026-02-02T00:00:00Z", { chapter: "Queues", chapter_minutes_left: 3 }),
      ),
    ]);
    const reading = await screen.findByRole("region", { name: "Continue reading" });
    const [first, second] = within(reading).getAllByRole("article");
    expect(within(first).getByText("Chapter: Queues")).toBeInTheDocument();
    expect(within(first).getByText("3 min left in chapter")).toBeInTheDocument();
    expect(within(first).getByRole("link", { name: "Continue Rust" })).toHaveAttribute(
      "href",
      "/read/epub/manning/Rust.epub",
    );
    expect(second).toHaveTextContent("Go");
  });

  it("leaves out what the book didn't say about the position", async () => {
    await renderShelf([
      file("manning/Go.epub", {
        progress: { format: "epub", location: "cfi", updated_at: "2026-02-01T00:00:00Z" },
      }),
    ]);
    const reading = await screen.findByRole("region", { name: "Continue reading" });
    expect(within(reading).queryByText(/Chapter|left in/)).toBeNull();
    expect(within(reading).queryByRole("progressbar")).toBeNull();
    expect(within(reading).getByRole("link", { name: "Continue Go" })).toBeInTheDocument();
  });

  it("searches without regard to accents", async () => {
    await renderShelf([
      file("casa-do-codigo/Algoritmos.epub", { title: "Algoritmos em Ação" }),
      file("manning/Go.epub"),
    ]);
    await screen.findByRole("heading", { name: "All books" });
    fireEvent.change(screen.getByRole("searchbox", { name: "Search your library" }), {
      target: { value: "acao" },
    });
    const cards = within(allBooks()).getAllByRole("article");
    expect(cards).toHaveLength(1);
    expect(cards[0]).toHaveTextContent("Algoritmos em Ação");
  });

  it("groups by platform on request", async () => {
    await renderShelf([file("manning/Go.epub"), file("leanpub/Rust.pdf")]);
    await screen.findByRole("heading", { name: "All books" });
    fireEvent.click(screen.getByRole("button", { name: "Filter" }));
    fireEvent.click(screen.getByRole("radio", { name: "By platform" }));
    expect(within(allBooks()).getByRole("list", { name: "Manning" })).toBeInTheDocument();
    expect(within(allBooks()).getByRole("list", { name: "Leanpub" })).toBeInTheDocument();
    expect(saveShelfView).toHaveBeenCalledWith({ sort: "recent", group: "platform" });
  });

  it("shows the empty Shelf over its painting", async () => {
    await renderShelf([]);
    const heading = await screen.findByRole("heading", { name: "Your Shelf is empty" });
    const img = heading.closest("section")?.querySelector("img");
    expect(img).toHaveAttribute("src", "/art/empty-shelves-1344.webp");
    expect(img).toHaveAttribute("alt", "");
  });

  it("opens and closes the About window from the footer", async () => {
    await renderShelf([file("manning/Go.epub")]);
    fireEvent.click(await screen.findByRole("button", { name: "About Grimoire Reader" }));
    const dialog = screen.getByRole("dialog", { name: "Grimoire Reader" });
    expect(within(dialog).getByText(/Nano Banana/)).toBeInTheDocument();
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("opens with the remembered sort and grouping", async () => {
    vi.mocked(getSettings).mockResolvedValueOnce({
      typography: {} as never,
      shelf: { sort: "title", group: "platform" },
    });
    await renderShelf([file("manning/Go.epub"), file("leanpub/Rust.pdf")]);
    await screen.findByRole("heading", { name: "All books" });
    expect(screen.getByRole("combobox", { name: "Sort by" })).toHaveValue("title");
    // Filters are never remembered.
    expect(screen.getByRole("radio", { name: "All" })).toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: "Filter" }));
    expect(screen.getByRole("radio", { name: "By platform" })).toBeChecked();
  });
});
