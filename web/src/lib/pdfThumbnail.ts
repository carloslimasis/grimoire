import "./mapPolyfill"; // must run before any pdf.js code — see that file
import pdfWorkerSrc from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import { fileURL } from "../api/client";
import type { Book } from "../types";

// Rendering a real PDF page-1 thumbnail needs pdf.js itself, which is only
// otherwise loaded once someone opens the PDF reader (see App.tsx's
// React.lazy split) — importing it here dynamically, only when a PDF
// BookCard actually needs a thumbnail, keeps the library grid's initial
// load free of that weight for anyone who never opens a PDF. See
// docs/adr/0003 for why this thumbnail is generated client-side at all
// (the server never rasterizes PDF pages — that needs a real rasterizer,
// which would break the single CGO_ENABLED=0 binary this project relies
// on).

const DB_NAME = "grimoire-reader-covers";
const STORE_NAME = "pdf-thumbnails";
const DB_VERSION = 1;
const THUMBNAIL_WIDTH = 300;

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      req.result.createObjectStore(STORE_NAME);
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error as Error);
  });
}

async function getCachedBlob(key: string): Promise<Blob | undefined> {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, "readonly");
    const req = tx.objectStore(STORE_NAME).get(key);
    req.onsuccess = () => resolve(req.result as Blob | undefined);
    req.onerror = () => reject(req.error as Error);
  });
}

async function setCachedBlob(key: string, blob: Blob): Promise<void> {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, "readwrite");
    tx.objectStore(STORE_NAME).put(blob, key);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error as Error);
  });
}

async function renderFirstPageThumbnail(bookID: string): Promise<Blob> {
  const { pdfjs } = await import("react-pdf");
  // The worker/static-asset config below must live in whichever module
  // first touches pdfjs — PdfReaderPage.tsx sets the same thing for its own
  // load order, and this check makes re-setting it here (when this module
  // wins the race, e.g. from the library grid before any reader page has
  // mounted) harmless either way.
  // See PdfReaderPage.tsx for why this is a static `?url` import rather
  // than the `new URL(..., import.meta.url)` pattern react-pdf's README
  // recommends — the latter doesn't resolve correctly in Vite's dev server
  // for a bare package specifier.
  if (!pdfjs.GlobalWorkerOptions.workerSrc) {
    pdfjs.GlobalWorkerOptions.workerSrc = pdfWorkerSrc;
  }

  const doc = await pdfjs.getDocument({ url: fileURL(bookID) }).promise;
  const page = await doc.getPage(1);
  const unscaled = page.getViewport({ scale: 1 });
  const viewport = page.getViewport({ scale: THUMBNAIL_WIDTH / unscaled.width });

  const canvas = document.createElement("canvas");
  canvas.width = viewport.width;
  canvas.height = viewport.height;
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    throw new Error("2d canvas context unavailable");
  }

  await page.render({ canvas, canvasContext: ctx, viewport }).promise;

  return new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error("canvas.toBlob returned null"));
    }, "image/png");
  });
}

// getOrGenerateThumbnail returns an object URL for book's first-page
// thumbnail, using the IndexedDB cache (keyed by book ID + mod_time, so a
// re-downloaded book naturally invalidates itself) when available. Returns
// null on any failure — callers fall back to the flat placeholder tile,
// same as a missing EPUB cover.
export async function getOrGenerateThumbnail(book: Book): Promise<string | null> {
  const key = `${book.id}@${book.mod_time}`;

  try {
    const cached = await getCachedBlob(key);
    if (cached) {
      return URL.createObjectURL(cached);
    }
  } catch {
    // IndexedDB unavailable (private browsing, blocked site data) — fall
    // through to generating fresh; just means no caching this session.
  }

  try {
    const blob = await renderFirstPageThumbnail(book.id);
    setCachedBlob(key, blob).catch(() => {
      // Best-effort cache write — a failed write just costs a re-render
      // next visit, nothing to recover from.
    });
    return URL.createObjectURL(blob);
  } catch {
    return null;
  }
}
