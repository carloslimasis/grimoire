import type { PDFDocumentProxy } from "pdfjs-dist";

// Unlike epub.js (M5), pdf.js/react-pdf has no built-in whole-document
// search — this hand-rolls the same "good enough" substring approach the
// plan called for: pull each page's text via getTextContent(), search it,
// jump by page number on a result click.

export interface PdfSearchMatch {
  pageNumber: number;
  excerpt: string;
}

const EXCERPT_CONTEXT = 40;

export async function searchPdf(doc: PDFDocumentProxy, query: string): Promise<PdfSearchMatch[]> {
  const trimmed = query.trim();
  if (!trimmed) return [];
  const needle = trimmed.toLowerCase();

  const pageNumbers = Array.from({ length: doc.numPages }, (_, i) => i + 1);
  const perPage = await Promise.all(
    pageNumbers.map(async (pageNumber): Promise<PdfSearchMatch[]> => {
      const page = await doc.getPage(pageNumber);
      const content = await page.getTextContent();
      const text = content.items.map((item) => ("str" in item ? item.str : "")).join(" ");
      const haystack = text.toLowerCase();

      const matches: PdfSearchMatch[] = [];
      let pos = haystack.indexOf(needle);
      while (pos !== -1) {
        const start = Math.max(0, pos - EXCERPT_CONTEXT);
        const end = Math.min(text.length, pos + needle.length + EXCERPT_CONTEXT);
        matches.push({ pageNumber, excerpt: text.slice(start, end) });
        pos = haystack.indexOf(needle, pos + needle.length);
      }
      return matches;
    }),
  );
  return perPage.flat();
}
