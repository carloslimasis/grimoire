const formats = ["epub", "pdf"] as const;

const platformLabels: Record<string, string> = {
  manning: "Manning",
  pragprog: "Pragprog",
  "casa-do-codigo": "Casa do Código",
  "humble-bundle": "Humble Bundle",
  leanpub: "Leanpub",
};

function chipClass(active: boolean): string {
  const base = "rounded-full border px-3 py-1 text-xs font-medium transition";
  return active
    ? `${base} border-sky-500 bg-sky-500 text-white`
    : `${base} border-neutral-300 bg-white text-neutral-600 hover:border-sky-400 dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-300`;
}

export default function FilterBar({
  platforms,
  activePlatform,
  onPlatformChange,
  activeFormat,
  onFormatChange,
}: {
  platforms: string[];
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
      <span className="mx-1 h-4 w-px bg-neutral-300 dark:bg-neutral-700" aria-hidden="true" />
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
