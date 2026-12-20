# ADR 0009 — Finished belongs to the Book, and is stored, not derived

**Status:** Accepted (grill-with-docs session, 2026-12-19)

Reading progress and **Annotations** belong to a file, because a location only
means something in the format it was taken in (ADR-0003). **Finished** does not:
it belongs to the **Book**, keyed by the Book, not by a file. Finishing any one
of a Book's formats finishes the Book, and a Finished Book leaves Continue
reading as a whole. That is how readers think ("I read that book"), and it keeps
a Book with an unread second format from lingering in Continue reading forever.

The state is stored rather than computed from progress. The Reader sets it when
the reader reaches the last page, with an undo, or the user sets it by hand. It
stays until the user unmarks it, so rereading a Finished Book keeps it Finished.
A Notebook carries it as the `finished` frontmatter key (ADR-0008).

## Considered Options

- **Per file, like progress**: rejected. A Book read as EPUB would stay in
  Continue reading because of its half-read PDF, and "Finished" would need
  merging rules wherever a Book is shown.
- **Derived from progress (fraction ≈ 1)**: rejected. It can't be set or
  cleared by hand, it flips back on a reread, and it misreads someone who only
  jumped to the last page to look.
