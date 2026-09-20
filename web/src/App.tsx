import { lazy, Suspense } from "react";
import { Route, Routes } from "react-router-dom";
import { useDarkMode } from "./hooks/useDarkMode";
import LibraryPage from "./pages/LibraryPage";

// The EPUB (epub.js) and PDF (pdf.js) readers are each a meaningful chunk of
// bytes a visitor never pays for just to browse the library — split them out
// so the initial load stays light.
const EpubReaderPage = lazy(() => import("./pages/EpubReaderPage"));
const ComingSoonPage = lazy(() => import("./pages/ComingSoonPage"));

export default function App() {
  const [theme, toggleTheme] = useDarkMode();

  return (
    <div className="min-h-screen bg-neutral-50 text-neutral-900 dark:bg-neutral-950 dark:text-neutral-100">
      <Suspense fallback={null}>
        <Routes>
          <Route path="/" element={<LibraryPage theme={theme} onToggleTheme={toggleTheme} />} />
          <Route path="/read/epub/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/pdf/:platform/:filename" element={<ComingSoonPage />} />
        </Routes>
      </Suspense>
    </div>
  );
}
