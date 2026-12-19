import { expect, type Page, test } from "@playwright/test";

// The Interface Language (CONTEXT.md) is saved on the shared test server, so
// every test here puts it back to "auto" for the specs that run after.
test.afterEach(async ({ request }) => {
  expect(
    (await request.put("/api/settings/language", { data: { language: "auto" } })).ok(),
  ).toBeTruthy();
});

async function expectShelfIn(page: Page, heading: string, allBooks: string) {
  await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
  await expect(page.getByRole("heading", { name: allBooks })).toBeVisible();
}

test.describe("with the system in Portuguese", () => {
  test.use({ locale: "pt-BR" });

  test("the Reader opens in Portuguese", async ({ page }) => {
    await page.goto("/");
    await expectShelfIn(page, "Estante", "Todos os livros");
    await expect(page.locator("html")).toHaveAttribute("lang", "pt-BR");
    await expect(
      page.getByRole("option", { name: "Automático (Português)", selected: true }),
    ).toBeAttached();
  });
});

test.describe("with the system in a language the Reader doesn't have", () => {
  test.use({ locale: "de-DE" });

  test("the Reader falls back to English", async ({ page }) => {
    await page.goto("/");
    await expectShelfIn(page, "Shelf", "All books");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
  });
});

test("choosing a language applies at once and survives a reload", async ({ page, request }) => {
  await page.goto("/");
  await expectShelfIn(page, "Shelf", "All books");

  await page.getByLabel("Idioma / Language").selectOption("pt-BR");
  await expectShelfIn(page, "Estante", "Todos os livros");
  await expect
    .poll(async () => (await (await request.get("/api/settings")).json()).language)
    .toBe("pt-BR");

  await page.reload();
  await expectShelfIn(page, "Estante", "Todos os livros");

  await page.getByLabel("Idioma / Language").selectOption("auto");
  await expectShelfIn(page, "Shelf", "All books");
});
