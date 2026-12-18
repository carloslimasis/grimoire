const platformLabels: Record<string, string> = {
  manning: "Manning",
  pragprog: "Pragprog",
  "casa-do-codigo": "Casa do Código",
  "humble-bundle": "Humble Bundle",
  leanpub: "Leanpub",
};

function chipClass(active: boolean): string {
  const base = "rounded-full border px-3.5 py-1.5 text-xs font-medium transition";
  return active
    ? `${base} border-arcane-500 bg-arcane-500 text-parchment-100 dark:border-arcane-300 dark:bg-arcane-300 dark:text-midnight-900`
    : `${base} border-parchment-200 bg-transparent text-ink-700 hover:bg-parchment-200/60 dark:border-midnight-600 dark:text-parchment-dark-300 dark:hover:bg-midnight-700`;
}

// Platforms and formats are both derived from the books actually present, so
// a chip never offers a filter that would match nothing.
export default function FilterBar({
  platforms,
  formats,
  activePlatform,
  onPlatformChange,
  activeFormat,
  onFormatChange,
}: {
  platforms: string[];
  formats: string[];
  activePlatform: string | null;
  onPlatformChange: (platform: string | null) => void;
  activeFormat: string | null;
  onFormatChange: (format: string | null) => void;
}) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <button
        type="button"
        className={chipClass(activePlatform === null)}
        onClick={() => onPlatformChange(null)}
      >
        All platforms
      </button>
      {platforms.map((p) => (
        <button
          key={p}
          type="button"
          className={chipClass(activePlatform === p)}
          onClick={() => onPlatformChange(activePlatform === p ? null : p)}
        >
          {platformLabels[p] ?? p}
        </button>
      ))}
      <span className="mx-1 h-4 w-px bg-parchment-200 dark:bg-midnight-600" aria-hidden="true" />
      {formats.map((f) => (
        <button
          key={f}
          type="button"
          className={chipClass(activeFormat === f)}
          onClick={() => onFormatChange(activeFormat === f ? null : f)}
        >
          {f.toUpperCase()}
        </button>
      ))}
    </div>
  );
}
