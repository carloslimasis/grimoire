import { lazy, Suspense } from "react";
import { Route, Routes } from "react-router-dom";
import { useDarkMode } from "./hooks/useDarkMode";
import ShelfPage from "./pages/ShelfPage";

// The reflowable (foliate-js) and PDF (pdf.js) readers are each a meaningful
// chunk of bytes a visitor never pays for just to browse the Shelf — split
// them out so the initial load stays light.
const EpubReaderPage = lazy(() => import("./pages/EpubReaderPage"));
const PdfReaderPage = lazy(() => import("./pages/PdfReaderPage"));

export default function App() {
  const [theme, toggleTheme] = useDarkMode();

  return (
    <div className="min-h-screen bg-parchment-100 text-ink-900 dark:bg-midnight-900 dark:text-parchment-dark-100">
      <Suspense fallback={null}>
        <Routes>
          <Route path="/" element={<ShelfPage theme={theme} onToggleTheme={toggleTheme} />} />
          <Route path="/read/epub/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/mobi/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/azw3/:platform/:filename" element={<EpubReaderPage />} />
          <Route path="/read/pdf/:platform/:filename" element={<PdfReaderPage />} />
        </Routes>
      </Suspense>
    </div>
  );
}
