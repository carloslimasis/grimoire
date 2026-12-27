import { expect, test } from "@playwright/test";
import { PDF_ID, PDF_TITLE } from "./build-fixtures";
import { chooseFromMenu, collectCspViolations, gotoShelf, openSearch } from "./helpers";

async function openPdf(page: import("@playwright/test").Page) {
  await gotoShelf(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: new RegExp(`^${PDF_TITLE}`) })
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
    // The view (zoom, fit, layout) is saved per book, on the same server.
    const view = await request.put(`/api/settings/pdf/${PDF_ID}`, {
      data: { fit: "width", scale: 1, layout: "paged" },
    });
    expect(view.ok()).toBeTruthy();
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

    await openSearch(page);
    await page.getByRole("searchbox", { name: "Search in book" }).fill("ledger");
    await page.getByRole("button", { name: "Search", exact: true }).click();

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
    await chooseFromMenu(page, "Toggle dark mode");
    await expect(page.locator("html")).toHaveClass(/dark/);
  });

  test("the Shelf button returns to the Shelf", async ({ page }) => {
    await openPdf(page);
    await page.getByRole("button", { name: "Shelf" }).click();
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

  test("the outline lists the bookmarks and jumps to them", async ({ page }) => {
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "Table of contents" }).click();
    const toc = page.getByRole("navigation", { name: "Table of contents" });
    await expect(toc.getByRole("button", { name: "Chapter One" })).toHaveAttribute(
      "aria-current",
      "location",
    );
    await toc.getByRole("button", { name: "Chapter Two" }).click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
  });

  test("zoom changes the page size and is remembered for this book", async ({ page }) => {
    await openPdf(page);
    const canvas = page.locator(".react-pdf__Page canvas").first();
    await expect(canvas).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "Fit page" }).click();
    const fitPage = await page.locator("output[aria-label='Zoom']").textContent();
    const before = (await canvas.boundingBox())?.width ?? 0;

    await page.getByRole("button", { name: "Zoom in" }).click();
    await expect.poll(async () => (await canvas.boundingBox())?.width ?? 0).toBeGreaterThan(before);
    const zoomed = await page.locator("output[aria-label='Zoom']").textContent();
    expect(zoomed).not.toBe(fitPage);

    // Saved a moment later; the next visit opens at the same zoom.
    await page.waitForTimeout(800);
    await page.reload();
    await expect(page.locator("output[aria-label='Zoom']")).toHaveText(zoomed ?? "", {
      timeout: 15_000,
    });
  });

  test("the + key zooms in", async ({ page }) => {
    await openPdf(page);
    await expect(page.locator(".react-pdf__Page canvas").first()).toBeVisible({ timeout: 15_000 });
    const before = await page.locator("output[aria-label='Zoom']").textContent();
    await page.keyboard.press("+");
    await expect(page.locator("output[aria-label='Zoom']")).not.toHaveText(before ?? "");
  });

  test("continuous layout scrolls through every page", async ({ page }) => {
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "Continuous" }).click();
    await expect(page.locator("[data-page]")).toHaveCount(2);
    await expect(page.getByRole("button", { name: "Next page" })).toHaveCount(0);

    await page.getByTestId("pdf-area").evaluate((el) => el.scrollTo(0, el.scrollHeight));
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
  });

  test("search marks the matches on the page", async ({ page }) => {
    await openPdf(page);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
    await openSearch(page);
    await page.getByRole("searchbox", { name: "Search in book" }).fill("floorboard");
    await page.getByRole("button", { name: "Search", exact: true }).click();
    await expect(page.locator(".react-pdf__Page__textContent mark").first()).toHaveText(
      /floorboard/i,
    );
  });

  test("pages follow the dark reading theme unless the book keeps its colours", async ({
    page,
    request,
  }) => {
    const settings = await (await request.get("/api/settings")).json();
    await request.put("/api/settings", {
      data: { typography: { ...settings.typography, theme: "dark" } },
    });
    try {
      await openPdf(page);
      const area = page.getByTestId("pdf-area");
      await expect(area).toHaveAttribute("data-page-colors", "dark");

      const original = page.getByRole("button", { name: "Original colours" });
      await original.click();
      await expect(original).toHaveAttribute("aria-pressed", "true");
      await expect(area).not.toHaveAttribute("data-page-colors");
      // Remembered for this book, with its zoom and layout.
      await expect
        .poll(async () => (await (await request.get("/api/settings")).json()).pdf?.[PDF_ID])
        .toMatchObject({ original_colors: true });
    } finally {
      await request.put("/api/settings", { data: { typography: settings.typography } });
    }
  });
});
