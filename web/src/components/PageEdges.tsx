import { useI18n } from "../i18n";
import { ChevronLeftIcon, ChevronRightIcon } from "./icons";

const edge =
  "pointer-events-auto absolute top-1/2 z-10 flex h-28 -translate-y-1/2 items-center justify-center transition focus-visible:outline-2 focus-visible:outline-current disabled:pointer-events-none [&>svg]:opacity-50 [&>svg]:transition hover:[&>svg]:opacity-100 focus-visible:[&>svg]:opacity-100 disabled:[&>svg]:opacity-15";

// The page-turn controls: a faint chevron in each side margin, in the page's
// own ink, tall enough to hit without aiming. `slim` fits them in the 24px a
// PDF page leaves at each side; `width` keeps them off a scrollbar; and
// `backing` keeps them readable where a zoomed page runs underneath.
export function PageEdges({
  onPrev,
  onNext,
  atStart = false,
  atEnd = false,
  hidden,
  slim = false,
  width,
  backing,
}: {
  onPrev: () => void;
  onNext: () => void;
  atStart?: boolean;
  atEnd?: boolean;
  hidden: boolean;
  slim?: boolean;
  width?: number;
  backing?: string;
}) {
  const { t } = useI18n();
  const gone = hidden ? "pointer-events-none !opacity-0" : "";
  const size = slim ? "w-6" : "w-10 rounded-lg hover:bg-current/10";
  return (
    <div className="pointer-events-none absolute inset-y-0 left-0 w-full" style={{ width }}>
      <button
        type="button"
        aria-label={t.reader.previousPage}
        onClick={onPrev}
        disabled={atStart}
        style={{ background: backing }}
        className={`${edge} ${size} ${slim ? "left-0 rounded-r-md" : "left-1.5"} ${gone}`}
      >
        <ChevronLeftIcon className="h-5 w-5" />
      </button>
      <button
        type="button"
        aria-label={t.reader.nextPage}
        onClick={onNext}
        disabled={atEnd}
        style={{ background: backing }}
        className={`${edge} ${size} ${slim ? "right-0 rounded-l-md" : "right-1.5"} ${gone}`}
      >
        <ChevronRightIcon className="h-5 w-5" />
      </button>
    </div>
  );
}

// A bookmarked page wears a gold ribbon, hung from the top of the window in
// the sliver of margin outside the header's controls. The header's button
// says it in words.
export function BookmarkRibbon() {
  return (
    <span
      aria-hidden="true"
      data-testid="bookmark-ribbon"
      className="pointer-events-none absolute right-[3px] top-0 z-30 h-14 w-2.5 bg-gold-500 [clip-path:polygon(0_0,100%_0,100%_100%,50%_88%,0_100%)]"
    />
  );
}
