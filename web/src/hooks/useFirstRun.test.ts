import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { useFirstRun } from "./useFirstRun";

const STORAGE_KEY = "grimoire-reader-visited";

describe("useFirstRun", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("starts as not-visited when nothing is stored", () => {
    const { result } = renderHook(() => useFirstRun());
    expect(result.current[0]).toBe(false);
  });

  it("starts as visited when the flag is already stored", () => {
    localStorage.setItem(STORAGE_KEY, "1");
    const { result } = renderHook(() => useFirstRun());
    expect(result.current[0]).toBe(true);
  });

  it("markVisited flips state and persists the flag", () => {
    const { result } = renderHook(() => useFirstRun());
    act(() => result.current[1]());

    expect(result.current[0]).toBe(true);
    expect(localStorage.getItem(STORAGE_KEY)).toBe("1");
  });
});
