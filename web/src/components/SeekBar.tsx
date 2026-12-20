import { type CSSProperties, type KeyboardEvent, type PointerEvent, useRef, useState } from "react";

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
  trackClassName = "",
  trackStyle,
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
  trackClassName?: string;
  trackStyle?: CSSProperties;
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
      // A taller hit area than the 3px bar, without changing the layout.
      className="group relative z-10 -my-1 h-[11px] w-full cursor-pointer touch-none outline-none"
    >
      <div
        className={`absolute inset-x-0 top-1/2 h-[3px] -translate-y-1/2 transition-[height] group-hover:h-[6px] group-focus-visible:h-[6px] group-focus-visible:ring-2 group-focus-visible:ring-arcane-500/60 ${
          drag !== null ? "h-[6px]" : ""
        } ${trackClassName}`}
        style={trackStyle}
      >
        <div
          className={`h-full bg-arcane-500 dark:bg-arcane-300 ${
            drag === null ? "transition-[width] duration-300" : ""
          }`}
          style={{ width: `${shown * 100}%` }}
        />
        {marks.map((m) => (
          <span
            key={m}
            aria-hidden="true"
            className="absolute top-0 h-full w-px bg-black/25 dark:bg-white/30"
            style={{ left: `${m * 100}%` }}
          />
        ))}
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
