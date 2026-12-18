import { type TouchEventHandler, useRef } from "react";

const SWIPE_THRESHOLD_PX = 50;

// Turns a horizontal touch movement into a page-turn direction, or null when
// the finger didn't travel far enough to count as a deliberate swipe. Shared
// by useSwipe (PDF, React touch events) and EpubReaderPage (EPUB, native touch
// events forwarded out of the book's iframe by epub.js).
export function classifySwipe(startX: number, endX: number): "left" | "right" | null {
  const delta = endX - startX;
  if (Math.abs(delta) < SWIPE_THRESHOLD_PX) return null;
  return delta < 0 ? "left" : "right";
}

// react-pdf has no gesture support, so PdfReaderPage wires up this small
// hand-rolled touch handler instead of adding a gesture library for one page.
export function useSwipe({
  onSwipeLeft,
  onSwipeRight,
}: {
  onSwipeLeft: () => void;
  onSwipeRight: () => void;
}): { onTouchStart: TouchEventHandler; onTouchEnd: TouchEventHandler } {
  const startX = useRef<number | null>(null);

  return {
    onTouchStart: (e) => {
      startX.current = e.touches[0]?.clientX ?? null;
    },
    onTouchEnd: (e) => {
      if (startX.current === null) return;
      const endX = e.changedTouches[0]?.clientX ?? startX.current;
      const direction = classifySwipe(startX.current, endX);
      startX.current = null;
      if (direction === "left") onSwipeLeft();
      else if (direction === "right") onSwipeRight();
    },
  };
}
