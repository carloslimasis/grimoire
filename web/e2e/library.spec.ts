import { expect, type Page, test } from "@playwright/test";
import { EPUB_TITLE, PDF_TITLE } from "./build-fixtures";
import { collectCspViolations, gotoLibrary } from "./helpers";

function allBooks(page: Page) {
  return page.getByRole("region", { name: "All books" });
}

test.describe("library", () => {
  test("lists every book in the fixture library", async ({ page }) => {
    await gotoLibrary(page);
    await expect(
      allBooks(page).getByRole("link", { name: `${EPUB_TITLE} Manning epub` }),
    ).toBeVisible();
    await expect(
      allBooks(page).getByRole("link", { name: `${PDF_TITLE} Leanpub pdf` }),
    ).toBeVisible();
  });

  test("search narrows the grid to matching titles", async ({ page }) => {
    await gotoLibrary(page);
    await page.getByRole("searchbox", { name: "Search your library" }).fill("midnight");

    await expect(
      allBooks(page).getByRole("link", { name: `${PDF_TITLE} Leanpub pdf` }),
    ).toBeVisible();
    await expect(
      allBooks(page).getByRole("link", { name: `${EPUB_TITLE} Manning epub` }),
    ).not.toBeVisible();
  });

  test("search with no matches shows the empty state", async ({ page }) => {
    await gotoLibrary(page);
    await page.getByRole("searchbox", { name: "Search your library" }).fill("no such book");

    await expect(page.getByText("No books match your search/filter.")).toBeVisible();
  });

  test("the platform filter chip narrows the grid", async ({ page }) => {
    await gotoLibrary(page);
    await page.getByRole("button", { name: "Leanpub" }).click();

    await expect(
      allBooks(page).getByRole("link", { name: `${PDF_TITLE} Leanpub pdf` }),
    ).toBeVisible();
    await expect(
      allBooks(page).getByRole("link", { name: `${EPUB_TITLE} Manning epub` }),
    ).not.toBeVisible();

    await page.getByRole("button", { name: "Leanpub" }).click();
    await expect(
      allBooks(page).getByRole("link", { name: `${EPUB_TITLE} Manning epub` }),
    ).toBeVisible();
  });

  test("the format filter chip narrows the grid", async ({ page }) => {
    await gotoLibrary(page);
    await page.getByRole("button", { name: "PDF" }).click();

    await expect(
      allBooks(page).getByRole("link", { name: `${PDF_TITLE} Leanpub pdf` }),
    ).toBeVisible();
    await expect(
      allBooks(page).getByRole("link", { name: `${EPUB_TITLE} Manning epub` }),
    ).not.toBeVisible();
  });

  test("opening a book and returning shows it under 'Recently opened'", async ({ page }) => {
    await gotoLibrary(page);
    await allBooks(page)
      .getByRole("link", { name: `${EPUB_TITLE} Manning epub` })
      .click();

    await expect(page.getByRole("heading", { name: EPUB_TITLE })).toBeVisible();

    await page.getByRole("button", { name: "Library" }).click();
    await expect(
      page.getByRole("region", { name: "Recently opened" }).getByRole("link", {
        name: new RegExp(`^${EPUB_TITLE}`),
      }),
    ).toBeVisible();
  });

  test("renders covers and fonts under the Content-Security-Policy", async ({ page }) => {
    const violations = collectCspViolations(page);
    await gotoLibrary(page);
    await expect(
      allBooks(page).getByRole("link", { name: `${PDF_TITLE} Leanpub pdf` }),
    ).toBeVisible();
    // The PDF thumbnail is rendered client-side with pdf.js (ADR-0003).
    await page.waitForLoadState("networkidle");
    expect(violations).toEqual([]);
  });
});
