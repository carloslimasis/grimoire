import { useEffect } from "react";

// ArrowLeft/ArrowRight page turns for the reader pages. Neither react-pdf nor
// foliate-js handles the keyboard itself. (Keys pressed while focus is inside
// an EPUB's iframe never reach this window listener; EpubReaderPage also
// listens on each loaded section document for that case.)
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
