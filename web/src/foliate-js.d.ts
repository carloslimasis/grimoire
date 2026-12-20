// Hand-written types for the parts of foliate-js the Reader uses. foliate-js
// ships plain ES modules with no TypeScript declarations; these mirror its
// README ("The Main Interface for Books", "The Renderers") at the pinned
// commit in package.json. Keep them narrow — only what we call.

declare module "foliate-js/view.js" {
  export interface TOCItem {
    label: string;
    href: string;
    subitems?: TOCItem[] | null;
  }

  type LanguageMap = string | Record<string, string>;
  type Contributor = string | { name?: LanguageMap } | Array<string | { name?: LanguageMap }>;

  export interface FoliateBook {
    sections: unknown[];
    toc?: TOCItem[];
    dir?: string;
    metadata?: {
      title?: LanguageMap;
      author?: Contributor;
      publisher?: Contributor;
      language?: string | string[];
    };
  }

  export interface RelocateDetail {
    cfi: string;
    /** Reading progress through the whole book, 0–1. */
    fraction?: number;
    tocItem?: { label?: string; href?: string } | null;
    /** The visible range of the current section. */
    range?: Range;
    /** Estimated reading time left, in minutes (progress.js's SectionProgress). */
    time?: { section: number; total: number };
  }

  export interface SearchExcerpt {
    pre: string;
    match: string;
    post: string;
  }

  export type SearchYield =
    | "done"
    | { progress: number }
    | { label: string; subitems: { cfi: string; excerpt: SearchExcerpt }[] };

  export interface Renderer extends HTMLElement {
    setStyles(styles: string | [string, string]): void;
    getContents(): { doc: Document; index: number }[];
    next(): Promise<void>;
    prev(): Promise<void>;
    goTo(target: unknown): Promise<void>;
  }

  export class View extends HTMLElement {
    book: FoliateBook;
    renderer: Renderer;
    lastLocation: RelocateDetail | null;
    /** Back/forward stack. Replaceable: foliate reads this.history on each use. */
    history: EventTarget;
    /** What a goTo target (href, CFI, {fraction}, section index) points to. */
    resolveNavigation(target: unknown): { index: number } | undefined;
    goToFraction(fraction: number): Promise<void>;
    /** Where each section starts in the book, 0–1. */
    getSectionFractions(): number[];
    open(book: FoliateBook): Promise<void>;
    init(opts: { lastLocation?: string | null; showTextStart?: boolean }): Promise<void>;
    close(): void;
    goTo(target: string | number): Promise<void>;
    goLeft(): Promise<void>;
    goRight(): Promise<void>;
    prev(distance?: number): Promise<void>;
    next(distance?: number): Promise<void>;
    search(opts: { query: string }): AsyncGenerator<SearchYield>;
    clearSearch(): void;
    getCFI(index: number, range: Range): string;
    /** Draws an annotation, through a "draw-annotation" event, where its CFI is. */
    // Extra fields (e.g. a colour) are passed back in "draw-annotation".
    addAnnotation(
      annotation: { value: string; [extra: string]: unknown },
      remove?: boolean,
    ): Promise<unknown>;
    deleteAnnotation(annotation: { value: string }): Promise<unknown>;
  }
}

declare module "foliate-js/epub.js" {
  import type { FoliateBook } from "foliate-js/view.js";

  export interface ZipLoader {
    entries: { filename: string }[];
    loadText(name: string): Promise<string | null> | string | null;
    loadBlob(name: string, type?: string): Promise<Blob | null> | Blob | null;
    getSize(name: string): number;
  }

  export class EPUB {
    constructor(loader: ZipLoader);
    init(): Promise<FoliateBook>;
  }
}

declare module "foliate-js/mobi.js" {
  import type { FoliateBook } from "foliate-js/view.js";

  export function isMOBI(file: Blob): Promise<boolean>;
  export class MOBI {
    constructor(opts: { unzlib: (data: Uint8Array) => Uint8Array });
    open(file: Blob): Promise<FoliateBook>;
  }
}

declare module "foliate-js/vendor/zip.js" {
  interface Entry {
    filename: string;
    uncompressedSize: number;
    getData<T>(writer: Writer<T>): Promise<T>;
  }
  interface Writer<T> {
    readonly __result?: T;
  }
  export function configure(opts: { useWebWorkers: boolean }): void;
  export class BlobReader {
    constructor(blob: Blob);
  }
  export class TextWriter implements Writer<string> {}
  export class BlobWriter implements Writer<Blob> {
    constructor(type?: string);
  }
  export class ZipReader {
    constructor(reader: BlobReader);
    getEntries(): Promise<Entry[]>;
  }
}

declare module "foliate-js/vendor/fflate.js" {
  export function unzlibSync(data: Uint8Array): Uint8Array;
}

declare module "foliate-js/footnotes.js" {
  import type { FoliateBook, View } from "foliate-js/view.js";

  /** Fired with the footnote's own <foliate-view>, before it renders. */
  export interface FootnoteBeforeRenderDetail {
    view: View;
  }
  export interface FootnoteRenderDetail {
    view: View;
    href: string;
    type: string | null;
  }

  /**
   * Turns a click on a note reference into a small view of just the note.
   * handle() calls preventDefault() on the view's "link" event when the link
   * is a note reference, so the main view doesn't navigate.
   */
  export class FootnoteHandler extends EventTarget {
    detectFootnotes: boolean;
    handle(book: FoliateBook, e: Event): Promise<void> | undefined;
  }
}

declare module "foliate-js/epubcfi.js" {
  /** Orders two CFIs (ranges by start, then end): negative, zero or positive. */
  export function compare(a: string, b: string): number;
  /** A range CFI's start (or end) point as a plain CFI. */
  export function collapse(cfi: string, toEnd?: boolean): string;
}

declare module "foliate-js/overlayer.js" {
  type Rect = { left: number; top: number; width: number; height: number };
  // Declares foliate-js's own class as it ships; only the drawing helper we
  // pass to "draw-annotation" is typed.
  // biome-ignore lint/complexity/noStaticOnlyClass: mirrors the library's API
  export class Overlayer {
    static highlight(rects: Rect[], options?: { color?: string }): SVGElement;
  }
}
