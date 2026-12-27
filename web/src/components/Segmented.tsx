import { type CSSProperties, type ReactNode, useId } from "react";

export interface Option<V> {
  value: V;
  label: string;
  /** Drawn instead of the label, which stays as the option's name. */
  icon?: ReactNode;
  style?: CSSProperties;
}

export const legendClass = "text-[12.5px] text-ink-500 dark:text-parchment-dark-500";

const segment =
  "flex h-8 cursor-pointer items-center justify-center whitespace-nowrap rounded-md text-[12.5px] text-ink-700 transition hover:text-ink-900 peer-checked:bg-arcane-500/12 peer-checked:font-medium peer-checked:text-arcane-600 peer-focus-visible:outline-2 peer-focus-visible:outline-arcane-500 dark:text-parchment-dark-300 dark:hover:text-parchment-dark-100 dark:peer-checked:bg-arcane-300/20 dark:peer-checked:text-arcane-200 dark:peer-focus-visible:outline-arcane-300";

// A set of mutually exclusive options: native radio buttons (keyboard and
// screen-reader behaviour for free), drawn as a segmented control.
export default function Segmented<V extends string | number | boolean>({
  label,
  options,
  value,
  onChange,
  layout = "stack",
}: {
  label: string;
  options: readonly Option<V>[];
  value: V;
  onChange: (value: V) => void;
  /** Under its name, beside it in a compact row, or with the name unseen. */
  layout?: "stack" | "row" | "bare";
}) {
  const name = useId();
  const labelId = useId();
  const row = layout === "row";
  return (
    <div
      role="radiogroup"
      aria-labelledby={labelId}
      className={row ? "flex items-center justify-between gap-3" : "flex flex-col gap-2"}
    >
      <span
        id={labelId}
        className={
          layout === "bare"
            ? "sr-only"
            : row
              ? "text-[13px] text-ink-900 dark:text-parchment-dark-100"
              : legendClass
        }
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
