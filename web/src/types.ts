// Mirrors internal/reader's JSON shapes exactly (catalog.go's Book,
// progress.go's BookProgress, server.go's BookWithProgress) — keep these two
// in sync by hand when either side changes.

export type BookFormat = "epub" | "pdf";

export interface Book {
  id: string;
  title: string;
  platform: string;
  format: BookFormat;
  size_bytes: number;
  mod_time: string;
  downloaded_at?: string;
}

export interface BookProgress {
  format: BookFormat;
  location?: string;
  updated_at?: string;
  opened_at?: string;
}

export interface BookWithProgress extends Book {
  progress?: BookProgress;
}
