import { expect, test } from "@playwright/test";
import { PDF_ID, PDF_TITLE } from "./build-fixtures";
import { collectCspViolations, gotoLibrary } from "./helpers";

async function openPdf(page: import("@playwright/test").Page) {
  await gotoLibrary(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: `${PDF_TITLE} Leanpub pdf` })
    .click();
  await expect(page.getByRole("heading", { name: PDF_TITLE })).toBeVisible();
}

test.describe("PDF reader", () => {
  // Every test (in every browser project) shares one server and its
  // reader-progress.json; a test that ends on page 2 would otherwise open
  // the book there for the next one.
  test.beforeEach(async ({ request }) => {
    const res = await request.put(`/api/books/progress/${PDF_ID}`, { data: { location: "1" } });
    expect(res.ok()).toBeTruthy();
  });

  test("renders the first page and reports the page count", async ({ page }) => {
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
  });

  test("navigates to the next page and back", async ({ page }) => {
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });

    await page.getByRole("button", { name: "Next page" }).click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
    await expect(page.getByRole("button", { name: "Next page" })).toBeDisabled();

    await page.getByRole("button", { name: "Previous page" }).click();
    await expect(page.getByText("Page 1 / 2")).toBeVisible();
    await expect(page.getByRole("button", { name: "Previous page" })).toBeDisabled();
  });

  test("in-book search finds the matching page and jumps to it on click", async ({ page }) => {
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });

    await page.getByRole("searchbox", { name: "Search in book" }).fill("ledger");
    await page.getByRole("button", { name: "Search" }).click();

    await expect(page.getByText(/matches/)).toBeVisible({ timeout: 10_000 });

    // "balanced" only occurs in the page-two excerpt, so clicking it
    // deterministically picks that match instead of relying on DOM order
    // among several "ledger" matches (the result buttons plus the page's
    // own h1 title, which also contains "Ledger").
    await page.getByRole("button", { name: /balanced/i }).click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
  });

  test("the dark mode toggle works from the PDF reader too", async ({ page }) => {
    await openPdf(page);
    await page.getByRole("button", { name: "Toggle dark mode" }).click();
    await expect(page.locator("html")).toHaveClass(/dark/);
  });

  test("the Library button returns to the library", async ({ page }) => {
    await openPdf(page);
    await page.getByRole("button", { name: "Library" }).click();
    await expect(page.getByRole("region", { name: "All books" })).toBeVisible();
  });

  test("renders under the server's Content-Security-Policy without violations", async ({
    page,
  }) => {
    const violations = collectCspViolations(page);
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "Next page" }).click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
    expect(violations).toEqual([]);
  });
});
