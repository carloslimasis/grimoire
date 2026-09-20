import { useEffect, useState } from "react";

const STORAGE_KEY = "grimoire-reader-theme";

type Theme = "light" | "dark";

function systemPrefersDark(): boolean {
  return (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  );
}

function readStoredTheme(): Theme | null {
  // Per-viewer convenience only, wrapped defensively: private windows,
  // blocked site data, or a disabled localStorage must never break the app.
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    return stored === "light" || stored === "dark" ? stored : null;
  } catch {
    return null;
  }
}

// useDarkMode defaults to the OS preference on first visit, then remembers
// an explicit manual override across reloads (not across browsers/devices —
// this is deliberately local, not part of the shared reader-progress.json
// state on the server).
export function useDarkMode(): [Theme, () => void] {
  const [theme, setTheme] = useState<Theme>(
    () => readStoredTheme() ?? (systemPrefersDark() ? "dark" : "light"),
  );

  useEffect(() => {
    document.documentElement.classList.toggle("dark", theme === "dark");
    try {
      localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      // Nothing to recover from — the theme just won't be remembered.
    }
  }, [theme]);

  const toggle = () => setTheme((t) => (t === "dark" ? "light" : "dark"));
  return [theme, toggle];
}
