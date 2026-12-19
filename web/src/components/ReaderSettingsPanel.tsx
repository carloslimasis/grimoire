import { useEffect, useId, useRef } from "react";
import { useI18n } from "../i18n";
import type { Messages } from "../i18n/en";
import { LINE_HEIGHTS, MAX_FONT_SIZE, MIN_FONT_SIZE, stepFontSize } from "../lib/readerSettings";
import { READING_COLORS } from "../lib/readingColors";
import type { Typography } from "../types";
import LanguageSetting from "./LanguageSetting";

type Option<V> = { value: V; label: string };

function options(t: Messages["settings"]) {
  return {
    fonts: [
      { value: "serif", label: t.fonts.serif },
      { value: "sans", label: t.fonts.sans },
      { value: "publisher", label: t.fonts.publisher },
    ] as Option<Typography["font"]>[],
    margins: [
      { value: "narrow", label: t.marginOptions.narrow },
      { value: "normal", label: t.marginOptions.normal },
      { value: "wide", label: t.marginOptions.wide },
    ] as Option<Typography["margins"]>[],
    alignment: [
      { value: false, label: t.alignLeft },
      { value: true, label: t.alignJustified },
    ] as Option<boolean>[],
    flow: [
      { value: "paginated", label: t.flow.paginated },
      { value: "scrolled", label: t.flow.scrolled },
    ] as Option<Typography["flow"]>[],
    spread: [
      { value: "auto", label: t.spread.auto },
      { value: "single", label: t.spread.single },
    ] as Option<Typography["spread"]>[],
    themes: [
      { value: "auto", label: t.themes.auto },
      { value: "light", label: t.themes.light },
      { value: "sepia", label: t.themes.sepia },
      { value: "dark", label: t.themes.dark },
    ] as Option<Typography["theme"]>[],
    lineHeights: LINE_HEIGHTS.map((l) => ({ value: l.value, label: t.lineHeights[l.key] })),
  };
}

const legendClass =
  "mb-1.5 text-[11px] font-semibold uppercase tracking-[0.12em] text-ink-500 dark:text-parchment-dark-500";

const stepButton =
  "flex h-8 w-10 items-center justify-center rounded-md border border-parchment-200 text-ink-700 transition hover:bg-parchment-200/60 disabled:opacity-40 dark:border-midnight-600 dark:text-parchment-dark-300 dark:hover:bg-midnight-800";

// A row of mutually exclusive options: native radio buttons (keyboard and
// screen-reader behaviour for free), drawn as a segmented control.
function Segmented<V extends string | number | boolean>({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: readonly Option<V>[];
  value: V;
  onChange: (value: V) => void;
}) {
  const name = useId();
  return (
    <fieldset>
      <legend className={legendClass}>{label}</legend>
      <div className="flex rounded-lg bg-parchment-200/60 p-0.5 dark:bg-midnight-800">
        {options.map((o) => (
          <label key={String(o.value)} className="flex-1">
            <input
              type="radio"
              name={name}
              checked={o.value === value}
              onChange={() => onChange(o.value)}
              className="peer sr-only"
            />
            <span className="block cursor-pointer rounded-md px-2 py-1.5 text-center text-[12.5px] text-ink-700 transition hover:text-ink-900 peer-checked:bg-white peer-checked:font-semibold peer-checked:text-ink-900 peer-checked:shadow-sm peer-focus-visible:outline-2 peer-focus-visible:outline-arcane-500 dark:text-parchment-dark-300 dark:hover:text-parchment-dark-100 dark:peer-checked:bg-midnight-600 dark:peer-checked:text-parchment-dark-100">
              {o.label}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}

// The page-colour choice, with a swatch of each palette ("Auto" shows both
// halves of the light/dark pair it follows).
function PageColour({
  value,
  onChange,
}: {
  value: Typography["theme"];
  onChange: (theme: Typography["theme"]) => void;
}) {
  const name = useId();
  const { t } = useI18n();
  const themes = options(t.settings).themes;
  return (
    <fieldset>
      <legend className={legendClass}>{t.settings.pageColour}</legend>
      <div className="flex gap-2">
        {themes.map((o) => {
          const swatch = o.value === "auto" ? null : READING_COLORS[o.value];
          return (
            <label key={o.value} className="flex-1">
              <input
                type="radio"
                name={name}
                checked={value === o.value}
                onChange={() => onChange(o.value)}
                className="peer sr-only"
              />
              <span className="flex cursor-pointer flex-col items-center gap-1 rounded-lg border border-parchment-200 py-1.5 text-[11.5px] text-ink-700 transition hover:border-parchment-300 peer-checked:border-arcane-500 peer-checked:text-ink-900 peer-focus-visible:outline-2 peer-focus-visible:outline-arcane-500 dark:border-midnight-600 dark:text-parchment-dark-300 dark:peer-checked:border-arcane-300 dark:peer-checked:text-parchment-dark-100">
                <span
                  aria-hidden="true"
                  className="flex h-6 w-6 items-center justify-center rounded-full border border-black/10 text-[11px] font-semibold"
                  style={
                    swatch
                      ? { background: swatch.background, color: swatch.color }
                      : {
                          background: `linear-gradient(135deg, ${READING_COLORS.light.background} 50%, ${READING_COLORS.dark.background} 50%)`,
                        }
                  }
                >
                  {swatch ? "A" : ""}
                </span>
                {o.label}
              </span>
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}

// The reading settings popover (ROADMAP item 10). Every control applies at
// once — the book re-lays out behind the panel — and it closes on Escape or a
// click outside it (other than on its own toggle button, which toggles).
export default function ReaderSettingsPanel({
  typography: t,
  onChange,
  onClose,
}: {
  typography: Typography;
  onChange: (patch: Partial<Typography>) => void;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const { t: m } = useI18n();
  const s = m.settings;
  const o = options(s);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Element;
      if (ref.current?.contains(target) || target.closest?.("[data-settings-toggle]")) return;
      onClose();
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, [onClose]);

  return (
    <div
      ref={ref}
      role="dialog"
      aria-labelledby={titleId}
      className="absolute right-4 top-2 z-30 flex max-h-[calc(100%-1rem)] w-80 flex-col gap-4 overflow-y-auto rounded-2xl border border-parchment-200 bg-white p-4 shadow-[0_18px_40px_-16px_rgba(20,14,8,.45)] dark:border-midnight-600 dark:bg-midnight-700"
    >
      <h2 id={titleId} className="sr-only">
        {m.reader.settings}
      </h2>

      <PageColour value={t.theme} onChange={(theme) => onChange({ theme })} />
      <Segmented
        label={s.font}
        options={o.fonts}
        value={t.font}
        onChange={(font) => onChange({ font })}
      />

      <div>
        <span className={`block ${legendClass}`}>{s.textSize}</span>
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-label={s.smallerText}
            disabled={t.font_size <= MIN_FONT_SIZE}
            onClick={() => onChange({ font_size: stepFontSize(t.font_size, -1) })}
            className={stepButton}
          >
            <span className="text-[12px]">A</span>
          </button>
          <output
            aria-live="polite"
            className="flex-1 text-center text-[13px] tabular-nums text-ink-900 dark:text-parchment-dark-100"
          >
            {t.font_size}%
          </output>
          <button
            type="button"
            aria-label={s.largerText}
            disabled={t.font_size >= MAX_FONT_SIZE}
            onClick={() => onChange({ font_size: stepFontSize(t.font_size, 1) })}
            className={stepButton}
          >
            <span className="text-[16px]">A</span>
          </button>
        </div>
      </div>

      <Segmented
        label={s.lineSpacing}
        options={o.lineHeights}
        value={t.line_height}
        onChange={(line_height) => onChange({ line_height })}
      />
      <Segmented
        label={s.margins}
        options={o.margins}
        value={t.margins}
        onChange={(margins) => onChange({ margins })}
      />
      <Segmented
        label={s.alignment}
        options={o.alignment}
        value={t.justify}
        onChange={(justify) => onChange({ justify })}
      />
      <Segmented
        label={s.layout}
        options={o.flow}
        value={t.flow}
        onChange={(flow) => onChange({ flow })}
      />
      {t.flow === "paginated" && (
        <Segmented
          label={s.pagesPerScreen}
          options={o.spread}
          value={t.spread}
          onChange={(spread) => onChange({ spread })}
        />
      )}
      <LanguageSetting />
    </div>
  );
}
