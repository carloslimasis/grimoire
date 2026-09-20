import { Link } from "react-router-dom";

// Placeholder for the EPUB/PDF reader routes until M5/M6 land — keeps the
// library grid's links from 404ing in the meantime.
export default function ComingSoonPage() {
  return (
    <div className="mx-auto flex max-w-md flex-col items-center gap-4 px-4 py-24 text-center">
      <p className="text-lg font-medium">The reader view isn't wired up yet.</p>
      <Link to="/" className="text-sm font-medium text-sky-600 hover:underline dark:text-sky-400">
        ← Back to your library
      </Link>
    </div>
  );
}
