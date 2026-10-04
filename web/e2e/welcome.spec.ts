import { expect, test } from "@playwright/test";

test.describe("welcome screen", () => {
  test("shows on first visit and leads into the library", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "grimoire" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Enter the library" })).toBeVisible();

    await page.getByRole("button", { name: "Enter the library" }).click();
    await expect(page.getByRole("region", { name: "All books" })).toBeVisible();
  });

  test("does not show again on a later visit in the same browser", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Enter the library" }).click();
    await expect(page.getByRole("region", { name: "All books" })).toBeVisible();

    await page.goto("/");
    await expect(page.getByRole("region", { name: "All books" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Enter the library" })).not.toBeVisible();
  });

  test("the dark mode toggle on the welcome screen is reachable before entering", async ({
    page,
  }) => {
    await page.goto("/");
    const toggle = page.getByRole("button", { name: "Toggle dark mode" });
    await expect(toggle).toBeVisible();
    await toggle.click();
    await page.getByRole("button", { name: "Enter the library" }).click();

    await expect(page.locator("html")).toHaveClass(/dark/);
  });
});
