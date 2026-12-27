// Mirrors internal/reader's JSON shapes exactly (catalog.go's Book,
// progress.go's BookProgress, server.go's BookWithProgress) — keep these two
// in sync by hand when either side changes.

/** @public mirrors catalog.go's Book.Format — kept exported as part of this module's public shape even though only used structurally today. */
export type BookFormat = "epub" | "pdf" | "mobi" | "azw3";

export interface Book {
  id: string;
  /** Groups a title's formats: "{platform}/{filename without extension}". */
  book_key: string;
  title: string;
  authors?: string[];
  publisher?: string;
  platform: string;
  format: BookFormat;
  size_bytes: number;
  mod_time: string;
  downloaded_at?: string;
}

/** @public mirrors progress.go's BookProgress — kept exported as part of this module's public shape even though only used structurally today. */
export interface BookProgress {
  format: BookFormat;
  location?: string;
  /** How far through the file `location` is, 0–1. */
  fraction?: number;
  /** The chapter `location` is in, when the book names it. */
  chapter?: string;
  /** Estimated reading time left in that chapter. */
  chapter_minutes_left?: number;
  updated_at?: string;
  opened_at?: string;
}

export interface BookWithProgress extends Book {
  progress?: BookProgress;
  /** When the Book (all its files) was marked Finished, RFC 3339 (ADR-0009). */
  finished?: string;
}

/** Mirrors settings.go's Typography — how reflowable books are laid out. */
export interface Typography {
  font: "publisher" | "serif" | "sans";
  /** Percent of the book's base size. */
  font_size: number;
  line_height: number;
  margins: "narrow" | "normal" | "wide";
  justify: boolean;
  flow: "paginated" | "scrolled";
  spread: "auto" | "single";
  /** "auto" follows the app's light/dark mode. */
  theme: "auto" | "light" | "sepia" | "dark";
}

/** Mirrors settings.go's PDFView — how one PDF is shown. */
export interface PDFView {
  /** "width"/"page" follow the window; "custom" uses scale. */
  fit: "width" | "page" | "custom";
  scale: number;
  layout: "paged" | "scroll";
  /** Keep the pages as printed rather than following a dark or sepia theme. */
  original_colors?: boolean;
}

/** Mirrors settings.go's Settings.Language — the Interface Language choice. */
export type LanguagePreference = "auto" | "en" | "pt-BR";

/** Mirrors settings.go's Settings (reader-settings.json). */
export interface ReaderSettings {
  typography: Typography;
  /** Missing from a server older than the setting: treated as "auto". */
  language?: LanguagePreference;
  /** Each PDF's own view, keyed by book ID. */
  pdf?: Record<string, PDFView>;
  /** The Vault Folder Notebooks are written to; absent when they're off. */
  vault_dir?: string;
  /** The Shelf's remembered sort and grouping; absent from older servers. */
  shelf?: ShelfView;
}

/** Mirrors settings.go's ShelfView. Filters and search aren't remembered. */
export interface ShelfView {
  sort: "recent" | "title" | "author" | "added";
  group: "none" | "platform";
}

/** Mirrors vault.go's notebookView: a Book's Notebook and its vault copy. */
export interface NotebookView {
  /** The whole Notebook, as "Copy Markdown" and "Download .md" give it. */
  markdown: string;
  filename: string;
  /** Highlights in the Notebook, across all the Book's files. */
  highlights: number;
  vault: {
    /** The Vault Folder, "" when Notebooks are off. */
    dir: string;
    /** The app can show a native folder chooser (the desktop app). */
    can_pick: boolean;
    /** Where the Notebook is, relative to the Vault Folder. */
    path?: string;
    /** Why the last write of the Notebook failed. */
    error?: string;
  };
}

/** Mirrors annotations.go's Annotation — a bookmark or highlight in one file. */
export interface Annotation {
  id: string;
  kind: "bookmark" | "highlight";
  /** EPUB CFI (a range for highlights), or a PDF page number. */
  location: string;
  text?: string;
  note?: string;
  color?: HighlightColor;
  chapter?: string;
  /** A PDF highlight's boxes, as fractions of its page (annotations.go's Rect). */
  rects?: PageRect[];
  created_at: string;
  updated_at: string;
}

export interface PageRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export type HighlightColor = "yellow" | "green" | "blue" | "pink";
