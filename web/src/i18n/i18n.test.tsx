import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getSettings, saveLanguage } from "../api/client";
import LanguageSetting from "../components/LanguageSetting";
import { DEFAULT_TYPOGRAPHY } from "../lib/readerSettings";
import { I18nProvider, resolveLanguage, useI18n } from ".";
import en from "./en";
import ptBR from "./pt-BR";

vi.mock("../api/client", () => ({
  getSettings: vi.fn(),
  saveLanguage: vi.fn().mockResolvedValue(undefined),
}));

describe("resolveLanguage", () => {
  it.each([
    [["pt-BR", "en-US"], "pt-BR"],
    [["pt-PT"], "pt-BR"],
    [["pt"], "pt-BR"],
    [["en-GB", "pt-BR"], "en"],
    [["de-DE", "pt-BR"], "pt-BR"],
    [["de-DE", "fr"], "en"],
    [[], "en"],
  ])("auto with %j → %s", (preferred, want) => {
    expect(resolveLanguage("auto", preferred)).toBe(want);
  });

  it("uses an explicit choice whatever the system says", () => {
    expect(resolveLanguage("en", ["pt-BR"])).toBe("en");
    expect(resolveLanguage("pt-BR", ["en-US"])).toBe("pt-BR");
  });
});

describe("messages", () => {
  // tsc already requires the same keys; this also catches an empty string.
  it("has every pt-BR text filled in", () => {
    const walk = (a: object, b: object, path: string) => {
      for (const [k, v] of Object.entries(a)) {
        const other = (b as Record<string, unknown>)[k];
        if (typeof v === "object") walk(v, other as object, `${path}.${k}`);
        else if (typeof v === "string") expect(other, `${path}.${k}`).toBeTruthy();
      }
    };
    walk(en, ptBR, "");
  });
});

function Probe() {
  const { t, language } = useI18n();
  return (
    <p>
      {language}: {t.shelf.title}
    </p>
  );
}

function setSystemLanguages(languages: string[]) {
  vi.spyOn(navigator, "languages", "get").mockReturnValue(languages);
}

describe("I18nProvider", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders nothing until the saved choice is known, then follows the system", async () => {
    setSystemLanguages(["pt-BR"]);
    let resolve: (v: Awaited<ReturnType<typeof getSettings>>) => void = () => {};
    vi.mocked(getSettings).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    const { container } = render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );
    expect(container).toBeEmptyDOMElement();
    resolve({ typography: DEFAULT_TYPOGRAPHY, language: "auto" });
    expect(await screen.findByText("pt-BR: Estante")).toBeInTheDocument();
    expect(document.documentElement.lang).toBe("pt-BR");
  });

  it("uses the saved choice over the system language", async () => {
    setSystemLanguages(["pt-BR"]);
    vi.mocked(getSettings).mockResolvedValue({ typography: DEFAULT_TYPOGRAPHY, language: "en" });
    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );
    expect(await screen.findByText("en: Shelf")).toBeInTheDocument();
  });

  it("reads in English when the settings can't be loaded and the system is neither", async () => {
    setSystemLanguages(["de-DE"]);
    vi.mocked(getSettings).mockRejectedValue(new Error("offline"));
    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );
    expect(await screen.findByText("en: Shelf")).toBeInTheDocument();
  });

  it("switches at once from the language option and saves the choice", async () => {
    setSystemLanguages(["en-US"]);
    vi.mocked(getSettings).mockResolvedValue({ typography: DEFAULT_TYPOGRAPHY });
    render(
      <I18nProvider>
        <Probe />
        <LanguageSetting />
      </I18nProvider>,
    );
    const select = await screen.findByLabelText("Idioma / Language");
    expect(screen.getByRole("option", { name: "Automatic (English)" })).toBeInTheDocument();
    fireEvent.change(select, { target: { value: "pt-BR" } });
    expect(screen.getByText("pt-BR: Estante")).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Automático (English)" })).toBeInTheDocument();
    await waitFor(() => expect(saveLanguage).toHaveBeenCalledWith("pt-BR"));
  });
});
