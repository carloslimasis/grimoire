import { useCallback, useEffect, useRef, useState } from "react";
import { getAnnotations, saveAnnotations } from "../api/client";
import type { Annotation } from "../types";

const SAVE_DEBOUNCE_MS = 500;
// fetch's keepalive refuses bodies over 64 KiB; past that, the save on
// leaving goes out as a normal request (fine on in-app navigation, which is
// the usual way out).
const KEEPALIVE_LIMIT = 60_000;

// One file's bookmarks and highlights: loaded once, changed locally at once,
// and saved as a whole list a moment later — and right away when the reader
// leaves or the window is hidden. `available` is false while loading, and
// stays false if the server can't provide them (e.g. its annotations file is
// unreadable), in which case nothing is ever saved over it.
export function useAnnotations(id: string): {
  annotations: Annotation[];
  available: boolean;
  add: (a: Annotation) => void;
  update: (id: string, patch: Partial<Annotation>) => void;
  remove: (id: string) => void;
  /** Counts saves the server has accepted, so views of the saved state
   * (the Notebook) know when to refresh. */
  saved: number;
} {
  const [annotations, setAnnotations] = useState<Annotation[]>([]);
  const [available, setAvailable] = useState(false);
  const [saved, setSaved] = useState(0);
  const pending = useRef<Annotation[] | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => {
    let cancelled = false;
    setAvailable(false);
    getAnnotations(id)
      .then((list) => {
        if (cancelled) return;
        setAnnotations(list);
        setAvailable(true);
      })
      .catch(() => {
        // Unavailable: the UI hides annotation features rather than risk
        // saving an empty list over the reader's notes.
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  const flush = useCallback(() => {
    clearTimeout(timer.current);
    const list = pending.current;
    pending.current = null;
    if (!list) return;
    const keepalive = JSON.stringify(list).length < KEEPALIVE_LIMIT;
    saveAnnotations(id, list, { keepalive })
      .then(() => setSaved((n) => n + 1))
      .catch(() => {
        // The changes stay on screen; the next change retries the whole list.
      });
  }, [id]);

  useEffect(() => {
    const onHide = () => {
      if (document.visibilityState === "hidden") flush();
    };
    document.addEventListener("visibilitychange", onHide);
    window.addEventListener("pagehide", flush);
    return () => {
      document.removeEventListener("visibilitychange", onHide);
      window.removeEventListener("pagehide", flush);
      flush();
    };
  }, [flush]);

  const change = useCallback(
    (fn: (list: Annotation[]) => Annotation[]) => {
      setAnnotations((current) => {
        const next = fn(current);
        pending.current = next;
        return next;
      });
      clearTimeout(timer.current);
      timer.current = setTimeout(flush, SAVE_DEBOUNCE_MS);
    },
    [flush],
  );

  const add = useCallback((a: Annotation) => change((list) => [...list, a]), [change]);
  const update = useCallback(
    (annotationId: string, patch: Partial<Annotation>) =>
      change((list) =>
        list.map((a) =>
          a.id === annotationId
            ? { ...a, ...patch, updated_at: new Date().toISOString().replace(/\.\d{3}Z$/, "Z") }
            : a,
        ),
      ),
    [change],
  );
  const remove = useCallback(
    (annotationId: string) => change((list) => list.filter((a) => a.id !== annotationId)),
    [change],
  );

  return { annotations, available, add, update, remove, saved };
}
