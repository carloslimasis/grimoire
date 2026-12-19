import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getSettings, saveSettings } from "../api/client";
import { DEFAULT_TYPOGRAPHY } from "../lib/readerSettings";
import { useReaderSettings } from "./useReaderSettings";

vi.mock("../api/client", () => ({
  getSettings: vi.fn(),
  saveSettings: vi.fn().mockResolvedValue(undefined),
}));

describe("useReaderSettings", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("loads the saved settings", async () => {
    vi.mocked(getSettings).mockResolvedValue({
      typography: { ...DEFAULT_TYPOGRAPHY, font_size: 140 },
    });
    const { result } = renderHook(() => useReaderSettings());
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.typography.font_size).toBe(140);
  });

  it("falls back to the defaults when loading fails", async () => {
    vi.mocked(getSettings).mockRejectedValue(new Error("offline"));
    const { result } = renderHook(() => useReaderSettings());
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.typography).toEqual(DEFAULT_TYPOGRAPHY);
  });

  it("applies changes at once and saves a burst of them as one write", async () => {
    vi.mocked(getSettings).mockResolvedValue({ typography: DEFAULT_TYPOGRAPHY });
    const { result } = renderHook(() => useReaderSettings());
    await waitFor(() => expect(result.current.loaded).toBe(true));

    vi.useFakeTimers();
    act(() => result.current.update({ font_size: 110 }));
    act(() => result.current.update({ font_size: 120, theme: "sepia" }));
    expect(result.current.typography).toMatchObject({ font_size: 120, theme: "sepia" });
    expect(saveSettings).not.toHaveBeenCalled();

    act(() => vi.advanceTimersByTime(1000));
    expect(saveSettings).toHaveBeenCalledExactlyOnceWith({
      typography: { ...DEFAULT_TYPOGRAPHY, font_size: 120, theme: "sepia" },
    });
  });

  it("saves a pending change when the reader closes", async () => {
    vi.mocked(getSettings).mockResolvedValue({ typography: DEFAULT_TYPOGRAPHY });
    const { result, unmount } = renderHook(() => useReaderSettings());
    await waitFor(() => expect(result.current.loaded).toBe(true));

    act(() => result.current.update({ justify: true }));
    unmount();
    expect(saveSettings).toHaveBeenCalledExactlyOnceWith({
      typography: { ...DEFAULT_TYPOGRAPHY, justify: true },
    });
  });
});
