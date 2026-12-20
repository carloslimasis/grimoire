import { useEffect, useId, useRef } from "react";
import { useI18n } from "../i18n";

// About the Reader, opened from the Shelf's footer: the open-grimoire
// painting (docs/ASSETS.md), what the app is, and where the art came from.
// The art lives only here, on the empty Shelf and in the README — never
// behind covers or while reading (ROADMAP item 10).
export default function AboutDialog({ onClose }: { onClose: () => void }) {
  const titleId = useId();
  const { t } = useI18n();
  const closeRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    // The keyboard starts in the dialog, on its one control.
    closeRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center p-6">
      <button
        type="button"
        aria-label={t.common.close}
        tabIndex={-1}
        onClick={onClose}
        className="absolute inset-0 cursor-default bg-black/40"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="relative w-full max-w-md overflow-hidden rounded-2xl border border-parchment-200 bg-white shadow-2xl dark:border-midnight-600 dark:bg-midnight-700"
      >
        <img
          src="/art/open-grimoire-640.webp"
          srcSet="/art/open-grimoire-640.webp 640w, /art/open-grimoire-1280.webp 1280w"
          sizes="448px"
          alt=""
          width={640}
          height={480}
          className="block aspect-[4/3] w-full object-cover"
        />
        <div className="flex flex-col gap-2 p-5">
          <h2
            id={titleId}
            className="font-display text-xl font-semibold text-ink-900 dark:text-parchment-dark-100"
          >
            Grimoire Reader
          </h2>
          <p className="text-[13.5px] leading-relaxed text-ink-700 dark:text-parchment-dark-300">
            {t.about.tagline}
          </p>
          <p className="text-[12px] leading-relaxed text-ink-500 dark:text-parchment-dark-500">
            {t.about.credits}
          </p>
          <button
            type="button"
            ref={closeRef}
            onClick={onClose}
            className="mt-2 self-end rounded-full bg-arcane-500 px-4 py-1.5 text-[13px] font-medium text-parchment-100 transition hover:bg-arcane-600 dark:bg-arcane-300 dark:text-midnight-900"
          >
            {t.common.close}
          </button>
        </div>
      </div>
    </div>
  );
}
