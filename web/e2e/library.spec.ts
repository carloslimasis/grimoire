import { expect, type Page, test } from "@playwright/test";
import { EPUB_AUTHOR, EPUB_ID, EPUB_TITLE, PDF_ID, PDF_TITLE } from "./build-fixtures";
import { collectCspViolations, expectBookText, gotoShelf, resetFinished } from "./helpers";

function allBooks(page: Page) {
  return page.getByRole("region", { name: "All books" });
}

// The cover-and-title link of a Book (its format links read "Open … as …").
function bookLink(page: Page, title: string) {
  return allBooks(page).getByRole("link", { name: new RegExp(`^${title}`) });
}

test.describe("Shelf", () => {
  test.beforeEach(async ({ request }) => {
    // Every test shares one server; start each from the same EPUB position.
    await request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/2!/4/2/1:0)", fraction: 0 },
    });
    await resetFinished(request, EPUB_ID, PDF_ID);
    await request.put("/api/settings/shelf", { data: { sort: "recent", group: "none" } });
  });

  // Other specs open books from the Shelf; leave it as they expect it.
  test.afterAll(async ({ request }) => {
    await request.put("/api/settings/shelf", { data: { sort: "recent", group: "none" } });
  });

  test("the Shelf remembers its sort and grouping, not its filters", async ({ page }) => {
    await gotoShelf(page);
    await page.getByRole("combobox", { name: "Sort by" }).selectOption("title");
    await page.getByRole("button", { name: "Filter" }).click();
    await page.getByText("By platform").click();
    await page.getByRole("radiogroup", { name: "Show" }).getByText("Finished").click();

    await expect
      .poll(async () => (await (await page.request.get("/api/settings")).json()).shelf)
      .toEqual({ sort: "title", group: "platform" });
    await page.reload();
    await expect(page.getByRole("heading", { name: "All books" })).toBeVisible();
    await expect(page.getByRole("combobox", { name: "Sort by" })).toHaveValue("title");
    await expect(allBooks(page).getByRole("list", { name: "Manning" })).toBeVisible();
    await expect(page.getByRole("radio", { name: "All" })).toBeChecked();
  });

  test("lists every Book, with the author the book declares", async ({ page }) => {
    await gotoShelf(page);
    await expect(bookLink(page, EPUB_TITLE)).toBeVisible();
    await expect(bookLink(page, EPUB_TITLE)).toContainText(EPUB_AUTHOR);
    await expect(bookLink(page, PDF_TITLE)).toBeVisible();
    await expect(
      allBooks(page).getByRole("link", { name: `Open ${PDF_TITLE} as PDF` }),
    ).toBeVisible();
  });

  test("search matches authors as well as titles", async ({ page }) => {
    await gotoShelf(page);
    await page.getByRole("searchbox", { name: "Search your library" }).fill("quill");

    await expect(bookLink(page, EPUB_TITLE)).toBeVisible();
    await expect(bookLink(page, PDF_TITLE)).not.toBeVisible();
  });

  test("search with no matches says so", async ({ page }) => {
    await gotoShelf(page);
    await page.getByRole("searchbox", { name: "Search your library" }).fill("no such book");

    await expect(page.getByText("No books match your search/filter.")).toBeVisible();
  });

  test("the platform filter narrows the grid", async ({ page }) => {
    await gotoShelf(page);
    const platform = page.getByRole("combobox", { name: "Platform" });
    await platform.selectOption("leanpub");

    await expect(bookLink(page, PDF_TITLE)).toBeVisible();
    await expect(bookLink(page, EPUB_TITLE)).not.toBeVisible();

    await platform.selectOption("");
    await expect(bookLink(page, EPUB_TITLE)).toBeVisible();
  });

  test("the format filter narrows the grid", async ({ page }) => {
    await gotoShelf(page);
    await page.getByRole("button", { name: "Filter" }).click();
    await page.getByRole("group", { name: "Filter" }).getByText("PDF").click();

    await expect(bookLink(page, PDF_TITLE)).toBeVisible();
    await expect(bookLink(page, EPUB_TITLE)).not.toBeVisible();
  });

  test("grouping by platform splits the grid", async ({ page }) => {
    await gotoShelf(page);
    await page.getByRole("button", { name: "Filter" }).click();
    await page.getByText("By platform").click();

    await expect(
      allBooks(page)
        .getByRole("list", { name: "Manning" })
        .getByRole("link", {
          name: new RegExp(`^${EPUB_TITLE}`),
        }),
    ).toBeVisible();
    await expect(
      allBooks(page)
        .getByRole("list", { name: "Leanpub" })
        .getByRole("link", {
          name: new RegExp(`^${PDF_TITLE}`),
        }),
    ).toBeVisible();
  });

  test("a book read part-way shows under 'Continue reading' with its progress", async ({
    page,
  }) => {
    await page.request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/4!/4/2/1:0)", fraction: 0.37 },
    });
    await gotoShelf(page);

    const row = page.getByRole("region", { name: "Continue reading" });
    await expect(row.getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })).toBeVisible();
    // Scoped to this book: other specs leave the PDF part-read on the shared server.
    await expect(row.getByRole("progressbar", { name: `${EPUB_TITLE} progress` })).toHaveAttribute(
      "aria-valuenow",
      "37",
    );
  });

  test("reading leaves the chapter on the Shelf, and Continue goes back to it", async ({
    page,
  }) => {
    await gotoShelf(page);
    await bookLink(page, EPUB_TITLE).click();
    await expectBookText(page, "hidden passage");
    await page.keyboard.press("t");
    await page
      .getByRole("navigation", { name: "Table of contents" })
      .getByRole("button", { name: "Chapter Two" })
      .click();
    // The footer names the chapter once the reader has really moved there.
    await expect(page.locator("footer").getByText("Chapter Two")).toBeVisible();
    await page.getByRole("button", { name: "Shelf", exact: true }).click();

    const reading = page.getByRole("region", { name: "Continue reading" });
    await expect(reading.getByText("Chapter: Chapter Two")).toBeVisible();
    await expect(reading.getByText(/left in chapter/)).toBeVisible();
    await reading.getByRole("link", { name: `Continue ${EPUB_TITLE}` }).click();
    await expectBookText(page, "Step 1");
  });

  test("a card's formats and menu appear for the keyboard as for the pointer", async ({ page }) => {
    await gotoShelf(page);
    const format = allBooks(page).getByRole("link", { name: `Open ${PDF_TITLE} as PDF` });
    const strip = format.locator("xpath=ancestor::ul[1]/..");
    await expect(strip).toHaveCSS("opacity", "0");
    await format.focus();
    await expect(strip).toHaveCSS("opacity", "1");
  });

  test("renders covers and fonts under the Content-Security-Policy", async ({ page }) => {
    const violations = collectCspViolations(page);
    await gotoShelf(page);
    await expect(bookLink(page, PDF_TITLE)).toBeVisible();
    // The PDF thumbnail is rendered client-side with pdf.js (ADR-0003).
    await page.waitForLoadState("networkidle");
    expect(violations).toEqual([]);
  });
});
