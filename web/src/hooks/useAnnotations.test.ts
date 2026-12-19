import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getAnnotations, saveAnnotations } from "../api/client";
import type { Annotation } from "../types";
import { useAnnotations } from "./useAnnotations";

vi.mock("../api/client", () => ({
  getAnnotations: vi.fn(),
  saveAnnotations: vi.fn().mockResolvedValue(undefined),
}));

const existing: Annotation = {
  id: "b1",
  kind: "bookmark",
  location: "3",
  created_at: "2026-12-19T10:00:00Z",
  updated_at: "2026-12-19T10:00:00Z",
};

describe("useAnnotations", () => {
  beforeEach(() => vi.clearAllMocks());
  afterEach(() => vi.useRealTimers());

  it("loads the file's annotations", async () => {
    vi.mocked(getAnnotations).mockResolvedValue([existing]);
    const { result } = renderHook(() => useAnnotations("leanpub/x.pdf"));
    await waitFor(() => expect(result.current.available).toBe(true));
    expect(result.current.annotations).toEqual([existing]);
  });

  it("stays unavailable, and never saves, when loading fails", async () => {
    vi.mocked(getAnnotations).mockRejectedValue(new Error("503"));
    const { result, unmount } = renderHook(() => useAnnotations("leanpub/x.pdf"));
    await new Promise((r) => setTimeout(r, 0));
    expect(result.current.available).toBe(false);
    unmount();
    expect(saveAnnotations).not.toHaveBeenCalled();
  });

  it("applies changes at once and saves the whole list once, a moment later", async () => {
    vi.mocked(getAnnotations).mockResolvedValue([existing]);
    const { result } = renderHook(() => useAnnotations("leanpub/x.pdf"));
    await waitFor(() => expect(result.current.available).toBe(true));

    vi.useFakeTimers();
    act(() => result.current.add({ ...existing, id: "b2", location: "9" }));
    act(() => result.current.update("b1", { note: "here" }));
    act(() => result.current.remove("b2"));
    expect(result.current.annotations).toHaveLength(1);
    expect(result.current.annotations[0].note).toBe("here");
    expect(saveAnnotations).not.toHaveBeenCalled();

    act(() => vi.advanceTimersByTime(1000));
    expect(saveAnnotations).toHaveBeenCalledTimes(1);
    const [, saved] = vi.mocked(saveAnnotations).mock.calls[0];
    expect(saved).toEqual([expect.objectContaining({ id: "b1", note: "here" })]);
  });

  it("saves a pending change when the reader closes", async () => {
    vi.mocked(getAnnotations).mockResolvedValue([]);
    const { result, unmount } = renderHook(() => useAnnotations("leanpub/x.pdf"));
    await waitFor(() => expect(result.current.available).toBe(true));
    act(() => result.current.add(existing));
    unmount();
    expect(saveAnnotations).toHaveBeenCalledWith("leanpub/x.pdf", [existing], { keepalive: true });
  });
});
