import { type APIRequestContext, expect, type Frame, type Page } from "@playwright/test";

// Opens the Shelf and waits for the catalog to load.
export async function gotoShelf(page: Page) {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "All books" })).toBeVisible();
}

/** Opens the reader's search field, which lives behind its header button. */
export async function openSearch(page: Page) {
  await page.getByRole("button", { name: "Search in book" }).click();
}

/** Picks an item of the reader's "⋯" menu. */
export async function chooseFromMenu(page: Page, item: string) {
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("menuitem", { name: item, exact: true }).click();
}

// foliate-js renders each book section in an iframe (a blob: document) inside
// closed shadow roots, which CSS/role selectors — and so frameLocator() —
// can't pierce. Playwright still tracks every frame, though, so these helpers
// look through the page's blob: frames directly. A section's frame only
// exists while that section is loaded, so they re-scan on every attempt.
function bookFrames(page: Page): Frame[] {
  return page.frames().filter((f) => f.url().startsWith("blob:"));
}

async function frameContaining(page: Page, text: string): Promise<Frame | undefined> {
  for (const frame of bookFrames(page)) {
    const found = await frame
      .getByText(text, { exact: false })
      .first()
      .isVisible()
      .catch(() => false);
    if (found) return frame;
  }
  return undefined;
}

/** Waits until a loaded section of the open book shows `text`. */
export async function expectBookText(page: Page, text: string, timeout = 15_000) {
  await expect
    .poll(async () => (await frameContaining(page, text)) !== undefined, { timeout })
    .toBe(true);
}

/** The loaded section frame that shows `text` (waits for it). */
export async function bookFrameWith(page: Page, text: string): Promise<Frame> {
  await expectBookText(page, text);
  const frame = await frameContaining(page, text);
  if (!frame) throw new Error(`no book section shows "${text}"`);
  return frame;
}

/**
 * Collects the Content-Security-Policy violations the page reports, so tests
 * can assert the policy blocks what it should and nothing else.
 */
export function collectCspViolations(page: Page): string[] {
  const violations: string[] = [];
  page.on("console", (msg) => {
    if (msg.text().includes("Content Security Policy")) violations.push(msg.text());
  });
  return violations;
}

// The Reader's default typography (internal/reader/settings.go's
// DefaultSettings). Settings are global and persist on the shared test
// server, so specs that read books put them back before each test.
const DEFAULT_SETTINGS = {
  typography: {
    font: "serif",
    font_size: 100,
    line_height: 1.7,
    margins: "normal",
    justify: false,
    flow: "paginated",
    spread: "auto",
    theme: "auto",
  },
};

// Reaching a book's last page marks it Finished on the shared server
// (ADR-0009); specs that care start from unread.
export async function resetFinished(request: APIRequestContext, ...ids: string[]) {
  for (const id of ids) {
    const res = await request.put(`/api/books/finished/${id}`, { data: { finished: false } });
    expect(res.ok()).toBeTruthy();
  }
}

export async function resetReaderSettings(request: APIRequestContext) {
  const res = await request.put("/api/settings", { data: DEFAULT_SETTINGS });
  expect(res.ok()).toBeTruthy();
}
