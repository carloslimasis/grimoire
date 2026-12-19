# ADR 0008 — Annotations reach Obsidian as a one-way copy written into the vault

**Status:** Accepted (grill-with-docs session, 2026-12-19)

The Reader stays the owner of every **Annotation** (`reader-annotations.json`,
ADR-0003). To use them in Obsidian, the Reader writes a generated Markdown file
per **Book** straight into a folder inside the user's vault — Obsidian is just a
directory of `.md` files, so no plugin, token or running Obsidian is needed, and
whatever syncs the vault (iCloud, in the author's case) carries the files along.
The copy is **one-way**: editing a generated file in Obsidian never flows back
into the Reader. One file per Book, not per format, because in Obsidian the
unit of thought is the book; the `.epub` and `.pdf` annotations of the same Book
land in the same file.

Inside a Notebook the Reader rewrites only the region between
`%% grimoire:start %%` and `%% grimoire:end %%` (Obsidian comments, hidden when
reading); everything outside it is the user's and is preserved. Without an
intact pair of markers the Reader refuses to write rather than risk the user's
text, and it never deletes a file from the vault. A file is a Notebook only if
its frontmatter carries the Reader's `grimoire_book` property: the Reader finds
it by that property anywhere under the Vault Folder (so the user may rename or
move it there), never edits a file it did not create, and after creation
touches only its own frontmatter keys. A failed vault write never fails or
undoes the annotation save; it is reported in the Reader and retried.

## Considered Options

- **Two-way sync** — rejected: merging Markdown edited by hand back into
  structured annotations is the most fragile part of any design, and the
  annotations file is treated as precious (never reset, ADR-0003 / #79).
- **Vault as the source of truth** — rejected: ties the Reader to Obsidian and
  to parsing Markdown on every open.
- **Obsidian Local REST API plugin / `obsidian://` URIs** — rejected: both need
  Obsidian running (the plugin also a token), and URIs are poor at updating an
  existing note.
- **Reader owns the whole file / writes it once** — rejected: the first forces
  the user's thinking into a separate note; the second lets the vault go stale.
- **One file per format** — rejected: faithful to the data model (annotations
  belong to a file) but foreign to how a vault is organised.

## Consequences

- The Reader now writes outside its config directory, into a user-chosen folder
  — the first time it writes anywhere but its own bookkeeping.
- Each highlight's block ID is its annotation ID and the frontmatter names the
  Book, so a later link back into the Reader (a URL scheme, out of the first
  cut) can resolve file and location from the Reader's own data, with no
  rewrite of the vault.
