# Assets

Where the Reader's artwork comes from. The code's MIT licence covers it too.
Every AI-generated image that ships is listed here with its tool, date and
prompt (ROADMAP item 10; prompts and rules in [`art/PROMPTS.md`](art/PROMPTS.md)).

## Illustrations (2026-12-20)

Generated with **Google Nano Banana** in the Gemini app, one chat per piece,
from the prompts in the table below (each one: the style anchor, the piece,
the "do not include" list, and the aspect ratio stated up front). **A** was
generated first; B–E were generated with A attached as the reference for the
grimoire, its sigil and the painting style. The untouched originals are in
`assets/art/source/`; `web/scripts/export-art.mjs` derives the shipped files.

| Piece | Original | Ships as | Where |
|---|---|---|---|
| A — motif study | `A-motif.jpeg` (2048×2048) | — (reference) | The app icon is redrawn by hand from it: `desktop/build/appicon.svg` |
| B — empty shelves | `B-empty-shelves.jpeg` (2688×1512) | `web/public/art/empty-shelves-{1344,2688}.webp` | The empty Shelf |
| C — the open grimoire | `C-open-grimoire.jpeg` (2304×1728) | `web/public/art/open-grimoire-{640,1280}.webp` | The About window |
| D — rising pages | `D-rising-pages.jpeg` (2688×1512) | — (not shipped) | Meant for the loading screen, which kept the Opening's own scene |
| E — endless library | `E-banner.jpeg` (2986×1280) | `docs/art/banner-2000.webp` (cropped to 3:1) | README |

**Prompts.** The style anchor and the "do not include" list are the ones in
`art/PROMPTS.md` §1–2. The piece descriptions as sent:

- **A** — "Square image, aspect ratio 1:1. … A single ancient grimoire seen
  straight from the front, perfectly centred, closed, standing upright, thick
  dark-brown leather cover with brass corner guards. In the middle of the
  cover, a glowing violet sigil, drawn with clean even lines: a circle, and
  inside it a tall vertical diamond shape (a rhombus) whose top and bottom
  points touch the circle, and one small solid dot in the exact centre of the
  diamond. Nothing else in the sigil … Bold readable silhouette, plain dark
  background, soft rim light."
- **B** — "Landscape image, aspect ratio 16:9 … A quiet alcove of an ancient
  library at night, tall carved oak shelves that are almost entirely empty,
  the same closed grimoire with its softly glowing violet sigil resting on a
  wooden reading lectern in the centre, a shaft of moonlight through a tall
  arched window, dust motes in the air … lower third dark and calm."
- **C** — "Landscape image, aspect ratio 4:3 … A scholar's carved oak desk by
  candlelight, the same grimoire lies open in the centre, its blank parchment
  pages lifting and turning on their own, faint violet light rising from the
  open pages like mist, an inkwell with a quill, a brass armillary sphere, a
  lit candle and a stack of old leather books around it."
- **D** — "Landscape image, aspect ratio 16:9 … loose blank parchment pages
  spiral upward in a slow vortex above an open grimoire resting on a stone
  pedestal, violet arcane glow and mist at the centre of the spiral."
- **E** — "Ultra-wide landscape image, aspect ratio 21:9 … A vast vaulted
  library with tall shelves full of old books receding into darkness, seen
  down a long central aisle, the same grimoire floating above a stone pedestal
  far down the aisle in the centre, glowing as the single violet light source."

## The Opening

`web/public/opening/tome.webp` (1920×1200), the painted scene of the Opening,
was generated with Google Gemini for the moodboard and converted to WebP in
#89. Its cover carries the painted "grimoire" wordmark on purpose.

## App icon

`desktop/build/appicon.svg` is drawn by hand (no AI), after piece A;
`appicon.png` is rendered from it (see `desktop/build/README.md`).

## Fonts

`web/public/fonts/`: Fraunces and IBM Plex Sans, both under the SIL Open
Font License 1.1.
