import { type RefObject, useEffect, useRef } from "react";
import { saveProgress } from "../api/client";
import { ProgressSaver } from "../lib/progressSaver";

// Owns a book's ProgressSaver for as long as the reader page is open, and
// makes sure the last position is persisted however the reader leaves: going
// back to the Shelf (unmount), switching away or closing the tab (pagehide /
// visibilitychange). Created only once the saved position is known (`ready`),
// so the saver starts anchored at it.
export function useProgressSaver(
  id: string,
  initialLocation: string | null,
  ready: boolean,
): RefObject<ProgressSaver | null> {
  const saverRef = useRef<ProgressSaver | null>(null);

  useEffect(() => {
    if (!ready) return;
    const saver = new ProgressSaver((location, { keepalive }) => {
      saveProgress(id, location, { keepalive }).catch(() => {
        // Best-effort — a transient save failure isn't worth interrupting
        // reading; the next page turn will just try again.
      });
    }, initialLocation);
    saverRef.current = saver;

    const onVisibilityChange = () => {
      if (document.visibilityState === "hidden") saver.flush();
    };
    const onPageHide = () => saver.flush();
    document.addEventListener("visibilitychange", onVisibilityChange);
    window.addEventListener("pagehide", onPageHide);

    return () => {
      document.removeEventListener("visibilitychange", onVisibilityChange);
      window.removeEventListener("pagehide", onPageHide);
      saver.flush();
      saver.dispose();
      if (saverRef.current === saver) saverRef.current = null;
    };
  }, [id, initialLocation, ready]);

  return saverRef;
}
