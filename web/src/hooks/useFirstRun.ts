import { useState } from "react";

const STORAGE_KEY = "grimoire-reader-visited";

function readVisited(): boolean {
  // Per-viewer convenience only, wrapped defensively: private windows,
  // blocked site data, or a disabled localStorage must never break the app
  // — worst case the welcome screen just shows every time.
  try {
    return localStorage.getItem(STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

// Gates the one-time welcome screen (src/pages/WelcomePage.tsx): shown at
// "/" until the reader is marked visited, then the library loads directly
// on every later visit. Deliberately local, not part of the shared
// reader-progress.json state on the server — see useDarkMode for the same
// pattern applied to the theme preference.
export function useFirstRun(): [boolean, () => void] {
  const [visited, setVisited] = useState(readVisited);

  const markVisited = () => {
    setVisited(true);
    try {
      localStorage.setItem(STORAGE_KEY, "1");
    } catch {
      // Nothing to recover from — the flag just won't persist across reloads.
    }
  };

  return [visited, markVisited];
}
