// The Interface Language (CONTEXT.md): the language of the Reader's own text.
// "auto" follows the operating system's preferred languages, as the webview
// reports them in navigator.languages; the choice is saved in
// reader-settings.json and applies at once.
import { createContext, type ReactNode, useCallback, useContext, useEffect, useState } from "react";
import { getSettings, saveLanguage } from "../api/client";
import type { LanguagePreference } from "../types";
import en, { type Messages } from "./en";
import ptBR from "./pt-BR";

export type Language = "en" | "pt-BR";

const MESSAGES: Record<Language, Messages> = { en, "pt-BR": ptBR };

/** Each language's name in itself, as the language option lists it. */
export const LANGUAGE_NAMES: Record<Language, string> = { "pt-BR": "Português", en: "English" };

/**
 * The language "auto" means for these preferred languages (most preferred
 * first): the first one the Reader has, any Portuguese counting as pt-BR,
 * else English.
 */
export function resolveLanguage(
  preference: LanguagePreference,
  preferred: readonly string[],
): Language {
  if (preference !== "auto") return preference;
  for (const tag of preferred) {
    const primary = tag.toLowerCase().split("-")[0];
    if (primary === "pt") return "pt-BR";
    if (primary === "en") return "en";
  }
  return "en";
}

function systemLanguages(): readonly string[] {
  if (typeof navigator === "undefined") return [];
  return navigator.languages?.length ? navigator.languages : [navigator.language];
}

interface I18n {
  t: Messages;
  /** The language in use, also the locale for Intl formatting. */
  language: Language;
  preference: LanguagePreference;
  /** What "auto" resolves to right now. */
  systemLanguage: Language;
  setPreference: (preference: LanguagePreference) => void;
}

// Without a provider (unit tests of single components) everything is English.
const I18nContext = createContext<I18n>({
  t: en,
  language: "en",
  preference: "auto",
  systemLanguage: "en",
  setPreference: () => {},
});

export function useI18n(): I18n {
  return useContext(I18nContext);
}

/**
 * Loads the saved preference before rendering anything, so the first screen
 * is already in the right language (the settings come from the app's own
 * local server, so the wait is a few milliseconds).
 */
export function I18nProvider({ children }: { children: ReactNode }) {
  const [preference, setPreferenceState] = useState<LanguagePreference | null>(null);
  const [preferred, setPreferred] = useState(systemLanguages);

  useEffect(() => {
    let cancelled = false;
    getSettings()
      .then((s) => {
        if (!cancelled) setPreferenceState(s.language ?? "auto");
      })
      .catch(() => {
        if (!cancelled) setPreferenceState("auto");
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // The OS language can change while the app is open.
  useEffect(() => {
    const onChange = () => setPreferred(systemLanguages());
    window.addEventListener("languagechange", onChange);
    return () => window.removeEventListener("languagechange", onChange);
  }, []);

  const systemLanguage = resolveLanguage("auto", preferred);
  const language = resolveLanguage(preference ?? "auto", preferred);

  useEffect(() => {
    document.documentElement.lang = language;
  }, [language]);

  const setPreference = useCallback((next: LanguagePreference) => {
    setPreferenceState(next);
    saveLanguage(next).catch(() => {
      // Best-effort: the language still applies for this session.
    });
  }, []);

  if (preference === null) return null;
  return (
    <I18nContext.Provider
      value={{ t: MESSAGES[language], language, preference, systemLanguage, setPreference }}
    >
      {children}
    </I18nContext.Provider>
  );
}
