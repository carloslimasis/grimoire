import { useEffect, useRef } from "react";

// The Opening: a grimoire open on a stone pedestal wakes up, its pages
// spiralling up out of it (the "rising pages" painting, docs/ASSETS.md) — the
// scene fades in from the dark, the camera eases toward the book, violet
// light breathes in the spiral and motes rise out of the pages — then the whole
// layer fades away onto the Shelf, which has been mounted (and loading its
// catalog) underneath the entire time. The animation runs on a fixed clock
// and never waits for the catalog. Timing lives in index.css (`.opening*`);
// under prefers-reduced-motion the painting just appears and fades.

// Last-resort dismissal, in case the end-of-animation event never arrives
// (animations disabled, tab backgrounded). Longer than the real animation.
const SAFETY_MS = 3500;

// The painting, served from web/public, and where its light comes from, in
// fractions of the image: the open pages, across the middle of the book on
// its pedestal. The dust rises out of them; the glow sits on the spiral above
// (.opening-glow). The scene box keeps the image's aspect ratio (see
// .opening-scene), so these fractions hold at any window size.
const SCENE_SRC = "/opening/rising-pages-1920.webp";
const PAGE_GAP = { from: { x: 0.42, y: 0.74 }, to: { x: 0.58, y: 0.74 } };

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
  const canvasRef = useRef<HTMLCanvasElement>(null);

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
    const stopDust = canvasRef.current ? riseDust(canvasRef.current) : undefined;
    return () => {
      stopDust?.();
      layer?.removeEventListener("animationend", ended);
      window.removeEventListener("keydown", skip, { capture: true });
      window.removeEventListener("pointerdown", skip, { capture: true });
      window.clearTimeout(timer);
    };
  }, []);

  return (
    <div className="opening" data-testid="opening" aria-hidden="true" ref={layerRef}>
      <div className="opening-scene">
        <img className="opening-painting" src={SCENE_SRC} alt="" decoding="async" />
        <div className="opening-glow" />
        <canvas className="opening-dust" ref={canvasRef} />
      </div>
      <div className="opening-vignette" />
    </div>
  );
}

// riseDust animates violet motes drifting up out of the book's pages on a
// canvas laid exactly over the painting. Returns a stop function. Does
// nothing where there is no 2D context (jsdom) or less motion is asked for.
function riseDust(canvas: HTMLCanvasElement): (() => void) | undefined {
  if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return undefined;
  const ctx = canvas.getContext("2d");
  if (!ctx) return undefined;

  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const resize = () => {
    canvas.width = Math.round(canvas.clientWidth * dpr);
    canvas.height = Math.round(canvas.clientHeight * dpr);
  };
  resize();
  window.addEventListener("resize", resize);

  // One soft violet sprite, drawn once and stamped for every mote — far
  // cheaper than shadowBlur per particle.
  const sprite = document.createElement("canvas");
  sprite.width = sprite.height = 32;
  const sctx = sprite.getContext("2d");
  if (sctx) {
    const g = sctx.createRadialGradient(16, 16, 0, 16, 16, 16);
    g.addColorStop(0, "rgba(246, 238, 255, 1)");
    g.addColorStop(0.25, "rgba(196, 160, 255, 0.8)");
    g.addColorStop(1, "rgba(140, 92, 230, 0)");
    sctx.fillStyle = g;
    sctx.fillRect(0, 0, 32, 32);
  }

  type Mote = {
    x: number;
    y: number;
    vx: number;
    vy: number;
    born: number;
    life: number;
    size: number;
    phase: number;
  };
  const motes: Mote[] = [];
  const start = performance.now();
  // Dust swells as the light does, then thins before the fade-out.
  const rate = (t: number) => (t < 0.35 ? 0 : t < 1.6 ? 150 : t < 2.1 ? 60 : 0);
  let last = start;
  let carry = 0;
  let frame = 0;

  const tick = (now: number) => {
    const t = (now - start) / 1000;
    const dt = Math.min((now - last) / 1000, 0.05);
    last = now;
    const w = canvas.width;
    const h = canvas.height;

    carry += rate(t) * dt;
    while (carry >= 1) {
      carry -= 1;
      const along = Math.random();
      motes.push({
        x:
          (PAGE_GAP.from.x + (PAGE_GAP.to.x - PAGE_GAP.from.x) * along) * w +
          (Math.random() - 0.5) * 0.03 * w,
        y:
          (PAGE_GAP.from.y + (PAGE_GAP.to.y - PAGE_GAP.from.y) * along) * h +
          (Math.random() - 0.5) * 0.03 * h,
        vx: (Math.random() - 0.5) * 0.03 * w,
        vy: -(0.1 + Math.random() * 0.16) * h,
        born: t,
        life: 1.3 + Math.random() * 1.2,
        size: (5 + Math.random() * 13) * dpr,
        phase: Math.random() * Math.PI * 2,
      });
    }

    ctx.clearRect(0, 0, w, h);
    ctx.globalCompositeOperation = "lighter";
    for (let i = motes.length - 1; i >= 0; i--) {
      const m = motes[i];
      const age = (t - m.born) / m.life;
      if (age >= 1) {
        motes.splice(i, 1);
        continue;
      }
      m.x += (m.vx + Math.sin(t * 2.2 + m.phase) * 0.012 * w) * dt;
      m.y += m.vy * dt;
      // Fade in quickly, twinkle, fade out slowly.
      const alpha =
        Math.min(age * 6, 1) * (1 - age) ** 1.5 * (0.7 + 0.3 * Math.sin(t * 9 + m.phase));
      ctx.globalAlpha = Math.max(alpha, 0);
      ctx.drawImage(sprite, m.x - m.size / 2, m.y - m.size / 2, m.size, m.size);
    }
    ctx.globalAlpha = 1;
    frame = requestAnimationFrame(tick);
  };
  frame = requestAnimationFrame(tick);

  return () => {
    cancelAnimationFrame(frame);
    window.removeEventListener("resize", resize);
  };
}
