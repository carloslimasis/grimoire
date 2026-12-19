import { expect, type Page, test } from "@playwright/test";
import { EPUB_ID, EPUB_TITLE } from "./build-fixtures";
import { bookFrameWith, expectBookText, gotoShelf, resetReaderSettings } from "./helpers";

async function openEpub(page: Page) {
  await gotoShelf(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })
    .click();
  await expect(page.getByRole("heading", { name: EPUB_TITLE })).toBeVisible();
  await expectBookText(page, "hidden passage");
}

test.describe("reading chrome", () => {
  test.beforeEach(async ({ request }) => {
    await request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/2!/4/2/1:0)" },
    });
    await resetReaderSettings(request);
  });

  test("the footer shows the time left in the chapter and a progress bar", async ({ page }) => {
    await openEpub(page);
    await expect(page.getByText(/left in chapter/)).toBeVisible();
    await expect(
      page.getByRole("progressbar", { name: "Progress through the book" }),
    ).toBeVisible();
  });

  test("a note reference opens the note in a popup instead of jumping", async ({ page }) => {
    await openEpub(page);
    const frame = await bookFrameWith(page, "hidden passage");
    await frame.locator("a[href='#note1']").click();

    await expect(page.getByRole("dialog", { name: "Footnote" })).toBeVisible();
    await bookFrameWith(page, "spring renovation");
    // The book itself stayed where it was.
    await expectBookText(page, "noticed the gap in the shelving");

    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog", { name: "Footnote" })).not.toBeVisible();
  });

  test("clicking a picture opens it enlarged", async ({ page }) => {
    await openEpub(page);
    const frame = await bookFrameWith(page, "hidden passage");
    await frame.getByRole("img", { name: "A map of the cellar" }).click();

    const lightbox = page.getByRole("dialog", { name: "Image: A map of the cellar" });
    await expect(lightbox).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(lightbox).not.toBeVisible();
  });

  test("? lists the keyboard shortcuts", async ({ page }) => {
    await openEpub(page);
    await page.keyboard.press("?");
    const dialog = page.getByRole("dialog", { name: "Keyboard shortcuts" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText("Table of contents")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).not.toBeVisible();
  });

  test("keys pressed inside the book reach the reader", async ({ page }) => {
    await openEpub(page);
    const frame = await bookFrameWith(page, "hidden passage");
    await frame.locator("body").press("t");
    const toc = page.getByRole("navigation", { name: "Table of contents" });
    await expect(toc).toBeVisible();
    await expect(toc.getByRole("button", { name: "Chapter One" })).toHaveAttribute(
      "aria-current",
      "location",
    );
  });

  test("full screen hides the controls until the pointer moves", async ({ page }) => {
    await openEpub(page);
    await page.getByRole("button", { name: "Full screen" }).click();
    const header = page.locator("header");
    await expect(header).toHaveCSS("opacity", "0", { timeout: 6_000 });

    await page.mouse.move(400, 300);
    await page.mouse.move(420, 320);
    await expect(header).toHaveCSS("opacity", "1");
    await page.getByRole("button", { name: "Exit full screen" }).click();
    await expect(page.getByRole("button", { name: "Full screen" })).toBeVisible();
  });
});
