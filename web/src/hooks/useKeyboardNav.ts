import { useEffect } from "react";

// react-reader (EPUB, M5) already has ArrowLeft/ArrowRight built in —
// react-pdf has no equivalent, so PdfReaderPage wires this up by hand.
export function useKeyboardNav({ onPrev, onNext }: { onPrev: () => void; onNext: () => void }) {
  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      // Don't hijack arrow keys while the user is typing, e.g. in the
      // in-book search box.
      const target = e.target as HTMLElement | null;
      if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA")) {
        return;
      }
      if (e.key === "ArrowLeft") onPrev();
      if (e.key === "ArrowRight") onNext();
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [onPrev, onNext]);
}
