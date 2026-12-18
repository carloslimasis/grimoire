// Mirrors internal/reader's JSON shapes exactly (catalog.go's Book,
// progress.go's BookProgress, server.go's BookWithProgress) — keep these two
// in sync by hand when either side changes.

/** @public mirrors catalog.go's Book.Format — kept exported as part of this module's public shape even though only used structurally today. */
export type BookFormat = "epub" | "pdf" | "mobi" | "azw3";

export interface Book {
  id: string;
  title: string;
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
  updated_at?: string;
  opened_at?: string;
}

export interface BookWithProgress extends Book {
  progress?: BookProgress;
}
