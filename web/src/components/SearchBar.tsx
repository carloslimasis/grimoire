import { useI18n } from "../i18n";
import { SearchIcon } from "./icons";

export default function SearchBar({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="relative w-full sm:w-72">
      <SearchIcon className="pointer-events-none absolute left-3.5 top-1/2 h-[15px] w-[15px] -translate-y-1/2 text-ink-400 dark:text-parchment-dark-500" />
      <input
        type="search"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={t.shelf.searchPlaceholder}
        aria-label={t.shelf.searchLabel}
        className="w-full rounded-xl border border-parchment-200 bg-white px-3 py-2.5 pl-9 text-[13.5px] text-ink-900 placeholder:text-ink-400 focus:border-arcane-500 focus:outline-none focus:ring-2 focus:ring-arcane-500/15 dark:border-midnight-600 dark:bg-midnight-700 dark:text-parchment-dark-100 dark:placeholder:text-parchment-dark-500 dark:focus:border-arcane-300 dark:focus:ring-arcane-300/20"
      />
    </div>
  );
}
