# ADR 0002 — Sidecar JSON for Edition metadata

**Status:** Accepted

## Context

Sync needs to know whether a book already on disk represents the current Edition on its Platform. Without that signal, grimoire can either re-download every book on every Sync (wasteful, slow, and a path to IP bans) or, as it does today, skip any book whose file exists (silently misses Manning updates).

The Edition signal supplied by Manning is a `lastUpdated` timestamp on the licenses-API response. Grimoire needs to persist the timestamp it last observed for each book so the next Sync can compare and re-download when newer.

## Decision

Store one **Sidecar** JSON file per book, inside a hidden `.grimoire/` subdirectory of each Platform's Local Library directory:

```
~/Books/grimoire/manning/
  .grimoire/
    Designing_Data-Intensive_Applications.epub.json
    100_Go_Mistakes_and_How_to_Avoid_Them.epub.json
  Designing_Data-Intensive_Applications.epub
  100_Go_Mistakes_and_How_to_Avoid_Them.epub
```

Each Sidecar contains:

```json
{
  "platform": "manning",
  "book_id": "999",
  "format": "epub",
  "edition_signal": "2025-04-12T14:23:01Z",
  "downloaded_at": "2026-06-26T03:00:00Z"
}
```

Only Platforms that actually expose an Edition signal write Sidecars. Manning does today; Pragprog/Casa do Código/Humble Bundle do not, so their Library directories never get a `.grimoire/` subdir.

## Alternatives considered

- **Visible sidecar adjacent to the book** (`Title.epub.grimoire.json` next to `Title.epub`) — survives renames of the book file but pollutes the user-facing directory listing. The user reads books by opening the Library folder; clutter there has a real ergonomic cost.

- **Central index file** (`~/Books/grimoire/.grimoire/index.json` mapping platform+book_id → signal) — discoverable in one file but a single point of corruption: a bad write kills metadata for every book at once. Also forces locking when both an interactive Sync and a Scheduled Sync run concurrently. Sidecars isolate damage to one book (which the next Sync self-heals by re-downloading) and need no cross-process coordination.

- **Filesystem mtime as the signal** — zero extra files, but any tool that touches the file (cp, rsync, syncthing, backup software, even some EPUB readers) can reset mtime. Not robust outside grimoire's exclusive control of the Library.

- **Extended attributes (xattr)** — invisible to ls, no separate file, but not portable: APIs differ across Linux/macOS/Windows and several filesystems (FAT, exFAT on removable drives) don't support them. Conflicts with grimoire's commitment to cross-platform support.

## Consequences

- A Sync may write up to one Sidecar per downloaded book. File count in the Local Library roughly doubles for Platforms with Edition tracking; disk footprint is negligible (~200 bytes per Sidecar).
- Sidecar loss (manual deletion, missing on a clean install, corruption) is treated as "Edition unknown" → next Sync re-downloads the book and rewrites the Sidecar. The feature is self-healing.
- If the user moves only a few book files out of a Platform directory (e.g., picks 3 books to copy to a tablet), the Sidecars don't follow. The Library on the source machine remains consistent; on a destination without grimoire, the orphaned book is just a file like any other.
- Adding Edition tracking to another Platform later requires no schema migration: that Platform's package simply starts writing Sidecars, and Sync starts honouring them. Existing Platforms without Sidecars keep their current "skip if exists" semantics.
