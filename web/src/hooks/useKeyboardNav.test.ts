import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useKeyboardNav } from "./useKeyboardNav";

function pressKey(key: string, target?: Element) {
  const event = new KeyboardEvent("keydown", { key, bubbles: true });
  (target ?? window).dispatchEvent(event);
}

describe("useKeyboardNav", () => {
  it("calls onPrev for ArrowLeft and onNext for ArrowRight", () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    renderHook(() => useKeyboardNav({ onPrev, onNext }));

    pressKey("ArrowLeft");
    pressKey("ArrowRight");

    expect(onPrev).toHaveBeenCalledTimes(1);
    expect(onNext).toHaveBeenCalledTimes(1);
  });

  it("ignores other keys", () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    renderHook(() => useKeyboardNav({ onPrev, onNext }));

    pressKey("Enter");

    expect(onPrev).not.toHaveBeenCalled();
    expect(onNext).not.toHaveBeenCalled();
  });

  it("does not hijack arrow keys while typing in an input", () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    renderHook(() => useKeyboardNav({ onPrev, onNext }));

    const input = document.createElement("input");
    document.body.appendChild(input);
    pressKey("ArrowLeft", input);
    document.body.removeChild(input);

    expect(onPrev).not.toHaveBeenCalled();
  });

  it("removes its listener on unmount", () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    const { unmount } = renderHook(() => useKeyboardNav({ onPrev, onNext }));

    unmount();
    pressKey("ArrowLeft");

    expect(onPrev).not.toHaveBeenCalled();
  });
});
