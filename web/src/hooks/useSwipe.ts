import { useRef, type TouchEventHandler } from "react";

const SWIPE_THRESHOLD_PX = 50;

// react-reader (EPUB, M5) gets swipe navigation for free from its built-in
// `swipeable` prop (react-swipeable, already a transitive dependency).
// react-pdf has nothing equivalent, so PdfReaderPage wires up a small
// hand-rolled touch handler instead of adding a new gesture library for
// one page.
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
      const delta = endX - startX.current;
      startX.current = null;
      if (Math.abs(delta) < SWIPE_THRESHOLD_PX) return;
      if (delta < 0) onSwipeLeft();
      else onSwipeRight();
    },
  };
}
