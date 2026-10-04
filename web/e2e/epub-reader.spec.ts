import { expect, test } from "@playwright/test";
import { EPUB_TITLE } from "./build-fixtures";
import { gotoLibrary } from "./helpers";

async function openEpub(page: import("@playwright/test").Page) {
  await gotoLibrary(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: `${EPUB_TITLE} Manning epub` })
    .click();
  await expect(page.getByRole("heading", { name: EPUB_TITLE })).toBeVisible();
}

test.describe("EPUB reader", () => {
  test("renders the real chapter content inside the book iframe", async ({ page }) => {
    await openEpub(page);
    const frame = page.frameLocator("iframe").first();
    await expect(frame.getByText("hidden passage", { exact: false }).first()).toBeVisible({
      timeout: 15_000,
    });
  });

  test("navigates to the next chapter and back", async ({ page }) => {
    await openEpub(page);
    const frame = page.frameLocator("iframe").first();
    await expect(frame.getByText("hidden passage", { exact: false }).first()).toBeVisible({
      timeout: 15_000,
    });

    // Both chapters are short, but how many physical "pages" chapter one
    // reflows into depends on epub.js's own pagination of the viewport, so
    // this clicks forward until chapter two's heading actually appears
    // rather than assuming a single next() lands on it.
    const nextButton = page.getByRole("button", { name: "Next page" });
    await expect(async () => {
      await nextButton.click();
      await expect(frame.getByText("What Waited Below", { exact: false }).first()).toBeVisible({
        timeout: 2_000,
      });
    }).toPass({ timeout: 15_000 });

    await page.getByRole("button", { name: "Previous page" }).click();
  });

  test("in-book search finds both occurrences of a repeated phrase", async ({ page }) => {
    await openEpub(page);

    await page.getByRole("searchbox", { name: "Search in book" }).fill("hidden passage");
    await page.getByRole("button", { name: "Search" }).click();

    await expect(page.getByText(/2 matches/)).toBeVisible();
  });

  test("clicking a search result closes the results panel", async ({ page }) => {
    await openEpub(page);

    await page.getByRole("searchbox", { name: "Search in book" }).fill("hidden passage");
    await page.getByRole("button", { name: "Search" }).click();
    await expect(page.getByText(/2 matches/)).toBeVisible();

    // Scoped to a result button specifically — a bare getByText("hidden
    // passage") also matches the page's own h1 title ("The Hidden
    // Passage"), which sits earlier in the DOM and isn't clickable.
    await page
      .getByRole("button", { name: /hidden passage/i })
      .first()
      .click();
    await expect(page.getByText(/matches/)).not.toBeVisible();
  });

  test("the dark mode toggle updates the reading colors", async ({ page }) => {
    await openEpub(page);
    await page.getByRole("button", { name: "Toggle dark mode" }).click();
    await expect(page.locator("html")).toHaveClass(/dark/);
  });

  test("the Library button returns to the library", async ({ page }) => {
    await openEpub(page);
    await page.getByRole("button", { name: "Library" }).click();
    await expect(page.getByRole("region", { name: "All books" })).toBeVisible();
  });
});
