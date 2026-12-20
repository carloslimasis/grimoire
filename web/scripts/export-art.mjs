// Exports the Reader's illustrations (docs/ASSETS.md) from the untouched
// originals in assets/art/source/ to the sizes the app and README use:
// crop to the target aspect, resize, encode WebP. Chromium's canvas does the
// work, so it needs nothing beyond the Playwright the e2e suite already uses.
//
//   cd web && node scripts/export-art.mjs
//
// Re-run it after replacing an original; the outputs are committed.

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const source = (name) => resolve(root, "assets/art/source", name);

// aspect: width/height to crop to (centred, or at focusY of the height).
// widths: one file per width, "<out>-<width>.webp".
const JOBS = [
  {
    src: "B-empty-shelves.jpeg",
    out: "web/public/art/empty-shelves",
    aspect: 16 / 9,
    widths: [1344, 2688],
  },
  {
    src: "C-open-grimoire.jpeg",
    out: "web/public/art/open-grimoire",
    aspect: 4 / 3,
    widths: [640, 1280],
  },
  // The Opening's scene (components/Opening.tsx): full window, 16:9.
  {
    src: "D-rising-pages.jpeg",
    out: "web/public/opening/rising-pages",
    aspect: 16 / 9,
    widths: [1920],
  },
  // The README banner: 3:1, centred on the floating grimoire.
  { src: "E-banner.jpeg", out: "docs/art/banner", aspect: 3, focusY: 0.54, widths: [2000] },
];

const QUALITY = 0.82;

const browser = await chromium.launch(
  process.env.PLAYWRIGHT_CHROMIUM_PATH
    ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_PATH }
    : {},
);
const page = await browser.newPage();

for (const job of JOBS) {
  const dataURL = `data:image/jpeg;base64,${readFileSync(source(job.src)).toString("base64")}`;
  for (const width of job.widths) {
    const webp = await page.evaluate(
      async ({ dataURL, aspect, focusY, width, quality }) => {
        const img = new Image();
        img.src = dataURL;
        await img.decode();
        let sw = img.naturalWidth;
        let sh = img.naturalHeight;
        let sx = 0;
        let sy = 0;
        if (sw / sh > aspect) {
          const w = Math.round(sh * aspect);
          sx = Math.round((sw - w) / 2);
          sw = w;
        } else {
          const h = Math.round(sw / aspect);
          const centre = (focusY ?? 0.5) * img.naturalHeight;
          sy = Math.round(Math.min(Math.max(centre - h / 2, 0), img.naturalHeight - h));
          sh = h;
        }
        const out = Math.min(width, sw);
        const canvas = document.createElement("canvas");
        canvas.width = out;
        canvas.height = Math.round(out / aspect);
        const ctx = canvas.getContext("2d");
        ctx.imageSmoothingQuality = "high";
        ctx.drawImage(img, sx, sy, sw, sh, 0, 0, canvas.width, canvas.height);
        return canvas.toDataURL("image/webp", quality);
      },
      { dataURL, aspect: job.aspect, focusY: job.focusY, width, quality: QUALITY },
    );
    const file = resolve(root, `${job.out}-${width}.webp`);
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, Buffer.from(webp.split(",")[1], "base64"));
    console.log(
      `${file.slice(root.length + 1)}  ${Math.round((Buffer.byteLength(webp) * 0.75) / 1024)} KB`,
    );
  }
}

await browser.close();
