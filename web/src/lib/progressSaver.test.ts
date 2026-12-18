import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ProgressSaver } from "./progressSaver";

describe("ProgressSaver", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  function make(initial: string | null = null) {
    const save = vi.fn();
    const saver = new ProgressSaver(save, initial, {
      debounceMs: 1000,
      settleMs: 500,
      now: () => Date.now(),
    });
    return { save, saver };
  }

  it("debounces saves to the latest location", () => {
    const { save, saver } = make();
    saver.onLocation("cfi-1");
    saver.onLocation("cfi-2");
    expect(save).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1000);
    expect(save).toHaveBeenCalledExactlyOnceWith("cfi-2", { keepalive: false });
  });

  it("flush sends the pending location immediately with keepalive", () => {
    const { save, saver } = make();
    saver.onLocation("cfi-3");
    saver.flush();
    expect(save).toHaveBeenCalledExactlyOnceWith("cfi-3", { keepalive: true });
    vi.advanceTimersByTime(5000);
    expect(save).toHaveBeenCalledTimes(1);
  });

  it("flush with nothing pending does not save", () => {
    const { save, saver } = make("cfi-start");
    saver.flush();
    expect(save).not.toHaveBeenCalled();
  });

  it("ignores locations reported while a resize settles and keeps the anchor", () => {
    const { save, saver } = make();
    saver.onLocation("cfi-mid-chapter");
    vi.advanceTimersByTime(1000);
    save.mockClear();

    const onSettled = vi.fn();
    saver.onResize(onSettled);
    saver.onLocation("cfi-earlier"); // re-layout drift
    vi.advanceTimersByTime(200);
    saver.onResize(onSettled); // still resizing
    saver.onLocation("cfi-even-earlier");
    vi.advanceTimersByTime(500);

    expect(onSettled).toHaveBeenCalledExactlyOnceWith("cfi-mid-chapter");
    expect(saver.anchor).toBe("cfi-mid-chapter");

    // The re-display of the anchor reports a location too; still ignored.
    saver.onLocation("cfi-page-containing-anchor");
    vi.advanceTimersByTime(2000);
    expect(save).not.toHaveBeenCalled();
  });

  it("tracks real navigation again once the layout is stable", () => {
    const { save, saver } = make();
    saver.onResize(() => {});
    vi.advanceTimersByTime(500 + 500);
    saver.onLocation("cfi-after-resize");
    vi.advanceTimersByTime(1000);
    expect(save).toHaveBeenCalledExactlyOnceWith("cfi-after-resize", { keepalive: false });
  });

  it("does not re-save the position the book was opened at", () => {
    const { save, saver } = make("cfi-saved");
    saver.onLocation("cfi-saved");
    vi.advanceTimersByTime(1000);
    saver.flush();
    expect(save).not.toHaveBeenCalled();
  });

  it("starts with the saved location as its anchor", () => {
    const { saver } = make("cfi-saved");
    expect(saver.anchor).toBe("cfi-saved");
  });
});
