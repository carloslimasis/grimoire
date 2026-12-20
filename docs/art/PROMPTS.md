# Grimoire Reader — illustration prompt pack

Prompts for the AI-generated illustrations decided in
[ROADMAP item 10](../ROADMAP.md#10-desktop-reader-grimoire-reader-). The art is
the Reader's brand moment: it appears **only** in the Shelf's empty state, the
About window, the loading screen and README/release pages — never behind book
covers or while reading.

Rules (from the design session):

- **Original, genre-only.** Painterly epic fantasy. Never mention *Magic: The
  Gathering*, any card game, set, character or artist name in a prompt; never
  accept an output with card frames, mana-like symbols, text boxes or
  recognisable characters.
- **No text in the image.** Titles and UI copy are rendered by the app.
- **Provenance.** For every image that ships, record the tool, model/version,
  date and the exact final prompt in `docs/ASSETS.md`.

## 1. Style anchor (prepend to every prompt)

> Epic fantasy oil painting, visible painterly brushwork, dramatic chiaroscuro,
> warm candlelight and cold moonlight against deep shadow, a single source of
> arcane violet light as the magical accent, muted earthy palette of umber,
> ochre, aged parchment and blue-black with violet highlights, rich material
> detail (old leather, brass, carved oak, dust motes), cinematic composition,
> atmospheric depth, highly detailed, no people in the foreground.

## 2. Negative prompt (or append as "avoid: …")

> text, letters, runes that read as words, logo, watermark, signature, border,
> frame, card frame, card layout, text box, mana symbols, UI elements, modern
> objects, photorealistic 3D render, anime, cartoon, flat vector, oversaturated
> neon, lens flare, cluttered composition

## 3. Pieces

The recurring motif is **the grimoire**: a thick, ancient leather-bound tome
with brass corners and a **glowing violet geometric sigil** on its cover
(simple: a circle holding a tall vertical diamond whose points touch it, and
a dot at the centre). Keep the sigil simple —
the app icon will be vectorised from it.

| # | Piece | Where it ships | Aspect | Min. size |
|---|---|---|---|---|
| A | Motif study | Reference for the app icon (not shipped) | 1:1 | 1024² |
| B | Empty shelves | Shelf empty state | 16:10 | 2560×1600 |
| C | The open grimoire | About window | 4:3 | 1600×1200 |
| D | Rising pages | Loading screen (shown dimmed/blurred) | 16:10 | 2560×1600 |
| E | Endless library | README / release banner | 3:1 | 3000×1000 |

**A — Motif study**
> [style anchor] A single ancient grimoire seen straight from the front,
> centered, closed, standing upright, thick leather cover with brass corner
> guards, a glowing violet geometric sigil (a circle holding a tall vertical diamond
> whose top and bottom points touch it, and a small dot at the centre) embossed in the middle of the cover, bold readable
> silhouette, plain dark background, soft rim light. [negative]

**B — Empty shelves (Shelf empty state)**
> [style anchor] A quiet alcove of an ancient library at night, tall carved oak
> shelves that are almost entirely empty and waiting to be filled, a single
> closed grimoire with a softly glowing violet sigil resting on a reading
> lectern in the centre, a shaft of moonlight through a tall arched window,
> dust motes in the air, calm and inviting mood, generous dark negative space
> in the lower third for UI text. [negative]

**C — The open grimoire (About window)**
> [style anchor] A scholar's oak desk by candlelight, the grimoire lies open,
> its pages lifting and turning on their own, faint violet light rising from
> the open pages like mist, an inkwell, a brass astrolabe and a stack of old
> books around it, intimate close framing. [negative]

**D — Rising pages (loading screen)**
> [style anchor] Loose parchment pages spiralling upward in a slow vortex above
> an open grimoire, violet arcane glow at the centre of the spiral, dark vaulted
> ceiling above, sense of gentle motion, low detail at the edges so the centre
> can sit behind a small progress indicator. [negative]

**E — Endless library (banner)**
> [style anchor] A vast vaulted library with shelves of books receding into
> darkness in every direction, a long central aisle, the grimoire floating
> above a pedestal far down the aisle as the single violet light source,
> sweeping ultra-wide composition, strong horizontal lines. [negative]

## 4. Keeping the set consistent

1. Generate **A** and **B** first and pick the image whose palette and brushwork
   you like best.
2. If the tool supports a **style reference** image (or seed reuse), use that
   chosen image as the reference for C, D and E.
3. Keep the same tool and model version for the whole set.
4. Reject any output with legible text, frames or card-like layout (see rules).

## 5. Hand-off

Drop the chosen originals, untouched, into `assets/art/source/` named
`A-motif` … `E-banner` (keeping the tool's own extension), and record the
tool/model/date/prompt per image in `docs/ASSETS.md`. `web/scripts/export-art.mjs`
then crops and exports the WebP files the app and README use; the app icon
is redrawn by hand from **A** (`desktop/build/appicon.svg`).

Two lessons from the first set: state the aspect ratio in the prompt itself
(chat front-ends without an aspect-ratio setting default to portrait), and
describe the sigil exactly — loose wording drifted into well-known symbols
(a circled A; a triangle with a circle and a line).
