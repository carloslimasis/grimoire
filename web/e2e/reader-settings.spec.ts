import { expect, test } from "@playwright/test";
import { EPUB_ID, EPUB_TITLE } from "./build-fixtures";
import { bookFrameWith, gotoShelf, resetReaderSettings } from "./helpers";

async function openEpub(page: import("@playwright/test").Page) {
  await gotoShelf(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })
    .click();
  await expect(page.getByRole("heading", { name: EPUB_TITLE })).toBeVisible();
}

function settingsPanel(page: import("@playwright/test").Page) {
  return page.getByRole("complementary", { name: "Reading settings" });
}

test.describe("reading settings", () => {
  test.beforeEach(async ({ request }) => {
    await request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/2!/4/2/1:0)" },
    });
    await resetReaderSettings(request);
  });

  test("text size changes the book and is remembered", async ({ page, request }) => {
    await openEpub(page);
    const paragraph = (await bookFrameWith(page, "hidden passage")).locator("p").first();
    const before = Number.parseFloat(
      await paragraph.evaluate((el) => getComputedStyle(el).fontSize),
    );

    await page.getByRole("button", { name: "Reading settings" }).click();
    await settingsPanel(page).getByRole("button", { name: "Larger text" }).click();
    await settingsPanel(page).getByRole("button", { name: "Larger text" }).click();
    await expect(settingsPanel(page).getByText("120%")).toBeVisible();

    await expect
      .poll(async () =>
        Number.parseFloat(await paragraph.evaluate((el) => getComputedStyle(el).fontSize)),
      )
      .toBeCloseTo(before * 1.2, 0);

    // Saved after a short pause, for every book.
    await expect
      .poll(async () => (await (await request.get("/api/settings")).json()).typography.font_size)
      .toBe(120);
  });

  test("the sepia page colours the book and the page around it", async ({ page }) => {
    await openEpub(page);
    await page.getByRole("button", { name: "Reading settings" }).click();
    await settingsPanel(page).getByText("Sepia").click();

    const body = (await bookFrameWith(page, "hidden passage")).locator("body");
    // #f1e3c6 — READING_COLORS.sepia.background.
    await expect(body).toHaveCSS("background-color", "rgb(241, 227, 198)");
  });

  test("scroll layout switches the paginator to scrolling", async ({ page }) => {
    await openEpub(page);
    await page.getByRole("button", { name: "Reading settings" }).click();
    await settingsPanel(page).getByText("Scroll", { exact: true }).click();

    await expect
      .poll(() =>
        page.evaluate(() =>
          (
            document.querySelector("foliate-view") as HTMLElement & { renderer: Element }
          ).renderer.getAttribute("flow"),
        ),
      )
      .toBe("scrolled");
    // "Pages per screen" only makes sense for pages.
    await expect(settingsPanel(page).getByText("One page")).not.toBeVisible();
  });

  test("the panel stands beside the text, which reflows and stays put", async ({ page }) => {
    await openEpub(page);
    const book = page.locator("foliate-view");
    const before = await book.boundingBox();
    await page.getByRole("button", { name: "Reading settings" }).click();
    const panel = await settingsPanel(page).boundingBox();
    await expect
      .poll(async () => (await book.boundingBox())?.width)
      .toBeCloseTo((before?.width ?? 0) - (panel?.width ?? 0), 0);
    await bookFrameWith(page, "hidden passage");

    // Still open after turning pages: it's for trying things out.
    await page.getByRole("button", { name: "Next page" }).click();
    await expect(settingsPanel(page)).toBeVisible();
  });

  test("Escape closes the panel", async ({ page }) => {
    await openEpub(page);
    await page.getByRole("button", { name: "Reading settings" }).click();
    await expect(settingsPanel(page)).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(settingsPanel(page)).not.toBeVisible();
  });
});
