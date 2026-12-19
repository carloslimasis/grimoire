// Builds a small, real library (one EPUB, one PDF) for the e2e suite to run
// against — not committed as binary blobs, built fresh each run, mirroring
// this project's own internal/reader/cover_test.go convention of
// hand-building fixtures in-test rather than checking in zip/PDF files.
import { execFileSync } from "node:child_process";
import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { PDFDocument, PDFHexString, PDFName, type PDFPage, StandardFonts } from "pdf-lib";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const FIXTURES_ROOT = path.join(__dirname, ".fixtures");
export const LIBRARY_DIR = path.join(FIXTURES_ROOT, "library");
export const CONFIG_DIR = path.join(FIXTURES_ROOT, "config");

// A 1x1 transparent PNG — just needs to be a real, decodable image so the
// EPUB cover round-trip (extraction, content-type, <img> rendering) is
// genuine rather than a stub.
const COVER_PNG_BASE64 =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=";

const EPUB_PLATFORM = "manning";
const EPUB_FILENAME = "The_Hidden_Passage.epub";
export const EPUB_TITLE = "The Hidden Passage";
// Declared in the OPF: the Shelf shows it (internal/reader/metadata.go).
export const EPUB_AUTHOR = "Ada Quill";
export const EPUB_ID = `${EPUB_PLATFORM}/${EPUB_FILENAME}`;

const PDF_PLATFORM = "leanpub";
const PDF_FILENAME = "The_Midnight_Ledger.pdf";
export const PDF_TITLE = "The Midnight Ledger";
export const PDF_ID = `${PDF_PLATFORM}/${PDF_FILENAME}`;

// Chapter two is long enough to span several pages, so the resize test can
// sit mid-chapter, where epub.js's re-layout drift is actually observable.
const STAIRWAY_PARAGRAPHS = Array.from(
  { length: 40 },
  (_, i) =>
    `  <p>Step ${i + 1}: the stairway kept turning downward, each stone worn smooth in the middle by feet that had passed long before hers, and the lantern threw her shadow ahead of her onto the curving wall.</p>`,
).join("\n");

function buildEPUB(destPath: string) {
  const staging = path.join(FIXTURES_ROOT, "epub-staging");
  rmSync(staging, { recursive: true, force: true });
  mkdirSync(path.join(staging, "META-INF"), { recursive: true });
  mkdirSync(path.join(staging, "OEBPS", "images"), { recursive: true });

  writeFileSync(path.join(staging, "mimetype"), "application/epub+zip");

  writeFileSync(
    path.join(staging, "META-INF", "container.xml"),
    `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
  );

  writeFileSync(
    path.join(staging, "OEBPS", "content.opf"),
    `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="BookId">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="BookId">grimoire-e2e-hidden-passage</dc:identifier>
    <dc:title>${EPUB_TITLE}</dc:title>
    <dc:creator>${EPUB_AUTHOR}</dc:creator>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="chapter1" href="chapter1.xhtml" media-type="application/xhtml+xml"/>
    <item id="chapter2" href="chapter2.xhtml" media-type="application/xhtml+xml"/>
    <item id="cover-img" href="images/cover.png" media-type="image/png" properties="cover-image"/>
  </manifest>
  <spine>
    <itemref idref="chapter1"/>
    <itemref idref="chapter2"/>
  </spine>
</package>`,
  );

  writeFileSync(
    path.join(staging, "OEBPS", "nav.xhtml"),
    `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>Table of Contents</title></head>
<body>
  <nav epub:type="toc">
    <ol>
      <li><a href="chapter1.xhtml">Chapter One</a></li>
      <li><a href="chapter2.xhtml">Chapter Two</a></li>
    </ol>
  </nav>
</body>
</html>`,
  );

  // The inline <script> stands in for a malicious book: the server's CSP must
  // stop it from running (foliate-js renders sections in a same-origin iframe
  // that has to allow scripts, so nothing else would).
  //
  // The cross-chapter link and the code listing exercise what programming
  // books need: links must be clickable (nothing may cover the iframe), and a
  // long code line with publisher-style inline colours must wrap inside the
  // column and pick up the reader's own code colours.
  //
  // The phrase "hidden passage" deliberately appears twice — once in the
  // heading, once in the body — so the in-book search e2e test exercises a
  // real multi-match result list rather than a single lucky hit.
  writeFileSync(
    path.join(staging, "OEBPS", "chapter1.xhtml"),
    `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>Chapter One</title></head>
<body>
  <h1>The Hidden Passage</h1>
  <p>Mira had walked these library halls a hundred times before she noticed the gap in the shelving.<a epub:type="noteref" href="#note1"><sup>1</sup></a></p>
  <img src="images/cover.png" alt="A map of the cellar" style="width: 96px; height: 64px"/>
  <p>Deep behind the old bookshelf, she found a hidden passage that led down into the cellar, dust swirling in the lantern light.</p>
  <p>Read on in <a href="chapter2.xhtml">the next chapter</a>.</p>
  <script>top.__grimoireBookScriptRan = true;</script>
  <pre style="background:#eeeeee;color:#333333;line-height:2">const lantern = { fuel: 0.75, wick: "braided-cotton", lit: true, owner: "Mira", lastRefilledAt: "the-night-before-the-cellar-was-found" };</pre>
  <aside epub:type="footnote" id="note1"><p>The shelving had been moved in the spring renovation.</p></aside>
</body>
</html>`,
  );

  writeFileSync(
    path.join(staging, "OEBPS", "chapter2.xhtml"),
    `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Chapter Two</title></head>
<body>
  <h1>What Waited Below</h1>
  <p>The cellar air was cold and smelled of old paper, and somewhere further down a lantern still burned.</p>
${STAIRWAY_PARAGRAPHS}
</body>
</html>`,
  );

  writeFileSync(
    path.join(staging, "OEBPS", "images", "cover.png"),
    Buffer.from(COVER_PNG_BASE64, "base64"),
  );

  mkdirSync(path.dirname(destPath), { recursive: true });
  rmSync(destPath, { force: true });
  // mimetype must be the first entry and stored uncompressed per the EPUB
  // OCF spec; real-world EPUB tooling (and our own Go fixtures) follow this
  // even though the server's own zip reader doesn't require it.
  execFileSync("zip", ["-X", "-q", "-0", destPath, "mimetype"], { cwd: staging });
  execFileSync("zip", ["-X", "-q", "-r", destPath, "META-INF", "OEBPS"], { cwd: staging });
}

// pdf-lib has no bookmarks API, so the outline (the PDF reader's table of
// contents) is built from the raw PDF objects: an /Outlines dictionary
// whose items form a linked list, each pointing at its page.
function addOutline(doc: PDFDocument, entries: [string, PDFPage][]) {
  const { context } = doc;
  const outlinesRef = context.nextRef();
  const refs = entries.map(() => context.nextRef());
  entries.forEach(([title, page], i) => {
    context.assign(
      refs[i],
      context.obj({
        Title: PDFHexString.fromText(title),
        Parent: outlinesRef,
        Dest: [page.ref, "XYZ", null, null, null],
        ...(i > 0 ? { Prev: refs[i - 1] } : {}),
        ...(i < refs.length - 1 ? { Next: refs[i + 1] } : {}),
      }),
    );
  });
  context.assign(
    outlinesRef,
    context.obj({ Type: "Outlines", First: refs[0], Last: refs.at(-1), Count: refs.length }),
  );
  doc.catalog.set(PDFName.of("Outlines"), outlinesRef);
}

async function buildPDF(destPath: string) {
  const doc = await PDFDocument.create();
  const font = await doc.embedFont(StandardFonts.Helvetica);
  const bold = await doc.embedFont(StandardFonts.HelveticaBold);

  const page1 = doc.addPage([400, 500]);
  page1.drawText("The Midnight Ledger", { x: 40, y: 450, size: 20, font: bold });
  page1.drawText("Chapter One", { x: 40, y: 410, size: 14, font });
  page1.drawText("Behind the counter, under a loose floorboard, sat the midnight ledger no one", {
    x: 40,
    y: 370,
    size: 11,
    font,
  });
  page1.drawText("was ever meant to find.", { x: 40, y: 354, size: 11, font });

  const page2 = doc.addPage([400, 500]);
  page2.drawText("Chapter Two", { x: 40, y: 450, size: 14, font: bold });
  page2.drawText("The numbers in the ledger never balanced the same way twice,", {
    x: 40,
    y: 410,
    size: 11,
    font,
  });
  page2.drawText("and that was exactly the point.", { x: 40, y: 394, size: 11, font });

  addOutline(doc, [
    ["Chapter One", page1],
    ["Chapter Two", page2],
  ]);

  const bytes = await doc.save();
  mkdirSync(path.dirname(destPath), { recursive: true });
  writeFileSync(destPath, bytes);
}

export async function buildFixtures(): Promise<void> {
  rmSync(FIXTURES_ROOT, { recursive: true, force: true });
  mkdirSync(LIBRARY_DIR, { recursive: true });
  mkdirSync(CONFIG_DIR, { recursive: true });

  buildEPUB(path.join(LIBRARY_DIR, EPUB_PLATFORM, EPUB_FILENAME));
  await buildPDF(path.join(LIBRARY_DIR, PDF_PLATFORM, PDF_FILENAME));

  rmSync(path.join(FIXTURES_ROOT, "epub-staging"), { recursive: true, force: true });
}

if (import.meta.url === `file://${process.argv[1]}`) {
  buildFixtures().then(
    () => console.log(`e2e fixtures built in ${FIXTURES_ROOT}`),
    (err) => {
      console.error(err);
      process.exitCode = 1;
    },
  );
}
