import { expect, test } from "@playwright/test";
import { EPUB_ID, EPUB_TITLE } from "./build-fixtures";
import {
  bookFrameWith,
  chooseFromMenu,
  collectCspViolations,
  expectBookText,
  gotoShelf,
  openSearch,
  resetReaderSettings,
} from "./helpers";

const PROGRESS_URL = `/api/books/progress/${EPUB_ID}`;
const BOOK_URL = `/api/books/${EPUB_ID}`;
// Start of chapter one (spine item 1 → /6/2; <body> → /4; <h1> → /2).
const CHAPTER_ONE_START = "epubcfi(/6/2!/4/2/1:0)";

async function openEpub(page: import("@playwright/test").Page) {
  await gotoShelf(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: new RegExp(`^${EPUB_TITLE}`) })
    .click();
  await expect(page.getByRole("heading", { name: EPUB_TITLE })).toBeVisible();
}

test.describe("EPUB reader", () => {
  // Every test shares one server and its reader-progress.json, and leaving
  // the reader now reliably saves the position — so a test that ends in
  // chapter two would otherwise open the book there for the next one.
  test.beforeEach(async ({ request }) => {
    const res = await request.put(PROGRESS_URL, { data: { location: CHAPTER_ONE_START } });
    expect(res.ok()).toBeTruthy();
    await resetReaderSettings(request);
  });

  test("renders the real chapter content inside the book iframe", async ({ page }) => {
    await openEpub(page);
    await expectBookText(page, "hidden passage");
  });

  test("navigates to the next chapter and back", async ({ page }) => {
    await openEpub(page);
    await expectBookText(page, "hidden passage");

    // How many physical "pages" chapter one reflows into depends on the
    // viewport, so this clicks forward until chapter two's heading actually
    // appears rather than assuming a single next() lands on it.
    const nextButton = page.getByRole("button", { name: "Next page" });
    await expect(async () => {
      await nextButton.click();
      await expectBookText(page, "What Waited Below", 2_000);
    }).toPass({ timeout: 15_000 });

    await page.getByRole("button", { name: "Previous page" }).click();
  });

  test("in-book search finds both occurrences of a repeated phrase", async ({ page }) => {
    await openEpub(page);

    await openSearch(page);
    await page.getByRole("searchbox", { name: "Search in book" }).fill("hidden passage");
    await page.getByRole("button", { name: "Search", exact: true }).click();

    await expect(page.getByText(/2 matches/)).toBeVisible();
  });

  test("clicking a search result closes the results panel", async ({ page }) => {
    await openEpub(page);

    await openSearch(page);
    await page.getByRole("searchbox", { name: "Search in book" }).fill("hidden passage");
    await page.getByRole("button", { name: "Search", exact: true }).click();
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
    await chooseFromMenu(page, "Toggle dark mode");
    await expect(page.locator("html")).toHaveClass(/dark/);
  });

  // Also leaves right away, before the book may have laid out — which used
  // to crash the app (foliate-js destroying a view it never created).
  test("the Shelf button returns to the Shelf", async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("console", (m) => {
      if (m.type() === "error") errors.push(m.text());
    });
    await openEpub(page);
    await page.getByRole("button", { name: "Shelf", exact: true }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(
      page.getByRole("region", { name: "All books" }),
      `Shelf didn't render; page errors: ${JSON.stringify(errors)}`,
    ).toBeVisible({ timeout: 15_000 });
  });

  test("links inside the book are clickable", async ({ page }) => {
    await openEpub(page);
    const frame = await bookFrameWith(page, "the next chapter");
    // Playwright refuses to click an element covered by another one, so this
    // fails if anything (like react-reader's old swipe overlay) sits on top.
    await frame.getByRole("link", { name: "the next chapter" }).click();
    await expectBookText(page, "What Waited Below", 5_000);
  });

  test("code listings wrap inside the column with a tight line height", async ({ page }) => {
    await openEpub(page);
    const pre = (await bookFrameWith(page, "const lantern")).locator("pre");
    const metrics = await pre.evaluate((el) => {
      const style = getComputedStyle(el);
      return {
        overflow: el.scrollWidth - el.clientWidth,
        lineHeight: Number.parseFloat(style.lineHeight),
        fontSize: Number.parseFloat(style.fontSize),
      };
    });
    expect(metrics.overflow).toBeLessThanOrEqual(1);
    expect(metrics.lineHeight / metrics.fontSize).toBeLessThan(1.6);
  });

  test("dark mode replaces the publisher's light code background", async ({ page }) => {
    await openEpub(page);
    const pre = (await bookFrameWith(page, "const lantern")).locator("pre");
    await chooseFromMenu(page, "Toggle dark mode");
    // #241b13 — READING_COLORS.dark.codeBackground.
    await expect(pre).toHaveCSS("background-color", "rgb(36, 27, 19)");
  });

  test("leaving right after a page turn keeps the new position", async ({ page, request }) => {
    await openEpub(page);
    const frame = await bookFrameWith(page, "the next chapter");
    await frame.getByRole("link", { name: "the next chapter" }).click();
    await expectBookText(page, "What Waited Below", 5_000);
    // Well inside the 1 s save debounce, which used to be cancelled on leave.
    await page.getByRole("button", { name: "Shelf" }).click();

    await expect
      .poll(async () => (await (await request.get(BOOK_URL)).json()).progress?.location ?? "", {
        timeout: 5_000,
      })
      .toMatch(/^epubcfi\(\/6\/4/);
  });

  test("resizing the window does not move the saved position", async ({ page, request }) => {
    const savedLocation = async () =>
      (await (await request.get(BOOK_URL)).json()).progress?.location ?? "";

    await openEpub(page);
    const frame = await bookFrameWith(page, "the next chapter");
    await frame.getByRole("link", { name: "the next chapter" }).click();
    await expectBookText(page, "What Waited Below", 5_000);
    await expect.poll(savedLocation, { timeout: 5_000 }).toMatch(/^epubcfi\(\/6\/4/);
    const chapterStart = await savedLocation();

    // Go a few pages into chapter two, so a drifting re-layout has somewhere
    // earlier to drift to.
    for (let i = 0; i < 3; i++) {
      await page.getByRole("button", { name: "Next page" }).click();
      await page.waitForTimeout(300);
    }
    await expect.poll(savedLocation, { timeout: 5_000 }).not.toBe(chapterStart);
    await page.waitForTimeout(1_500); // let the last page turn's save land
    const before = await savedLocation();
    expect(before).toMatch(/^epubcfi\(\/6\/4/);

    for (const width of [1100, 900, 760, 1280]) {
      await page.setViewportSize({ width, height: 720 });
      await page.waitForTimeout(150);
    }
    await page.waitForTimeout(2_500); // re-layout + any (wrong) save

    expect(await savedLocation()).toBe(before);
  });

  test("JavaScript embedded in a book never runs", async ({ page }) => {
    const violations = collectCspViolations(page);
    await openEpub(page);
    await expectBookText(page, "hidden passage");

    const ran = await page.evaluate(
      () => (window as unknown as { __grimoireBookScriptRan?: boolean }).__grimoireBookScriptRan,
    );
    expect(ran).toBeUndefined();
    // Blocked by the policy (not by luck), and the policy blocked nothing
    // else the reader needs (fonts, styles, images, the section documents).
    expect(violations.length).toBeGreaterThan(0);
    for (const v of violations) expect(v).toContain("script-src");
  });
});
