import { expect, type Frame, type Page } from "@playwright/test";

// Navigates to the library, dismissing the one-time welcome screen if this
// is the first visit in this browser context. A plain isVisible() snapshot
// check here is racy — it can run before React's first paint and silently
// skip the click, leaving the test stuck on the welcome screen — so this
// uses click()'s own auto-waiting/auto-retry instead.
export async function gotoLibrary(page: Page) {
  await page.goto("/");
  try {
    await page.getByRole("button", { name: "Enter the library" }).click({ timeout: 3_000 });
  } catch {
    // Not the first visit in this browser context — already on the library.
  }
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
