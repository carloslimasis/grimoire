import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  coverURL,
  fileURL,
  getBook,
  getSettings,
  listBooks,
  markOpened,
  rescanLibrary,
  saveProgress,
  saveSettings,
} from "./client";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("api/client", () => {
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("listBooks requests /api/books", async () => {
    fetchMock.mockResolvedValue(jsonResponse([]));
    await listBooks();
    expect(fetchMock).toHaveBeenCalledWith("/api/books", undefined);
  });

  it("getBook encodes each ID segment separately so the '/' survives", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ id: "manning/a b.epub" }));
    await getBook("manning/a b.epub");
    expect(fetchMock).toHaveBeenCalledWith("/api/books/manning/a%20b.epub", undefined);
  });

  it("fileURL and coverURL build the expected static URLs", () => {
    expect(fileURL("manning/book.epub")).toBe("/api/books/file/manning/book.epub");
    expect(coverURL("manning/book.epub")).toBe("/api/books/cover/manning/book.epub");
  });

  it("saveProgress PUTs a JSON body with the location", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await saveProgress("manning/book.epub", "42");
    expect(fetchMock).toHaveBeenCalledWith("/api/books/progress/manning/book.epub", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ location: "42" }),
      keepalive: false,
    });
  });

  it("saveProgress can keep the request alive past page unload", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await saveProgress("manning/book.epub", "42", { keepalive: true });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/books/progress/manning/book.epub",
      expect.objectContaining({ keepalive: true }),
    );
  });

  it("saveProgress includes the fraction when given", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await saveProgress("manning/book.epub", "42", { fraction: 0.5 });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/books/progress/manning/book.epub",
      expect.objectContaining({ body: JSON.stringify({ location: "42", fraction: 0.5 }) }),
    );
  });

  it("saveProgress describes the place for the Shelf", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await saveProgress("manning/book.epub", "42", {
      fraction: 0.5,
      chapter: "One",
      minutesLeft: 3,
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/books/progress/manning/book.epub",
      expect.objectContaining({
        body: JSON.stringify({
          location: "42",
          fraction: 0.5,
          chapter: "One",
          chapter_minutes_left: 3,
        }),
      }),
    );
  });

  // Leaving a book saves its position and lists the books in one go.
  it.each([
    ["saved", 204],
    ["refused", 500],
  ])("listBooks waits for a position still being saved (%s)", async (_, status) => {
    let finishSave = (_: Response) => {};
    fetchMock.mockImplementation((path: string) =>
      path.includes("/progress/")
        ? new Promise<Response>((resolve) => {
            finishSave = resolve;
          })
        : Promise.resolve(jsonResponse([])),
    );

    saveProgress("manning/book.epub", "42").catch(() => {});
    const books = listBooks();
    await Promise.resolve();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    finishSave(new Response(null, { status }));
    await expect(books).resolves.toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("markOpened POSTs with no body", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await markOpened("manning/book.epub");
    expect(fetchMock).toHaveBeenCalledWith("/api/books/opened/manning/book.epub", {
      method: "POST",
    });
  });

  it("rescanLibrary POSTs to /api/rescan and returns the parsed body", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ books: 7 }));
    await expect(rescanLibrary()).resolves.toEqual({ books: 7 });
    expect(fetchMock).toHaveBeenCalledWith("/api/rescan", { method: "POST" });
  });

  it("getSettings GETs /api/settings and saveSettings PUTs the whole object", async () => {
    const settings = {
      typography: {
        font: "serif",
        font_size: 100,
        line_height: 1.7,
        margins: "normal",
        justify: false,
        flow: "paginated",
        spread: "auto",
        theme: "auto",
      },
    } as const;
    fetchMock.mockResolvedValue(jsonResponse(settings));
    await expect(getSettings()).resolves.toEqual(settings);
    expect(fetchMock).toHaveBeenCalledWith("/api/settings", undefined);

    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await saveSettings(settings);
    expect(fetchMock).toHaveBeenLastCalledWith("/api/settings", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(settings),
    });
  });

  it("throws a descriptive error when the response is not ok", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ error: "nope" }, 404));
    await expect(getBook("manning/missing.epub")).rejects.toThrow(
      "GET /api/books/manning/missing.epub failed: 404",
    );
  });

  it("returns undefined for a 204 No Content response instead of parsing JSON", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await expect(saveProgress("manning/book.epub", "1")).resolves.toBeUndefined();
  });
});
