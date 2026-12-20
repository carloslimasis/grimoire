import { useI18n } from "../i18n";
import { ChevronLeftIcon, ChevronRightIcon } from "./icons";

/** Where back or forward leads: present when there is somewhere to go. */
export interface HistoryStop {
  /** The chapter or page, when known. */
  label?: string;
}

const pill =
  "flex h-8 items-center gap-1 rounded-full border border-parchment-200 bg-white/95 px-3 text-[12.5px] font-medium text-ink-700 shadow-md backdrop-blur transition hover:border-arcane-500 hover:text-arcane-600 dark:border-midnight-600 dark:bg-midnight-700/95 dark:text-parchment-dark-300 dark:hover:border-arcane-300 dark:hover:text-arcane-200";

// "Back to …" after a jump (ROADMAP item 12): the table of contents, a link,
// a search hit, an annotation or the progress bar. Shown over the bottom of
// the page only while there's somewhere to go back or forward to.
export default function HistoryNav({
  back,
  forward,
  onBack,
  onForward,
  hidden,
}: {
  back?: HistoryStop;
  forward?: HistoryStop;
  onBack: () => void;
  onForward: () => void;
  hidden: boolean;
}) {
  const { t } = useI18n();
  if (!back && !forward) return null;
  return (
    <nav
      aria-label={t.reader.history}
      className={`absolute bottom-4 left-1/2 z-20 flex max-w-[70%] -translate-x-1/2 items-center gap-2 transition duration-300 ${
        hidden ? "pointer-events-none opacity-0" : ""
      }`}
    >
      {back && (
        <button
          type="button"
          onClick={onBack}
          title={t.reader.backTitle}
          className={`${pill} min-w-0`}
        >
          <ChevronLeftIcon className="h-[13px] w-[13px] flex-none" />
          <span className="truncate">
            {back.label ? t.reader.backTo(back.label) : t.reader.back}
          </span>
        </button>
      )}
      {forward && (
        <button
          type="button"
          onClick={onForward}
          aria-label={forward.label ? t.reader.forwardTo(forward.label) : t.reader.forward}
          title={t.reader.forwardTitle}
          className={pill}
        >
          <ChevronRightIcon className="h-[13px] w-[13px]" />
        </button>
      )}
    </nav>
  );
}
