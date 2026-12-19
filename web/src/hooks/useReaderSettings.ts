import { useCallback, useEffect, useRef, useState } from "react";
import { getSettings, saveSettings } from "../api/client";
import { DEFAULT_TYPOGRAPHY } from "../lib/readerSettings";
import type { Typography } from "../types";

const SAVE_DEBOUNCE_MS = 400;

// The reader's typography settings, loaded from the server's
// reader-settings.json (shared by every book, and by the desktop app and the
// web mode alike). Changes apply immediately and are saved after a short
// pause, so stepping the font size five times is one write; whatever is
// pending is saved when the reader closes.
export function useReaderSettings(): {
  typography: Typography;
  loaded: boolean;
  update: (patch: Partial<Typography>) => void;
} {
  const [typography, setTypography] = useState<Typography>(DEFAULT_TYPOGRAPHY);
  const [loaded, setLoaded] = useState(false);
  const pending = useRef<Typography | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => {
    let cancelled = false;
    getSettings()
      .then((s) => {
        if (!cancelled) setTypography(s.typography);
      })
      .catch(() => {
        // Read with the defaults; the next change will try saving again.
      })
      .finally(() => {
        if (!cancelled) setLoaded(true);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const flush = useCallback(() => {
    clearTimeout(timer.current);
    const next = pending.current;
    pending.current = null;
    if (next) {
      saveSettings({ typography: next }).catch(() => {
        // Best-effort: the settings still apply for this session.
      });
    }
  }, []);

  useEffect(() => flush, [flush]);

  const update = useCallback(
    (patch: Partial<Typography>) => {
      setTypography((current) => {
        const next = { ...current, ...patch };
        pending.current = next;
        return next;
      });
      clearTimeout(timer.current);
      timer.current = setTimeout(flush, SAVE_DEBOUNCE_MS);
    },
    [flush],
  );

  return { typography, loaded, update };
}
