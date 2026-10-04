import { renderHook } from "@testing-library/react";
import type { TouchEvent as ReactTouchEvent } from "react";
import { describe, expect, it, vi } from "vitest";
import { useSwipe } from "./useSwipe";

function touchEvent(clientX: number, key: "touches" | "changedTouches"): ReactTouchEvent {
  return { [key]: [{ clientX }] } as unknown as ReactTouchEvent;
}

describe("useSwipe", () => {
  it("calls onSwipeLeft when the finger moves left past the threshold", () => {
    const onSwipeLeft = vi.fn();
    const onSwipeRight = vi.fn();
    const { result } = renderHook(() => useSwipe({ onSwipeLeft, onSwipeRight }));

    result.current.onTouchStart(touchEvent(200, "touches"));
    result.current.onTouchEnd(touchEvent(100, "changedTouches"));

    expect(onSwipeLeft).toHaveBeenCalledTimes(1);
    expect(onSwipeRight).not.toHaveBeenCalled();
  });

  it("calls onSwipeRight when the finger moves right past the threshold", () => {
    const onSwipeLeft = vi.fn();
    const onSwipeRight = vi.fn();
    const { result } = renderHook(() => useSwipe({ onSwipeLeft, onSwipeRight }));

    result.current.onTouchStart(touchEvent(100, "touches"));
    result.current.onTouchEnd(touchEvent(200, "changedTouches"));

    expect(onSwipeRight).toHaveBeenCalledTimes(1);
    expect(onSwipeLeft).not.toHaveBeenCalled();
  });

  it("ignores movement under the swipe threshold", () => {
    const onSwipeLeft = vi.fn();
    const onSwipeRight = vi.fn();
    const { result } = renderHook(() => useSwipe({ onSwipeLeft, onSwipeRight }));

    result.current.onTouchStart(touchEvent(100, "touches"));
    result.current.onTouchEnd(touchEvent(110, "changedTouches"));

    expect(onSwipeLeft).not.toHaveBeenCalled();
    expect(onSwipeRight).not.toHaveBeenCalled();
  });

  it("does nothing on touchend without a preceding touchstart", () => {
    const onSwipeLeft = vi.fn();
    const onSwipeRight = vi.fn();
    const { result } = renderHook(() => useSwipe({ onSwipeLeft, onSwipeRight }));

    result.current.onTouchEnd(touchEvent(200, "changedTouches"));

    expect(onSwipeLeft).not.toHaveBeenCalled();
    expect(onSwipeRight).not.toHaveBeenCalled();
  });
});
