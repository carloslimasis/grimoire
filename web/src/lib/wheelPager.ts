// Turns mouse-wheel / trackpad scrolling into page turns for a paginated book.
//
// A trackpad fires dozens of small wheel events per gesture, followed by a
// long tail of inertia events, so turning one page per event (what
// react-reader's own pageTurnOnScroll does) flips through a whole chapter on a
// single flick. Instead, deltas are accumulated until they cross a threshold,
// one page is turned, and further events are ignored for a cooldown that
// swallows the inertia tail.

const THRESHOLD = 60;
const COOLDOWN_MS = 600;
const IDLE_RESET_MS = 200;

export function createWheelPager({
  onNext,
  onPrev,
  now = () => Date.now(),
}: {
  onNext: () => void;
  onPrev: () => void;
  now?: () => number;
}): (e: Pick<WheelEvent, "deltaX" | "deltaY">) => void {
  let accumulated = 0;
  let lockedUntil = 0;
  let lastEventAt = Number.NEGATIVE_INFINITY;

  return (e) => {
    const t = now();
    if (t < lockedUntil) {
      // Inertia tail of a gesture that already turned the page.
      lastEventAt = t;
      return;
    }
    if (t - lastEventAt > IDLE_RESET_MS) accumulated = 0;
    lastEventAt = t;

    // Horizontal two-finger swipes on a trackpad report deltaX; use whichever
    // axis dominates.
    const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
    accumulated += delta;
    if (Math.abs(accumulated) < THRESHOLD) return;

    if (accumulated > 0) onNext();
    else onPrev();
    accumulated = 0;
    lockedUntil = t + COOLDOWN_MS;
  };
}
