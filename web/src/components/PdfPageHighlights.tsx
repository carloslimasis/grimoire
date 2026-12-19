import { HIGHLIGHT_COLORS } from "../lib/annotations";
import type { Annotation } from "../types";

// A PDF page's highlights, drawn from their stored page-fraction boxes over
// the rendered page (so they follow any zoom). A click on one opens it.
export default function PdfPageHighlights({
  highlights,
  onOpen,
}: {
  highlights: Annotation[];
  onOpen: (id: string) => void;
}) {
  if (highlights.length === 0) return null;
  return (
    <div className="pointer-events-none absolute inset-0 z-[3]">
      {highlights.flatMap((a) =>
        (a.rects ?? []).map((r, i) => (
          <button
            // biome-ignore lint/suspicious/noArrayIndexKey: a highlight's boxes are fixed once stored
            key={`${a.id}-${i}`}
            type="button"
            tabIndex={i === 0 ? 0 : -1}
            aria-label={i === 0 ? `Highlight: ${a.text ?? ""}` : undefined}
            aria-hidden={i === 0 ? undefined : true}
            onClick={() => onOpen(a.id)}
            className="pointer-events-auto absolute cursor-pointer rounded-[1px] mix-blend-multiply"
            style={{
              left: `${r.x * 100}%`,
              top: `${r.y * 100}%`,
              width: `${r.w * 100}%`,
              height: `${r.h * 100}%`,
              background: HIGHLIGHT_COLORS[a.color ?? "yellow"],
              opacity: 0.45,
            }}
          />
        )),
      )}
    </div>
  );
}
