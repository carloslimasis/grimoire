import { expect, type Page, test } from "@playwright/test";
import { EPUB_ID, EPUB_TITLE, PDF_ID, PDF_TITLE } from "./build-fixtures";
import { expectBookText, gotoShelf, resetReaderSettings } from "./helpers";

// Back/forward after a jump and the seekable progress bar (ROADMAP item 12).

async function open(page: Page, title: string) {
  await gotoShelf(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: new RegExp(`^${title}`) })
    .click();
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
}

test.describe("jumps", () => {
  test.beforeEach(async ({ request }) => {
    await request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/2!/4/2/1:0)" },
    });
    await request.put(`/api/books/progress/${PDF_ID}`, { data: { location: "1" } });
    await request.put(`/api/settings/pdf/${PDF_ID}`, {
      data: { fit: "width", scale: 1, layout: "paged" },
    });
    await resetReaderSettings(request);
  });

  test("EPUB: back returns to where the reader was before a contents jump", async ({ page }) => {
    await open(page, EPUB_TITLE);
    await expectBookText(page, "hidden passage");

    await page.keyboard.press("t");
    await page
      .getByRole("navigation", { name: "Table of contents" })
      .getByRole("button", { name: "Chapter Two" })
      .click();
    await expectBookText(page, "What Waited Below");

    const back = page.getByRole("button", { name: "Back to Chapter One" });
    await expect(back).toBeVisible();
    await back.click();
    await expectBookText(page, "hidden passage");

    // Forward again, by keyboard.
    await page.keyboard.press("Alt+ArrowRight");
    await expectBookText(page, "What Waited Below");
  });

  test("EPUB: clicking the progress bar moves through the book", async ({ page }) => {
    await open(page, EPUB_TITLE);
    await expectBookText(page, "hidden passage");

    const bar = page.getByRole("slider", { name: "Progress through the book" });
    const box = await bar.boundingBox();
    if (!box) throw new Error("the progress bar has no box");
    await page.mouse.click(box.x + box.width * 0.9, box.y + box.height / 2);
    await expectBookText(page, "What Waited Below");
    await expect(page.getByRole("button", { name: "Back to Chapter One" })).toBeVisible();
  });

  test("PDF: back returns to the page before an outline jump", async ({ page }) => {
    await open(page, PDF_TITLE);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });

    await page.getByRole("button", { name: "Table of contents" }).click();
    await page
      .getByRole("navigation", { name: "Table of contents" })
      .getByRole("button", { name: "Chapter Two" })
      .click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();

    await page.getByRole("button", { name: "Back to Page 1" }).click();
    await expect(page.getByText("Page 1 / 2")).toBeVisible();
    await page.keyboard.press("Alt+ArrowRight");
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
  });

  test("PDF: the progress bar moves page by page with the arrow keys", async ({ page }) => {
    await open(page, PDF_TITLE);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
    const bar = page.getByRole("slider", { name: "Progress through the book" });
    await bar.focus();
    await page.keyboard.press("ArrowRight");
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
    await expect(bar).toHaveAttribute("aria-valuetext", /Page 2/);
  });
});
