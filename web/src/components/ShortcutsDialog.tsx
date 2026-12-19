import { useEffect, useId } from "react";
import { useI18n } from "../i18n";
import { shortcuts } from "../lib/readerKeys";

// The "?" overlay: every reader shortcut, from the same table the key
// handling uses (lib/readerKeys.ts).
export default function ShortcutsDialog({ onClose }: { onClose: () => void }) {
  const titleId = useId();
  const { t } = useI18n();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" || e.key === "?") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div className="absolute inset-0 z-40 flex items-center justify-center p-6">
      <button
        type="button"
        aria-label={t.shortcuts.closeShortcuts}
        tabIndex={-1}
        onClick={onClose}
        className="absolute inset-0 cursor-default bg-black/30"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className="relative w-full max-w-sm rounded-2xl border border-parchment-200 bg-white p-5 shadow-2xl dark:border-midnight-600 dark:bg-midnight-700"
      >
        <div className="mb-3 flex items-center justify-between">
          <h2
            id={titleId}
            className="font-display text-lg font-semibold text-ink-900 dark:text-parchment-dark-100"
          >
            {t.reader.shortcuts}
          </h2>
          <button
            type="button"
            onClick={onClose}
            className="text-xs text-ink-500 hover:text-ink-900 dark:text-parchment-dark-500 dark:hover:text-parchment-dark-100"
          >
            {t.common.close}
          </button>
        </div>
        <dl className="flex flex-col gap-2">
          {shortcuts(t.shortcuts).map(({ keys, label }) => (
            <div key={label} className="flex items-center justify-between gap-4 text-[13px]">
              <dt className="text-ink-700 dark:text-parchment-dark-300">{label}</dt>
              <dd className="flex flex-wrap justify-end gap-1">
                {keys.map((k) => (
                  <kbd
                    key={k}
                    className="rounded border border-parchment-200 bg-parchment-100 px-1.5 py-0.5 font-sans text-[11.5px] text-ink-900 dark:border-midnight-600 dark:bg-midnight-800 dark:text-parchment-dark-100"
                  >
                    {k}
                  </kbd>
                ))}
              </dd>
            </div>
          ))}
        </dl>
      </div>
    </div>
  );
}
