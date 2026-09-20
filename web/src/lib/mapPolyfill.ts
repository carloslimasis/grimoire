// pdfjs-dist 6.3.289 (react-pdf@11's pinned version) uses
// `Map.prototype.getOrInsertComputed` / `getOrInsert` throughout its core
// rendering path (canvas rendering, editors, filters, patterns,
// annotations — not an edge case). Those are a TC39 Map/WeakMap
// convenience-methods proposal that real, current browsers don't ship
// natively yet: verified against actual Chromium 141 — not a sandbox-only
// gap — where `Map.prototype.getOrInsertComputed` is `undefined` and every
// PDF render throws `TypeError: ...getOrInsertComputed is not a function`
// with no polyfill in place.
//
// This is a minimal, spec-shaped polyfill (safe no-op once browsers ship
// the real thing, since it only defines the method when missing) rather
// than pinning to an older pdfjs-dist — keeps the latest (patched) pdf.js
// instead of trading one compatibility problem for an unknown older one.
// Imported for its side effect only, before any pdf.js code runs, by both
// PdfReaderPage.tsx and lib/pdfThumbnail.ts.
function polyfillGetOrInsert(proto: Map<unknown, unknown> | WeakMap<object, unknown>) {
  const target = proto as unknown as {
    has(key: unknown): boolean;
    get(key: unknown): unknown;
    set(key: unknown, value: unknown): unknown;
    getOrInsert?(key: unknown, value: unknown): unknown;
    getOrInsertComputed?(key: unknown, callback: (key: unknown) => unknown): unknown;
  };

  target.getOrInsert ??= function (this: typeof target, key, value) {
    if (this.has(key)) return this.get(key);
    this.set(key, value);
    return value;
  };

  target.getOrInsertComputed ??= function (this: typeof target, key, callback) {
    if (this.has(key)) return this.get(key);
    const value = callback(key);
    this.set(key, value);
    return value;
  };
}

polyfillGetOrInsert(Map.prototype);
polyfillGetOrInsert(WeakMap.prototype);
