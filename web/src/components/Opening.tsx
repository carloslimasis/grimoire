import { type CSSProperties, useEffect, useRef } from "react";

// The Opening: a grimoire's cover swings open, gold light spills from its
// pages, and the wordmark is inked in — then the whole layer fades away onto
// the Shelf, which has been mounted (and loading its catalog) underneath the
// entire time. The animation runs on a fixed clock and never waits for the
// catalog. All timing lives in index.css (`.opening*`); under
// prefers-reduced-motion it collapses to a short, motionless fade.

// Last-resort dismissal, in case the end-of-animation event never arrives
// (animations disabled, tab backgrounded). Longer than the real animation.
const SAFETY_MS = 2500;

// Number of gold motes rising from the open pages.
const MOTES = 9;

// Whether the Opening should play at this launch. Browser automation (the
// Playwright e2e suite sets navigator.webdriver in Chromium and WebKit) skips
// it so every test starts on an interactive Shelf. It also only plays when
// the Reader starts on the Shelf, not on a deep link into a book.
export function shouldPlayOpening(): boolean {
  if (typeof window === "undefined") return false;
  if (navigator.webdriver) return false;
  return window.location.pathname === "/";
}

export default function Opening({ onDone }: { onDone: () => void }) {
  const doneRef = useRef(onDone);
  doneRef.current = onDone;
  const layerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let finished = false;
    const finish = () => {
      if (finished) return;
      finished = true;
      doneRef.current();
    };
    // Any key or click skips — listened to on the window so focus position
    // doesn't matter. capture: true so a skip keypress isn't also handled by
    // the Shelf underneath.
    const skip = (e: Event) => {
      e.preventDefault();
      e.stopPropagation();
      finish();
    };
    // Only the layer's own fade-out ends it, not its children's animations.
    // A native listener: React's onAnimationEnd falls back to a prefixed
    // event name where AnimationEvent is missing.
    const layer = layerRef.current;
    const ended = (e: Event) => {
      if (e.target === layer) finish();
    };
    layer?.addEventListener("animationend", ended);
    window.addEventListener("keydown", skip, { capture: true });
    window.addEventListener("pointerdown", skip, { capture: true });
    const timer = window.setTimeout(finish, SAFETY_MS);
    return () => {
      layer?.removeEventListener("animationend", ended);
      window.removeEventListener("keydown", skip, { capture: true });
      window.removeEventListener("pointerdown", skip, { capture: true });
      window.clearTimeout(timer);
    };
  }, []);

  return (
    <div className="opening" data-testid="opening" aria-hidden="true" ref={layerRef}>
      <div className="opening-stage">
        <div className="opening-book">
          <div className="opening-page">
            <span className="opening-line" />
            <span className="opening-line" />
            <span className="opening-line opening-line-short" />
            <span className="opening-line" />
            <span className="opening-line opening-line-short" />
          </div>
          <div className="opening-cover">
            <div className="opening-cover-front">
              <Sigil />
            </div>
            <div className="opening-cover-back" />
          </div>
          <div className="opening-glow" />
          {Array.from({ length: MOTES }, (_, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: a fixed, static list
            <span key={i} className="opening-mote" style={{ "--i": i } as CSSProperties} />
          ))}
        </div>
        <p className="opening-word font-display">grimoire</p>
      </div>
    </div>
  );
}

// The emblem tooled into the cover: a crescent cradling a four-pointed star
// inside a double ring of dots — an original mark, drawn in currentColor so the
// cover's gold follows the theme.
function Sigil() {
  const dots = Array.from({ length: 24 }, (_, i) => {
    const a = (i / 24) * Math.PI * 2;
    return { x: 50 + Math.cos(a) * 38, y: 50 + Math.sin(a) * 38 };
  });
  return (
    <svg
      viewBox="0 0 100 100"
      className="opening-sigil"
      fill="none"
      stroke="currentColor"
      aria-hidden="true"
    >
      <circle cx="50" cy="50" r="44" strokeWidth="1.2" />
      <circle cx="50" cy="50" r="32" strokeWidth="0.8" />
      {dots.map((d) => (
        <circle
          key={`${d.x.toFixed(2)}-${d.y.toFixed(2)}`}
          cx={d.x}
          cy={d.y}
          r="0.9"
          fill="currentColor"
          stroke="none"
        />
      ))}
      <path d="M58 30a22 22 0 1 0 0 40a18 18 0 1 1 0-40z" fill="currentColor" stroke="none" />
      <path
        d="M48 41l2.4 6.6L57 50l-6.6 2.4L48 59l-2.4-6.6L39 50l6.6-2.4z"
        fill="currentColor"
        stroke="none"
      />
    </svg>
  );
}
