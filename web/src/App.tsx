import { Route, Routes } from "react-router-dom";
import { useDarkMode } from "./hooks/useDarkMode";
import ComingSoonPage from "./pages/ComingSoonPage";
import LibraryPage from "./pages/LibraryPage";

export default function App() {
  const [theme, toggleTheme] = useDarkMode();

  return (
    <div className="min-h-screen bg-neutral-50 text-neutral-900 dark:bg-neutral-950 dark:text-neutral-100">
      <Routes>
        <Route path="/" element={<LibraryPage theme={theme} onToggleTheme={toggleTheme} />} />
        <Route path="/read/epub/:platform/:filename" element={<ComingSoonPage />} />
        <Route path="/read/pdf/:platform/:filename" element={<ComingSoonPage />} />
      </Routes>
    </div>
  );
}
