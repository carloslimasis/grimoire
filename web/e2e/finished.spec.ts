import { expect, type Page, test } from "@playwright/test";
import { EPUB_ID, EPUB_TITLE, PDF_ID, PDF_TITLE } from "./build-fixtures";
import { gotoShelf, resetFinished } from "./helpers";

// Finished: a Book state, set on the last page or by hand (ADR-0009).

async function finishedOf(page: Page, id: string): Promise<string | undefined> {
  const res = await page.request.get(`/api/books/${id}`);
  return (await res.json()).finished;
}

test.describe("Finished", () => {
  test.beforeEach(async ({ request }) => {
    await request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/2!/4/2/1:0)", fraction: 0.3 },
    });
    await request.put(`/api/books/progress/${PDF_ID}`, { data: { location: "1" } });
    await request.put(`/api/settings/pdf/${PDF_ID}`, {
      data: { fit: "width", scale: 1, layout: "paged" },
    });
    await resetFinished(request, EPUB_ID, PDF_ID);
  });

  test("marking a Book finished on the Shelf takes it out of Continue reading", async ({
    page,
  }) => {
    await gotoShelf(page);
    const reading = page.getByRole("region", { name: "Continue reading" });
    await expect(reading.getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })).toBeVisible();

    const all = page.getByRole("region", { name: "All books" });
    await all.getByRole("button", { name: `More for ${EPUB_TITLE}` }).click();
    await page.getByRole("menuitem", { name: "Mark as finished" }).click();

    await expect(
      all.getByRole("link", { name: new RegExp(`^${EPUB_TITLE}\\s*, Finished`) }),
    ).toBeVisible();
    await expect(reading.getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })).toHaveCount(0);
    await expect.poll(() => finishedOf(page, EPUB_ID)).toBeTruthy();

    // The Finished filter shows it; Unread hides it.
    await page.getByRole("radiogroup", { name: "Show" }).getByText("Unread").click();
    await expect(all.getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })).toHaveCount(0);
    await page.getByRole("radiogroup", { name: "Show" }).getByText("Finished").click();
    await expect(all.getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })).toBeVisible();

    await all.getByRole("button", { name: `More for ${EPUB_TITLE}` }).click();
    await page.getByRole("menuitem", { name: "Mark as unread" }).click();
    await expect.poll(() => finishedOf(page, EPUB_ID)).toBeFalsy();
  });

  test("reaching a PDF's last page marks it finished, and Undo takes it back", async ({ page }) => {
    await gotoShelf(page);
    await page
      .getByRole("region", { name: "All books" })
      .getByRole("link", { name: new RegExp(`^${PDF_TITLE}`) })
      .click();
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });

    await page.getByRole("button", { name: "Next page" }).click();
    await expect(page.getByRole("status").getByText("Marked as finished")).toBeVisible();
    await expect.poll(() => finishedOf(page, PDF_ID)).toBeTruthy();

    await page.getByRole("button", { name: "Undo" }).click();
    await expect.poll(() => finishedOf(page, PDF_ID)).toBeFalsy();
    // Back and forth to the end again doesn't re-mark it in the same visit.
    await page.getByRole("button", { name: "Previous page" }).click();
    await page.getByRole("button", { name: "Next page" }).click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
    expect(await finishedOf(page, PDF_ID)).toBeFalsy();
  });

  test("the reader's menu marks the open Book finished", async ({ page }) => {
    await gotoShelf(page);
    await page
      .getByRole("region", { name: "All books" })
      .getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })
      .click();
    await expect(page.getByRole("heading", { name: EPUB_TITLE })).toBeVisible();
    await page.getByRole("button", { name: "More" }).click();
    await page.getByRole("menuitem", { name: "Mark as finished" }).click();
    await expect.poll(() => finishedOf(page, EPUB_ID)).toBeTruthy();
  });
});
