import { type CSSProperties, type ReactNode, useEffect, useId } from "react";
import { useI18n } from "../i18n";
import type { Messages } from "../i18n/en";
import {
  DEFAULT_TYPOGRAPHY,
  LINE_HEIGHTS,
  MAX_FONT_SIZE,
  MIN_FONT_SIZE,
  stepFontSize,
} from "../lib/readerSettings";
import { READING_COLORS } from "../lib/readingColors";
import type { Typography } from "../types";
import { CloseIcon, LinesIcon, MarginsIcon } from "./icons";
import LanguageSetting from "./LanguageSetting";

interface Option<V> {
  value: V;
  label: string;
  /** Drawn instead of the label, which stays as the option's name. */
  icon?: ReactNode;
  style?: CSSProperties;
}

const iconSize = "h-[18px] w-[18px]";

function options(t: Messages["settings"]) {
  return {
    // Each written in the typeface it stands for.
    fonts: [
      { value: "serif", label: t.fonts.serif, style: { fontFamily: "var(--font-display)" } },
      { value: "sans", label: t.fonts.sans },
      { value: "publisher", label: t.fonts.publisher, style: { fontFamily: "Georgia, serif" } },
    ] as Option<Typography["font"]>[],
    margins: [
      { value: "narrow", label: t.marginOptions.narrow, inset: 1.5 },
      { value: "normal", label: t.marginOptions.normal, inset: 4 },
      { value: "wide", label: t.marginOptions.wide, inset: 6.5 },
    ].map(({ inset, ...o }) => ({
      ...o,
      icon: <MarginsIcon inset={inset} className={iconSize} />,
    })) as Option<Typography["margins"]>[],
    alignment: [
      {
        value: false,
        label: t.alignLeft,
        icon: <LinesIcon ends={[20, 15, 20, 12]} className={iconSize} />,
      },
      {
        value: true,
        label: t.alignJustified,
        icon: <LinesIcon ends={[20, 20, 20, 20]} className={iconSize} />,
      },
    ] as Option<boolean>[],
    flow: [
      { value: "paginated", label: t.flow.paginated },
      { value: "scrolled", label: t.flow.scrolled },
    ] as Option<Typography["flow"]>[],
    spread: [
      { value: "single", label: t.spread.single, icon: <span aria-hidden="true">1</span> },
      { value: "auto", label: t.spread.auto, icon: <span aria-hidden="true">2</span> },
    ] as Option<Typography["spread"]>[],
    themes: [
      { value: "auto", label: t.themes.auto },
      { value: "light", label: t.themes.light },
      { value: "sepia", label: t.themes.sepia },
      { value: "dark", label: t.themes.dark },
    ] as Option<Typography["theme"]>[],
    lineHeights: LINE_HEIGHTS.map((l, i) => ({
      value: l.value,
      label: t.lineHeights[l.key],
      icon: <LinesIcon ends={[20, 20, 20, 20].slice(i)} className={iconSize} />,
    })),
  };
}

const legendClass = "text-[12.5px] text-ink-500 dark:text-parchment-dark-500";

const segment =
  "flex h-8 cursor-pointer items-center justify-center rounded-md text-[12.5px] text-ink-700 transition hover:text-ink-900 peer-checked:bg-arcane-500/12 peer-checked:font-medium peer-checked:text-arcane-600 peer-focus-visible:outline-2 peer-focus-visible:outline-arcane-500 dark:text-parchment-dark-300 dark:hover:text-parchment-dark-100 dark:peer-checked:bg-arcane-300/20 dark:peer-checked:text-arcane-200 dark:peer-focus-visible:outline-arcane-300";

// A set of mutually exclusive options: native radio buttons (keyboard and
// screen-reader behaviour for free), drawn as a segmented control — under its
// name, or beside it in a compact row.
function Segmented<V extends string | number | boolean>({
  label,
  options,
  value,
  onChange,
  row = false,
}: {
  label: string;
  options: readonly Option<V>[];
  value: V;
  onChange: (value: V) => void;
  row?: boolean;
}) {
  const name = useId();
  const labelId = useId();
  return (
    <div
      role="radiogroup"
      aria-labelledby={labelId}
      className={row ? "flex items-center justify-between gap-3" : "flex flex-col gap-2"}
    >
      <span
        id={labelId}
        className={row ? "text-[13px] text-ink-900 dark:text-parchment-dark-100" : legendClass}
      >
        {label}
      </span>
      <div className="flex flex-none rounded-lg border border-parchment-200 p-0.5 dark:border-midnight-600">
        {options.map((o) => (
          <label
            key={String(o.value)}
            title={o.icon ? o.label : undefined}
            className={row ? "" : "flex-1"}
          >
            <input
              type="radio"
              name={name}
              checked={o.value === value}
              onChange={() => onChange(o.value)}
              className="peer sr-only"
            />
            <span className={`${segment} ${o.icon ? "w-9" : "px-2.5"}`} style={o.style}>
              {o.icon}
              <span className={o.icon ? "sr-only" : ""}>{o.label}</span>
            </span>
          </label>
        ))}
      </div>
    </div>
  );
}

// The page-colour choice: a scrap of each page, in its own colours ("Auto"
// shows both halves of the light/dark pair it follows).
function PageColour({
  value,
  onChange,
}: {
  value: Typography["theme"];
  onChange: (theme: Typography["theme"]) => void;
}) {
  const name = useId();
  const { t } = useI18n();
  const { light, dark } = READING_COLORS;
  return (
    <fieldset>
      <legend className={`mb-2 ${legendClass}`}>{t.settings.pageColour}</legend>
      <div className="flex gap-2">
        {options(t.settings).themes.map((o) => {
          const colors = o.value === "auto" ? null : READING_COLORS[o.value];
          return (
            <label key={o.value} className="group flex-1 cursor-pointer">
              <input
                type="radio"
                name={name}
                checked={value === o.value}
                onChange={() => onChange(o.value)}
                className="peer sr-only"
              />
              <span
                aria-hidden="true"
                className="flex h-12 items-center justify-center rounded-lg border border-black/10 font-display text-[15px] ring-arcane-500 ring-offset-2 ring-offset-parchment-50 transition peer-checked:ring-2 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-4 peer-focus-visible:outline-arcane-500 dark:border-white/15 dark:ring-arcane-300 dark:ring-offset-midnight-800 dark:peer-focus-visible:outline-arcane-300"
                style={
                  colors
                    ? { background: colors.background, color: colors.color }
                    : {
                        background: `linear-gradient(90deg, ${light.background} 50%, ${dark.background} 50%)`,
                      }
                }
              >
                {colors ? (
                  "Aa"
                ) : (
                  <>
                    <span style={{ color: light.color }}>A</span>
                    <span style={{ color: dark.color }}>a</span>
                  </>
                )}
              </span>
              <span className="mt-1.5 block text-center text-[12px] text-ink-500 peer-checked:font-medium peer-checked:text-ink-900 dark:text-parchment-dark-500 dark:peer-checked:text-parchment-dark-100">
                {o.label}
              </span>
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}

const stepButton =
  "flex h-8 w-8 flex-none items-center justify-center rounded-md font-display text-ink-700 transition hover:bg-parchment-200/60 focus-visible:outline-2 focus-visible:outline-arcane-500 disabled:opacity-40 dark:text-parchment-dark-300 dark:hover:bg-midnight-700 dark:focus-visible:outline-arcane-300";

// How reflowable books look (ROADMAP items 10 and 13). Every control applies
// at once, so on a wide window the panel stands beside the text, which
// reflows next to it, instead of covering what is being adjusted; a narrow
// window has no room for both and gets it on top. It stays open while the
// reader turns pages, until its button, its ✕ or Escape.
export default function ReaderSettingsPanel({
  typography: t,
  onChange,
  onClose,
}: {
  typography: Typography;
  onChange: (patch: Partial<Typography>) => void;
  onClose: () => void;
}) {
  const sizeId = useId();
  const { t: m } = useI18n();
  const s = m.settings;
  const o = options(s);
  const isDefault = (Object.keys(DEFAULT_TYPOGRAPHY) as (keyof Typography)[]).every(
    (k) => t[k] === DEFAULT_TYPOGRAPHY[k],
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <aside
      aria-label={m.reader.settings}
      className="absolute inset-y-0 right-0 z-30 flex w-80 max-w-[90vw] flex-none flex-col gap-5 overflow-y-auto border-l border-parchment-200 bg-parchment-50 px-5 py-4 shadow-xl lg:relative lg:shadow-none dark:border-midnight-600 dark:bg-midnight-800"
    >
      <div className="flex items-center justify-between">
        <h2 className="text-[14px] font-semibold text-ink-900 dark:text-parchment-dark-100">
          {s.title}
        </h2>
        <button
          type="button"
          onClick={onClose}
          aria-label={m.common.close}
          title={m.common.close}
          className={`-mr-2 ${stepButton}`}
        >
          <CloseIcon className="h-4 w-4" />
        </button>
      </div>

      <PageColour value={t.theme} onChange={(theme) => onChange({ theme })} />

      <div className="flex flex-col gap-1.5">
        <div className="flex items-baseline justify-between">
          <label htmlFor={sizeId} className={legendClass}>
            {s.textSize}
          </label>
          <output
            htmlFor={sizeId}
            className="text-[12.5px] font-medium tabular-nums text-ink-900 dark:text-parchment-dark-100"
          >
            {t.font_size}%
          </output>
        </div>
        <div className="-mx-2 flex items-center gap-1.5">
          <button
            type="button"
            aria-label={s.smallerText}
            disabled={t.font_size <= MIN_FONT_SIZE}
            onClick={() => onChange({ font_size: stepFontSize(t.font_size, -1) })}
            className={`${stepButton} text-[13px]`}
          >
            A
          </button>
          <input
            id={sizeId}
            type="range"
            min={MIN_FONT_SIZE}
            max={MAX_FONT_SIZE}
            step={10}
            value={t.font_size}
            aria-valuetext={`${t.font_size}%`}
            onChange={(e) => onChange({ font_size: Number(e.target.value) })}
            className="h-1 min-w-0 flex-1 cursor-pointer accent-arcane-500 dark:accent-arcane-300"
          />
          <button
            type="button"
            aria-label={s.largerText}
            disabled={t.font_size >= MAX_FONT_SIZE}
            onClick={() => onChange({ font_size: stepFontSize(t.font_size, 1) })}
            className={`${stepButton} text-[19px]`}
          >
            A
          </button>
        </div>
      </div>

      <Segmented
        label={s.font}
        options={o.fonts}
        value={t.font}
        onChange={(font) => onChange({ font })}
      />

      <div className="flex flex-col gap-3 border-t border-parchment-200 pt-5 dark:border-midnight-600">
        <Segmented
          row
          label={s.lineSpacing}
          options={o.lineHeights}
          value={t.line_height}
          onChange={(line_height) => onChange({ line_height })}
        />
        <Segmented
          row
          label={s.margins}
          options={o.margins}
          value={t.margins}
          onChange={(margins) => onChange({ margins })}
        />
        <Segmented
          row
          label={s.alignment}
          options={o.alignment}
          value={t.justify}
          onChange={(justify) => onChange({ justify })}
        />
        <Segmented
          row
          label={s.layout}
          options={o.flow}
          value={t.flow}
          onChange={(flow) => onChange({ flow })}
        />
        {t.flow === "paginated" && (
          <Segmented
            row
            label={s.pagesPerScreen}
            options={o.spread}
            value={t.spread}
            onChange={(spread) => onChange({ spread })}
          />
        )}
      </div>

      <div className="mt-auto flex flex-col gap-4 border-t border-parchment-200 pt-5 dark:border-midnight-600">
        <LanguageSetting />
        <button
          type="button"
          disabled={isDefault}
          onClick={() => onChange(DEFAULT_TYPOGRAPHY)}
          className="self-center rounded-md px-3 py-1.5 text-[12.5px] font-medium text-arcane-500 transition hover:bg-parchment-200/60 focus-visible:outline-2 focus-visible:outline-arcane-500 disabled:text-ink-500 disabled:opacity-60 disabled:hover:bg-transparent dark:text-arcane-300 dark:hover:bg-midnight-700 dark:disabled:text-parchment-dark-500"
        >
          {s.restoreDefaults}
        </button>
      </div>
    </aside>
  );
}
