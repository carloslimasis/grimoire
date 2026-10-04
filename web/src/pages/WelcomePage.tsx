import { ArrowRightIcon, BookIcon, MoonIcon, SunIcon } from "../components/icons";

// The one-time "cold open" screen (see useFirstRun): a deliberately
// theme-independent, atmospheric splash — the book artwork reads the same
// whether the rest of the app is in light or dark mode, the way a single
// branded intro screen does in most apps, rather than trying to reproduce
// the whole redesign's light palette against a background it was never
// designed to sit on. The dark-mode toggle stays reachable here (so a
// first-time visitor can set their preference before ever seeing the
// library), it just doesn't affect this page's own background.
export default function WelcomePage({
  theme,
  onToggleTheme,
  onEnter,
}: {
  theme: "light" | "dark";
  onToggleTheme: () => void;
  onEnter: () => void;
}) {
  return (
    <div className="relative flex h-screen flex-col items-center justify-center overflow-hidden bg-[radial-gradient(ellipse_900px_620px_at_50%_40%,#241a38_0%,#150f22_42%,#0c0910_78%)] text-parchment-dark-100">
      <div className="absolute left-6 top-6 flex items-center gap-2 opacity-80 sm:left-10 sm:top-8">
        <BookIcon className="h-4 w-4 text-arcane-300" />
        <span className="text-[11px] font-medium uppercase tracking-[0.16em] text-parchment-dark-500">
          grimoire reader
        </span>
      </div>

      <button
        type="button"
        onClick={onToggleTheme}
        aria-label="Toggle dark mode"
        className="absolute right-6 top-6 flex h-9 w-9 items-center justify-center rounded-full border border-midnight-600 bg-midnight-800 text-parchment-dark-300 transition hover:border-midnight-600/80 hover:bg-midnight-700 sm:right-10 sm:top-8"
      >
        {theme === "dark" ? <SunIcon className="h-4 w-4" /> : <MoonIcon className="h-4 w-4" />}
      </button>

      <div className="relative flex h-64 w-full max-w-md items-center justify-center">
        <div className="absolute h-80 w-[32rem] rounded-full bg-[radial-gradient(circle,rgba(155,127,212,.35)_0%,rgba(180,132,42,.12)_45%,transparent_72%)] blur-[6px]" />

        <svg
          aria-hidden="true"
          className="absolute left-[29%] top-0 h-3.5 w-3.5 animate-[drift_4.5s_ease-in-out_infinite] text-gold-400"
          viewBox="0 0 24 24"
          fill="currentColor"
          opacity={0.85}
        >
          <path d="M12 2 L14 10 L22 12 L14 14 L12 22 L10 14 L2 12 L10 10 Z" />
        </svg>
        <svg
          aria-hidden="true"
          className="absolute right-[26%] top-4 h-2.5 w-2.5 animate-[drift_4.5s_ease-in-out_infinite] text-arcane-200 [animation-delay:1.1s]"
          viewBox="0 0 24 24"
          fill="currentColor"
          opacity={0.8}
        >
          <path d="M12 2 L14 10 L22 12 L14 14 L12 22 L10 14 L2 12 L10 10 Z" />
        </svg>
        <span className="absolute left-[41%] top-10 h-1.5 w-1.5 animate-[drift_4.5s_ease-in-out_infinite] rounded-full bg-parchment-dark-100 opacity-70 [animation-delay:2.2s]" />
        <span className="absolute right-[37%] top-7 h-1.5 w-1.5 animate-[drift_4.5s_ease-in-out_infinite] rounded-full bg-parchment-dark-100 opacity-60 [animation-delay:.6s]" />

        <svg
          aria-hidden="true"
          className="absolute left-[46%] -top-6 h-16 w-6"
          viewBox="0 0 26 70"
          fill="none"
        >
          <path
            d="M13 68 C 6 54, 20 46, 13 34 C 7 24, 19 16, 13 2"
            stroke="#e3b45a"
            strokeWidth={1.6}
            strokeLinecap="round"
            opacity={0.55}
          />
        </svg>

        <svg
          role="img"
          aria-label="An open, glowing grimoire"
          width="360"
          height="207"
          viewBox="0 0 400 230"
          className="relative"
        >
          <path
            d="M200,20 C210,14 230,10 255,10 C300,10 350,18 380,42 L378,190 C348,168 300,158 255,158 C230,158 210,162 200,168 Z"
            fill="#f6efdd"
            stroke="#e3b45a"
            strokeWidth={1.6}
          />
          <path
            d="M200,20 C190,14 170,10 145,10 C100,10 50,18 20,42 L22,190 C52,168 100,158 145,158 C170,158 190,162 200,168 Z"
            fill="#f1e7d6"
            stroke="#e3b45a"
            strokeWidth={1.6}
          />
          <path d="M200,20 L200,168" stroke="#8a6642" strokeWidth={1.6} />
          <path
            d="M235,44 C260,40 290,42 312,52"
            stroke="#b4842a"
            strokeWidth={1.3}
            strokeLinecap="round"
            opacity={0.55}
            fill="none"
          />
          <path
            d="M235,66 C262,62 294,64 316,74"
            stroke="#b4842a"
            strokeWidth={1.3}
            strokeLinecap="round"
            opacity={0.4}
            fill="none"
          />
          <path
            d="M235,88 C258,85 284,87 304,96"
            stroke="#b4842a"
            strokeWidth={1.3}
            strokeLinecap="round"
            opacity={0.4}
            fill="none"
          />
          <path
            d="M165,44 C140,40 110,42 88,52"
            stroke="#5b3a8e"
            strokeWidth={1.3}
            strokeLinecap="round"
            opacity={0.5}
            fill="none"
          />
          <path
            d="M165,66 C138,62 106,64 84,74"
            stroke="#5b3a8e"
            strokeWidth={1.3}
            strokeLinecap="round"
            opacity={0.38}
            fill="none"
          />
          <path
            d="M165,88 C142,85 116,87 96,96"
            stroke="#5b3a8e"
            strokeWidth={1.3}
            strokeLinecap="round"
            opacity={0.38}
            fill="none"
          />
          <circle cx="200" cy="94" r="10" fill="none" stroke="#e3b45a" strokeWidth={1.4} />
          <path
            d="M200,86 L200,102 M192,94 L208,94"
            stroke="#e3b45a"
            strokeWidth={1.4}
            strokeLinecap="round"
          />
        </svg>
      </div>

      <div className="mt-2 flex flex-col items-center gap-1.5">
        <h1 className="font-display text-6xl font-semibold italic tracking-tight text-parchment-100">
          grimoire
        </h1>
        <span className="text-[13px] tracking-[0.3em] text-parchment-dark-500">READER</span>
      </div>

      <p className="mt-5 max-w-md text-center text-[15px] leading-relaxed text-parchment-dark-300">
        Your downloaded books, open and ready to read — right where grimoire already put them.
      </p>

      <button
        type="button"
        onClick={onEnter}
        className="mt-8 flex items-center gap-2.5 rounded-full bg-arcane-300 px-7 py-3.5 font-sans text-[15px] font-semibold text-midnight-900 shadow-[0_8px_20px_-8px_rgba(155,127,212,.4)] transition hover:-translate-y-0.5 hover:bg-arcane-200 hover:shadow-[0_18px_34px_-14px_rgba(155,127,212,.55)]"
      >
        Enter the library
        <ArrowRightIcon className="h-[17px] w-[17px]" />
      </button>
    </div>
  );
}
