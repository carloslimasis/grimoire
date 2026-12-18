import type { ZipLoader } from "foliate-js/epub.js";
import type { FoliateBook } from "foliate-js/view.js";

// Builds a foliate-js book object for EPUB and the Kindle formats. foliate-js's
// own makeBook() also handles PDF, CBZ and FB2; the Reader builds the book
// itself instead so it only pulls in the formats it serves (PDFs go to
// react-pdf — ADR-0005) and so a file it can't read fails with a clear error.

export type ReflowableFormat = "epub" | "mobi";

/**
 * Identifies the container format from the file's magic bytes, never from its
 * name: an EPUB is a ZIP ("PK\x03\x04"); MOBI and KF8/AZW3 are Palm database
 * files whose type/creator at offset 60 reads "BOOKMOBI".
 */
export function sniffFormat(header: Uint8Array): ReflowableFormat | null {
  if (header[0] === 0x50 && header[1] === 0x4b && header[2] === 0x03 && header[3] === 0x04) {
    return "epub";
  }
  if (header.length >= 68 && new TextDecoder().decode(header.subarray(60, 68)) === "BOOKMOBI") {
    return "mobi";
  }
  return null;
}

async function makeZipLoader(file: Blob): Promise<ZipLoader> {
  const { configure, ZipReader, BlobReader, TextWriter, BlobWriter } = await import(
    "foliate-js/vendor/zip.js"
  );
  configure({ useWebWorkers: false });
  const entries = await new ZipReader(new BlobReader(file)).getEntries();
  const byName = new Map(entries.map((entry) => [entry.filename, entry]));
  return {
    entries,
    loadText: (name) => byName.get(name)?.getData(new TextWriter()) ?? null,
    loadBlob: (name, type) => byName.get(name)?.getData(new BlobWriter(type)) ?? null,
    getSize: (name) => byName.get(name)?.uncompressedSize ?? 0,
  };
}

export async function loadBook(url: string): Promise<FoliateBook> {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`GET ${url} failed: ${res.status}`);
  const file = await res.blob();
  const format = sniffFormat(new Uint8Array(await file.slice(0, 68).arrayBuffer()));

  if (format === "epub") {
    const [{ EPUB }, loader] = await Promise.all([
      import("foliate-js/epub.js"),
      makeZipLoader(file),
    ]);
    return new EPUB(loader).init();
  }
  if (format === "mobi") {
    const [{ MOBI }, { unzlibSync }] = await Promise.all([
      import("foliate-js/mobi.js"),
      import("foliate-js/vendor/fflate.js"),
    ]);
    return new MOBI({ unzlib: unzlibSync }).open(file);
  }
  throw new Error("This file is not an EPUB, MOBI or AZW3 book.");
}
