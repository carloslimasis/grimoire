import type { Page } from "@playwright/test";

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
