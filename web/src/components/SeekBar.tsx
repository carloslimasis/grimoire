import { type KeyboardEvent, type PointerEvent, useRef, useState } from "react";

const clamp = (f: number) => Math.min(1, Math.max(0, f));

// The reading progress bar, as a control (ROADMAP item 12): click or drag to
// move through the book. While the pointer is over it or dragging, a tooltip
// names where it would land; the book moves only on release, since laying a
// book out on every pointer move is too heavy for both engines. Arrow keys
// step by `step`, Page Up/Down by a tenth, Home/End to either end.
export default function SeekBar({
  fraction,
  marks = [],
  label,
  onSeek,
  step,
  ariaLabel,
  track,
  accent,
}: {
  /** Where the reader is, 0–1 (null before the book reports it). */
  fraction: number | null;
  /** Points to tick on the bar (chapter starts), 0–1. */
  marks?: number[];
  /** Names a point on the bar: the chapter or page it falls in. */
  label: (fraction: number) => string;
  onSeek: (fraction: number) => void;
  step: number;
  ariaLabel: string;
  /** The bar's colours: it sits on the page, whose theme can differ from the app's. */
  track: string;
  accent: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const dragRef = useRef<number | null>(null);
  const [drag, setDrag] = useState<number | null>(null);
  const [hover, setHover] = useState<number | null>(null);

  const at = (clientX: number) => {
    const r = ref.current?.getBoundingClientRect();
    return r && r.width > 0 ? clamp((clientX - r.left) / r.width) : 0;
  };
  const setDragging = (f: number | null) => {
    dragRef.current = f;
    setDrag(f);
  };

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture?.(e.pointerId);
    setDragging(at(e.clientX));
  };
  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const f = at(e.clientX);
    if (dragRef.current !== null) setDragging(f);
    else setHover(f);
  };
  const onPointerUp = () => {
    const f = dragRef.current;
    if (f === null) return;
    setDragging(null);
    onSeek(f);
  };
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const here = fraction ?? 0;
    const target =
      e.key === "ArrowRight" || e.key === "ArrowUp"
        ? here + step
        : e.key === "ArrowLeft" || e.key === "ArrowDown"
          ? here - step
          : e.key === "PageUp"
            ? here + 0.1
            : e.key === "PageDown"
              ? here - 0.1
              : e.key === "Home"
                ? 0
                : e.key === "End"
                  ? 1
                  : null;
    if (target === null) return;
    // Keep the reader's own arrow keys (page turns) out of it.
    e.preventDefault();
    e.stopPropagation();
    onSeek(clamp(target));
  };

  const shown = drag ?? fraction ?? 0;
  const tip = drag ?? hover;

  return (
    <div
      ref={ref}
      role="slider"
      tabIndex={0}
      aria-label={ariaLabel}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(shown * 100)}
      aria-valuetext={label(shown)}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onPointerCancel={() => setDragging(null)}
      onPointerLeave={() => setHover(null)}
      onKeyDown={onKeyDown}
      // A taller hit area than the 2px bar, without changing the layout.
      className="group relative z-10 -my-1 h-[11px] w-full cursor-pointer touch-none outline-none"
    >
      <div
        className={`absolute inset-x-0 top-1/2 h-[2px] -translate-y-1/2 rounded-full transition-[height] group-hover:h-[4px] group-focus-visible:h-[4px] group-focus-visible:ring-2 group-focus-visible:ring-arcane-500/60 ${
          drag !== null ? "h-[4px]" : ""
        }`}
        style={{ background: track }}
      >
        <div
          className={`h-full rounded-full ${
            drag === null ? "transition-[width] duration-300" : ""
          }`}
          style={{ width: `${shown * 100}%`, background: accent }}
        />
        {marks.map((m) => (
          <span
            key={m}
            aria-hidden="true"
            className="absolute top-1/2 h-1.5 w-px -translate-y-1/2 bg-current opacity-40"
            style={{ left: `${m * 100}%` }}
          />
        ))}
        {fraction !== null && (
          <span
            aria-hidden="true"
            data-testid="seek-thumb"
            className={`absolute top-1/2 h-2.5 w-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full ${
              drag === null ? "transition-[left] duration-300" : ""
            }`}
            style={{ left: `${shown * 100}%`, background: accent }}
          />
        )}
      </div>
      {tip !== null && (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute bottom-full z-30 mb-1.5 max-w-[60%] -translate-x-1/2 truncate whitespace-nowrap rounded-md bg-ink-900 px-2 py-1 text-[11.5px] font-medium text-parchment-100 shadow-lg dark:bg-parchment-dark-100 dark:text-midnight-900"
          style={{ left: `min(max(${tip * 100}%, 80px), calc(100% - 80px))` }}
        >
          {label(tip)}
        </div>
      )}
    </div>
  );
}
