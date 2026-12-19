import { type RefObject, useCallback, useEffect, useRef, useState } from "react";

const HIDE_AFTER_MS = 2500;

// Full-screen reading with controls that get out of the way. Uses the
// Fullscreen API where the webview allows it; where it doesn't (e.g. a
// desktop webview without element full screen), the reader still goes
// "immersive" inside its window. Either way the header and footer hide after
// a moment without pointer movement and come back on the next one.
export function useImmersive(rootRef: RefObject<HTMLElement | null>): {
  immersive: boolean;
  controlsVisible: boolean;
  toggle: () => void;
  /** Call on pointer movement anywhere, the book's own frames included. */
  poke: () => void;
} {
  const [immersive, setImmersive] = useState(false);
  const [controlsVisible, setControlsVisible] = useState(true);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const immersiveRef = useRef(immersive);
  immersiveRef.current = immersive;

  const poke = useCallback(() => {
    if (!immersiveRef.current) return;
    setControlsVisible(true);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setControlsVisible(false), HIDE_AFTER_MS);
  }, []);

  const toggle = useCallback(() => {
    const entering = !immersiveRef.current;
    if (document.fullscreenEnabled) {
      if (entering && !document.fullscreenElement) {
        rootRef.current?.requestFullscreen().catch(() => {
          // Refused (no user gesture, policy): immersive mode still applies.
        });
      } else if (!entering && document.fullscreenElement) {
        document.exitFullscreen().catch(() => {});
      }
    }
    setImmersive(entering);
  }, [rootRef]);

  // Leaving full screen by the browser's own means (Esc, the OS) ends
  // immersive mode too.
  useEffect(() => {
    const onChange = () => {
      if (!document.fullscreenElement) setImmersive(false);
    };
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

  useEffect(() => {
    clearTimeout(timer.current);
    if (immersive) {
      setControlsVisible(true);
      timer.current = setTimeout(() => setControlsVisible(false), HIDE_AFTER_MS);
    } else {
      setControlsVisible(true);
    }
    return () => clearTimeout(timer.current);
  }, [immersive]);

  return { immersive, controlsVisible, toggle, poke };
}
