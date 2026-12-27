import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { expect, type Frame, type Page, test } from "@playwright/test";
import { EPUB_ID, EPUB_TITLE, PDF_ID, PDF_TITLE } from "./build-fixtures";
import { bookFrameWith, expectBookText, gotoShelf, resetReaderSettings } from "./helpers";

async function openBook(page: Page, title: string) {
  await gotoShelf(page);
  await page
    .getByRole("region", { name: "All books" })
    .getByRole("link", { name: new RegExp(`^${title}`) })
    .click();
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
}

// Selects `text` inside the book's section document the way a mouse drag
// would, then releases — which is what brings up the selection menu.
async function selectInBook(frame: Frame, text: string) {
  await frame.evaluate((needle) => {
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const at = node.textContent?.indexOf(needle) ?? -1;
      if (at === -1) continue;
      const range = document.createRange();
      range.setStart(node, at);
      range.setEnd(node, at + needle.length);
      const sel = document.getSelection();
      sel?.removeAllRanges();
      sel?.addRange(range);
      document.dispatchEvent(new PointerEvent("pointerup", { bubbles: true }));
      return;
    }
    throw new Error(`"${needle}" not found`);
  }, text);
}

async function serverAnnotations(page: Page, id: string) {
  return (await (await page.request.get(`/api/books/annotations/${id}`)).json()) as {
    kind: string;
    text?: string;
    note?: string;
    location: string;
  }[];
}

test.describe("bookmarks, highlights and notes", () => {
  test.beforeEach(async ({ request }) => {
    for (const id of [EPUB_ID, PDF_ID]) {
      expect((await request.put(`/api/books/annotations/${id}`, { data: [] })).ok()).toBeTruthy();
    }
    await request.put(`/api/books/progress/${EPUB_ID}`, {
      data: { location: "epubcfi(/6/2!/4/2/1:0)" },
    });
    await request.put(`/api/books/progress/${PDF_ID}`, { data: { location: "1" } });
    await request.put(`/api/settings/pdf/${PDF_ID}`, {
      data: { fit: "width", scale: 1, layout: "paged" },
    });
    await resetReaderSettings(request);
    expect(
      (await request.put("/api/settings/vault", { data: { vault_dir: "" } })).ok(),
    ).toBeTruthy();
  });

  test("selecting text and choosing a colour highlights it, and it's saved", async ({ page }) => {
    await openBook(page, EPUB_TITLE);
    const frame = await bookFrameWith(page, "hidden passage");
    await selectInBook(frame, "hidden passage");
    await page
      .getByRole("toolbar", { name: "Selection" })
      .getByRole("button", { name: "Highlight green" })
      .click();

    await expect
      .poll(async () => (await serverAnnotations(page, EPUB_ID)).map((a) => a.text))
      .toEqual(["hidden passage"]);

    // Still there after leaving and coming back.
    await page.reload();
    await expectBookText(page, "hidden passage");
    await page.getByRole("button", { name: "Notes and highlights" }).click();
    const panel = page.getByRole("complementary", { name: "Notes and highlights" });
    await expect(panel.getByText("hidden passage")).toBeVisible();
    await expect(panel.getByText("Chapter One")).toBeVisible();
  });

  test("Note highlights the selection and opens it for a note", async ({ page }) => {
    await openBook(page, EPUB_TITLE);
    const frame = await bookFrameWith(page, "hidden passage");
    await selectInBook(frame, "lantern light");
    await page
      .getByRole("toolbar", { name: "Selection" })
      .getByRole("button", { name: "Note" })
      .click();

    const note = page.getByRole("textbox", { name: "Note" });
    await expect(note).toBeFocused();
    await note.fill("Where the cellar begins");
    await page.getByRole("button", { name: "Save note" }).click();

    await expect
      .poll(async () => (await serverAnnotations(page, EPUB_ID))[0]?.note)
      .toBe("Where the cellar begins");

    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "Download .md" }).click();
    const file = await download;
    // WebKit on Linux replaces spaces in download names with underscores.
    expect(file.suggestedFilename().replaceAll("_", " ")).toBe(`${EPUB_TITLE}.md`);
  });

  test("highlights reach the Notebook in the Vault Folder", async ({ page }) => {
    const vault = fs.mkdtempSync(path.join(os.tmpdir(), "grimoire-vault-"));
    try {
      await openBook(page, EPUB_TITLE);
      await page.getByRole("button", { name: "Notes and highlights" }).click();
      const panel = page.getByRole("complementary", { name: "Notes and highlights" });
      // The dev server has no native folder chooser: the path is typed.
      await panel.getByRole("button", { name: "Choose Vault Folder…" }).click();
      await panel.getByRole("textbox", { name: "Vault Folder path" }).fill(vault);
      await panel.getByRole("button", { name: "Save" }).click();
      await expect(panel.getByText(vault)).toBeVisible();
      await panel.getByRole("button", { name: "Close" }).click();

      const frame = await bookFrameWith(page, "hidden passage");
      await selectInBook(frame, "hidden passage");
      await page
        .getByRole("toolbar", { name: "Selection" })
        .getByRole("button", { name: "Highlight yellow" })
        .click();

      const notebook = path.join(vault, `${EPUB_TITLE}.md`);
      await expect.poll(() => fs.existsSync(notebook)).toBe(true);
      const content = fs.readFileSync(notebook, "utf8");
      expect(content).toContain(`grimoire_book: "${EPUB_ID.replace(/\.epub$/, "")}"`);
      expect(content).toContain("> hidden passage");
      await page.getByRole("button", { name: "Notes and highlights" }).click();
      await expect(panel.getByText(`Notebook: ${EPUB_TITLE}.md`)).toBeVisible();
    } finally {
      fs.rmSync(vault, { recursive: true, force: true });
    }
  });

  test("B bookmarks the page and B again removes it", async ({ page }) => {
    await openBook(page, EPUB_TITLE);
    await expectBookText(page, "hidden passage");
    const button = page.getByRole("button", { name: /bookmark/i }).first();
    await expect(button).toHaveAttribute("aria-pressed", "false");

    await page.keyboard.press("b");
    await expect(page.getByTestId("bookmark-ribbon")).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove bookmark" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await expect.poll(async () => (await serverAnnotations(page, EPUB_ID)).length).toBe(1);

    await page.keyboard.press("b");
    await expect(page.getByRole("button", { name: "Bookmark this page" })).toBeVisible();
    await expect.poll(async () => (await serverAnnotations(page, EPUB_ID)).length).toBe(0);
  });

  test("PDF pages can be bookmarked and jumped back to", async ({ page }) => {
    await openBook(page, PDF_TITLE);
    await expect(page.getByText("Page 1 / 2")).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "Bookmark this page" }).click();
    await expect
      .poll(async () => (await serverAnnotations(page, PDF_ID)).map((a) => a.location))
      .toEqual(["1"]);

    await page.getByRole("button", { name: "Next page" }).click();
    await expect(page.getByText("Page 2 / 2")).toBeVisible();
    await expect(page.getByRole("button", { name: "Bookmark this page" })).toBeVisible();

    await page.getByRole("button", { name: "Notes and highlights" }).click();
    await page.getByRole("button", { name: /Go to bookmark/ }).click();
    await expect(page.getByText("Page 1 / 2")).toBeVisible();
  });

  test("text selected on a PDF page can be highlighted, and stays put", async ({ page }) => {
    await openBook(page, PDF_TITLE);
    await expect(page.locator(".react-pdf__Page__textContent").first()).toContainText(
      "midnight ledger",
      { timeout: 15_000 },
    );
    await page.evaluate(() => {
      const layer = document.querySelector(".react-pdf__Page__textContent");
      const walker = document.createTreeWalker(layer as Node, NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const at = node.textContent?.indexOf("midnight ledger") ?? -1;
        if (at === -1) continue;
        const range = document.createRange();
        range.setStart(node, at);
        range.setEnd(node, at + "midnight ledger".length);
        document.getSelection()?.removeAllRanges();
        document.getSelection()?.addRange(range);
        node.parentElement?.dispatchEvent(new PointerEvent("pointerup", { bubbles: true }));
        return;
      }
      throw new Error("text not found in the text layer");
    });
    await page
      .getByRole("toolbar", { name: "Selection" })
      .getByRole("button", { name: "Highlight pink" })
      .click();

    await expect
      .poll(async () => {
        const [h] = await serverAnnotations(page, PDF_ID);
        return (
          h && {
            text: h.text,
            location: h.location,
            boxes: (h as { rects?: unknown[] }).rects?.length,
          }
        );
      })
      .toEqual({ text: "midnight ledger", location: "1", boxes: 1 });

    // Drawn over the page, at a new zoom too, and it opens its note on click.
    await page.getByRole("button", { name: "Zoom in" }).click();
    await page.reload();
    const mark = page.getByRole("button", { name: "Highlight: midnight ledger" });
    await expect(mark).toBeVisible({ timeout: 15_000 });
    await mark.click();
    await expect(page.getByRole("textbox", { name: "Note" })).toBeFocused();
  });
});
