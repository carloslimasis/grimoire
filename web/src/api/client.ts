import type { Place } from "../lib/progressSaver";
import type {
  Annotation,
  BookWithProgress,
  LanguagePreference,
  NotebookView,
  PDFView,
  ReaderSettings,
  ShelfView,
  Typography,
} from "../types";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, init);
  if (!res.ok) {
    throw new Error(`${init?.method ?? "GET"} ${path} failed: ${res.status}`);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

// Book IDs are "{platform-slug}/{filename}" (internal/reader/catalog.go).
// Encode each segment on its own so the "/" between them survives as a
// literal path separator — that's what the Go server's {id...} wildcard
// route expects — while anything unusual inside the filename itself
// (spaces, unicode, "#", "?") is still safely percent-encoded.
function encodeBookID(id: string): string {
  return id.split("/").map(encodeURIComponent).join("/");
}

// The last position saved, while it's on its way: leaving a book sends it and
// opens the Shelf in the same moment, and the Shelf must not list the books
// from before it.
let savingProgress: Promise<unknown> = Promise.resolve();

export async function listBooks(): Promise<BookWithProgress[]> {
  await savingProgress;
  return request<BookWithProgress[]>("/api/books");
}

export function getBook(id: string): Promise<BookWithProgress> {
  return request<BookWithProgress>(`/api/books/${encodeBookID(id)}`);
}

export function fileURL(id: string): string {
  return `/api/books/file/${encodeBookID(id)}`;
}

export function coverURL(id: string): string {
  return `/api/books/cover/${encodeBookID(id)}`;
}

// keepalive lets the request outlive the page that sent it — used when the
// reader is leaving (navigating back to the Shelf, closing the tab) so the
// last page turns aren't lost. place describes the location, for the Shelf.
export function saveProgress(
  id: string,
  location: string,
  { keepalive = false, ...place }: { keepalive?: boolean } & Place = {},
): Promise<void> {
  const saved = request<void>(`/api/books/progress/${encodeBookID(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      location,
      fraction: place.fraction,
      chapter: place.chapter,
      chapter_minutes_left: place.minutesLeft,
    }),
    keepalive,
  });
  savingProgress = saved.catch(() => {});
  return saved;
}

export function markOpened(id: string): Promise<void> {
  return request<void>(`/api/books/opened/${encodeBookID(id)}`, { method: "POST" });
}

/** Marks the Book a file belongs to as Finished, or not (ADR-0009). */
export function setFinished(id: string, finished: boolean): Promise<void> {
  return request<void>(`/api/books/finished/${encodeBookID(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ finished }),
  });
}

export function rescanLibrary(): Promise<{ books: number }> {
  return request<{ books: number }>("/api/rescan", { method: "POST" });
}

export function getSettings(): Promise<ReaderSettings> {
  return request<ReaderSettings>("/api/settings");
}

// Replaces the global typography only; PDF views are saved per book below.
export function saveSettings(settings: { typography: Typography }): Promise<void> {
  return request<void>("/api/settings", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(settings),
  });
}

export function saveShelfView(view: ShelfView): Promise<void> {
  return request<void>("/api/settings/shelf", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(view),
  });
}

export function saveLanguage(language: LanguagePreference): Promise<void> {
  return request<void>("/api/settings/language", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ language }),
  });
}

export function savePdfView(id: string, view: PDFView): Promise<void> {
  return request<void>(`/api/settings/pdf/${encodeBookID(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(view),
  });
}

export function getAnnotations(id: string): Promise<Annotation[]> {
  return request<Annotation[]>(`/api/books/annotations/${encodeBookID(id)}`);
}

// Replaces the file's whole list — the UI sends it after each change.
export function saveAnnotations(
  id: string,
  list: Annotation[],
  { keepalive = false }: { keepalive?: boolean } = {},
): Promise<void> {
  return request<void>(`/api/books/annotations/${encodeBookID(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(list),
    keepalive,
  });
}

// The Book's Notebook (all its files' highlights) as Markdown, and how its
// copy in the Vault Folder stands.
export function getNotebook(id: string): Promise<NotebookView> {
  return request<NotebookView>(`/api/books/notebook/${encodeBookID(id)}`);
}

// Sets the Vault Folder ("" turns Notebooks off); the server brings every
// Notebook up to date before answering.
export function saveVaultDir(dir: string): Promise<void> {
  return request<void>("/api/settings/vault", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ vault_dir: dir }),
  });
}

// Shows the desktop app's folder chooser: the chosen path, "" if cancelled.
export async function pickVaultDir(): Promise<string> {
  const { path } = await request<{ path: string }>("/api/settings/vault/pick", { method: "POST" });
  return path;
}
