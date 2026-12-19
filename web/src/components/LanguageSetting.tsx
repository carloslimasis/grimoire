import { useId } from "react";
import { LANGUAGE_NAMES, type Language, useI18n } from "../i18n";
import type { LanguagePreference } from "../types";

const ORDER: Language[] = ["pt-BR", "en"];

// The Interface Language choice. Its label is in both languages, so someone
// who ends up in the wrong one can still find the way back; each language is
// named in itself, and "Automatic" shows what it resolves to right now.
export default function LanguageSetting({ className = "" }: { className?: string }) {
  const { t, preference, systemLanguage, setPreference } = useI18n();
  const id = useId();
  return (
    <div className={`flex flex-col gap-1.5 ${className}`}>
      <label
        htmlFor={id}
        className="text-[11px] font-semibold uppercase tracking-[0.12em] text-ink-500 dark:text-parchment-dark-500"
      >
        Idioma / Language
      </label>
      <select
        id={id}
        value={preference}
        onChange={(e) => setPreference(e.target.value as LanguagePreference)}
        className="rounded-lg border border-parchment-200 bg-transparent px-2.5 py-1.5 text-[12.5px] text-ink-700 focus:border-arcane-500 focus:outline-none dark:border-midnight-600 dark:text-parchment-dark-300 dark:[color-scheme:dark]"
      >
        <option value="auto">{t.language.auto(LANGUAGE_NAMES[systemLanguage])}</option>
        {ORDER.map((l) => (
          <option key={l} value={l}>
            {LANGUAGE_NAMES[l]}
          </option>
        ))}
      </select>
    </div>
  );
}
