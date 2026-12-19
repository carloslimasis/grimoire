// A book without a real cover (no declared EPUB cover, or a PDF whose
// client-side thumbnail hasn't rendered yet — see BookCover) gets a
// gradient-plus-title placeholder instead of a flat gray box. The gradient
// is picked deterministically from the title so the same book always shows
// the same "cover" across renders and sessions, without persisting
// anything new server-side.
const GRADIENTS: ReadonlyArray<readonly [string, string]> = [
  ["#5b3a8e", "#241c14"], // arcane
  ["#b4842a", "#3a2410"], // gold
  ["#6e4a2e", "#241c14"], // warm brown
  ["#3a2f6b", "#171008"], // deep purple
];

export function gradientForTitle(title: string): readonly [string, string] {
  let hash = 0;
  for (let i = 0; i < title.length; i++) {
    hash = (hash * 31 + title.charCodeAt(i)) | 0;
  }
  return GRADIENTS[Math.abs(hash) % GRADIENTS.length];
}
