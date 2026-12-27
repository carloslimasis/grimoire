import { useEffect, useId, useRef, useState } from "react";
import { useI18n } from "../i18n";
import { platformLabel } from "../lib/platforms";
import type { GroupKey, SortKey, StatusKey } from "../lib/shelf";
import { ChevronDownIcon, FilterIcon } from "./icons";
import Segmented, { type Option } from "./Segmented";

const SORT_KEYS: SortKey[] = ["recent", "title", "author", "added"];
const STATUS_KEYS: StatusKey[] = ["all", "unread", "finished"];

const quiet =
  "h-9 cursor-pointer rounded-lg text-[13px] text-ink-700 transition hover:bg-parchment-200/60 focus-visible:outline-2 focus-visible:outline-arcane-500 dark:text-parchment-dark-300 dark:hover:bg-midnight-700 dark:focus-visible:outline-arcane-300";

// A native select without its box: the choice in words and one chevron.
function QuietSelect<V extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: V;
  options: Option<V>[];
  onChange: (value: V) => void;
}) {
  return (
    <span className="relative">
      <select
        aria-label={label}
        title={label}
        value={value}
        onChange={(e) => onChange(e.target.value as V)}
        className={`${quiet} appearance-none bg-transparent pl-2.5 pr-7 dark:[color-scheme:dark]`}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      <ChevronDownIcon className="pointer-events-none absolute right-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-ink-500 dark:text-parchment-dark-500" />
    </span>
  );
}

export interface ShelfFilters {
  status: StatusKey;
  platform: string | null;
  format: string | null;
}

// Everything that narrows or arranges the Shelf, on one quiet line: what's
// used most is in sight, format and grouping are behind "Filter". Platforms
// and formats come from the books actually there, so no choice matches
// nothing, and one that can't narrow anything isn't offered.
export default function ShelfControls({
  platforms,
  formats,
  filters,
  onFilter,
  sort,
  group,
  onView,
}: {
  platforms: string[];
  formats: string[];
  filters: ShelfFilters;
  onFilter: (patch: Partial<ShelfFilters>) => void;
  sort: SortKey;
  group: GroupKey;
  onView: (view: { sort: SortKey; group: GroupKey }) => void;
}) {
  const { t } = useI18n();
  const s = t.shelf;
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <Segmented
        layout="bare"
        label={s.show}
        options={STATUS_KEYS.map((k) => ({ value: k, label: s.status[k] }))}
        value={filters.status}
        onChange={(status) => onFilter({ status })}
      />
      {platforms.length > 1 && (
        <QuietSelect
          label={s.platform}
          value={filters.platform ?? ""}
          options={[
            { value: "", label: s.allPlatforms },
            ...platforms.map((p) => ({ value: p, label: platformLabel(p) })),
          ]}
          onChange={(p) => onFilter({ platform: p || null })}
        />
      )}
      <QuietSelect
        label={s.sortBy}
        value={sort}
        options={SORT_KEYS.map((k) => ({ value: k, label: s.sort[k] }))}
        onChange={(k) => onView({ sort: k, group })}
      />
      <FilterMenu
        formats={formats}
        format={filters.format}
        onFormat={(format) => onFilter({ format })}
        group={group}
        onGroup={(g) => onView({ sort, group: g })}
      />
    </div>
  );
}

function FilterMenu({
  formats,
  format,
  onFormat,
  group,
  onGroup,
}: {
  formats: string[];
  format: string | null;
  onFormat: (format: string | null) => void;
  group: GroupKey;
  onGroup: (group: GroupKey) => void;
}) {
  const { t } = useI18n();
  const s = t.shelf;
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const panelId = useId();

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setOpen(false);
      buttonRef.current?.focus();
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <div ref={rootRef} className="relative">
      <button
        ref={buttonRef}
        type="button"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => setOpen((o) => !o)}
        className={`${quiet} flex items-center gap-1.5 px-2.5`}
      >
        <FilterIcon className="h-4 w-4" />
        {s.filter} {/* A filter left on hides books, so it says so while closed. */}
        {format && (
          <span className="font-medium text-arcane-600 dark:text-arcane-200">
            {format.toUpperCase()}
          </span>
        )}
      </button>
      {open && (
        <fieldset
          id={panelId}
          aria-label={s.filter}
          className="absolute right-0 top-full z-30 mt-1 flex w-max max-w-[90vw] flex-col gap-4 rounded-xl border border-parchment-200 bg-parchment-50 p-4 shadow-lg dark:border-midnight-600 dark:bg-midnight-700"
        >
          {formats.length > 1 && (
            <Segmented
              label={s.format}
              options={[
                { value: "", label: s.allFormats },
                ...formats.map((f) => ({ value: f, label: f.toUpperCase() })),
              ]}
              value={format ?? ""}
              onChange={(f) => onFormat(f || null)}
            />
          )}
          <Segmented
            label={s.groupBy}
            options={[
              { value: "none" as GroupKey, label: s.noGrouping },
              { value: "platform" as GroupKey, label: s.byPlatform },
            ]}
            value={group}
            onChange={onGroup}
          />
        </fieldset>
      )}
    </div>
  );
}
