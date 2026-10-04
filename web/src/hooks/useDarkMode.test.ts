import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useDarkMode } from "./useDarkMode";

const STORAGE_KEY = "grimoire-reader-theme";

describe("useDarkMode", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.classList.remove("dark");
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("defaults to the OS preference when nothing is stored", () => {
    vi.spyOn(window, "matchMedia").mockReturnValue({
      matches: true,
    } as MediaQueryList);

    const { result } = renderHook(() => useDarkMode());
    expect(result.current[0]).toBe("dark");
  });

  it("prefers a stored theme over the OS preference", () => {
    localStorage.setItem(STORAGE_KEY, "light");
    vi.spyOn(window, "matchMedia").mockReturnValue({ matches: true } as MediaQueryList);

    const { result } = renderHook(() => useDarkMode());
    expect(result.current[0]).toBe("light");
  });

  it("toggle flips the theme and persists it", () => {
    vi.spyOn(window, "matchMedia").mockReturnValue({ matches: false } as MediaQueryList);
    const { result } = renderHook(() => useDarkMode());

    expect(result.current[0]).toBe("light");
    act(() => result.current[1]());

    expect(result.current[0]).toBe("dark");
    expect(localStorage.getItem(STORAGE_KEY)).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });
});
