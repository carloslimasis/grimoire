import { lazy, Suspense } from "react";
import { Route, Routes, useNavigate } from "react-router-dom";
import { useDarkMode } from "./hooks/useDarkMode";
import { useFirstRun } from "./hooks/useFirstRun";
import LibraryPage from "./pages/LibraryPage";

// The reflowable (foliate-js) and PDF (pdf.js) readers are each a meaningful chunk of
// bytes a visitor never pays for just to browse the library — split them out
// so the initial load stays light. The welcome screen is equally skippable
// once useFirstRun says it's been seen.
const WelcomePage = lazy(() => import("./pages/WelcomePage"));
const EpubReaderPage = lazy(() => import("./pages/EpubReaderPage"));
const PdfReaderPage = lazy(() => import("./pages/PdfReaderPage"));

type ThemeProps = { theme: "light" | "dark"; onToggleTheme: () => void };

// "/" shows the welcome screen exactly once (useFirstRun), then the library
// directly on every later visit — swapped in place rather than redirected,
// so there's no route flicker on the very first load.
function Home({ theme, onToggleTheme }: ThemeProps) {
  const [visited, markVisited] = useFirstRun();
  if (!visited) {
    return <WelcomePage theme={theme} onToggleTheme={onToggleTheme} onEnter={markVisited} />;
  }
  return <LibraryPage theme={theme} onToggleTheme={onToggleTheme} />;
}

// "/welcome" is the same screen reachable on demand (the library header's
// logo links here) — it always marks the reader as visited and returns to
// the library, regardless of whether this was the first visit.
function WelcomeRoute({ theme, onToggleTheme }: ThemeProps) {
  const navigate = useNavigate();
  const [, markVisited] = useFirstRun();
  return (
    <WelcomePage
      theme={theme}
      onToggleTheme={onToggleTheme}
      onEnter={() => {
        markVisited();
        navigate("/");
      }}
    />
  );
}

export default function App() {
  const [theme, toggleTheme] = useDarkMode();

  return (
    <div className="min-h-screen bg-parchment-100 text-ink-900 dark:bg-midnight-900 dark:text-parchment-dark-100">
      <Suspense fallback={null}>
        <Routes>
          <Route path="/" element={<Home theme={theme} onToggleTheme={toggleTheme} />} />
          <Route
            path="/welcome"
            element={<WelcomeRoute theme={theme} onToggleTheme={toggleTheme} />}
          />
          <Route path="/read/epub/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/mobi/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/azw3/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/pdf/:platform/:filename" element={<PdfReaderPage />} />
        </Routes>
      </Suspense>
    </div>
  );
}
