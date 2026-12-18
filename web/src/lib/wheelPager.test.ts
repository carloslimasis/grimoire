import { describe, expect, it, vi } from "vitest";
import { createWheelPager } from "./wheelPager";

function setup() {
  let t = 0;
  const onNext = vi.fn();
  const onPrev = vi.fn();
  const wheel = createWheelPager({ onNext, onPrev, now: () => t });
  return {
    onNext,
    onPrev,
    wheel: (deltaY: number, deltaX = 0) => wheel({ deltaX, deltaY }),
    advance: (ms: number) => {
      t += ms;
    },
  };
}

describe("createWheelPager", () => {
  it("turns forward once small deltas add up past the threshold", () => {
    const p = setup();
    p.wheel(20);
    p.advance(16);
    p.wheel(20);
    expect(p.onNext).not.toHaveBeenCalled();
    p.advance(16);
    p.wheel(30);
    expect(p.onNext).toHaveBeenCalledTimes(1);
  });

  it("turns backward on negative deltas", () => {
    const p = setup();
    p.wheel(-100);
    expect(p.onPrev).toHaveBeenCalledTimes(1);
    expect(p.onNext).not.toHaveBeenCalled();
  });

  it("swallows the inertia tail so one flick turns one page", () => {
    const p = setup();
    p.wheel(100);
    for (let i = 0; i < 20; i++) {
      p.advance(16);
      p.wheel(80);
    }
    expect(p.onNext).toHaveBeenCalledTimes(1);
  });

  it("turns again after the cooldown", () => {
    const p = setup();
    p.wheel(100);
    p.advance(700);
    p.wheel(100);
    expect(p.onNext).toHaveBeenCalledTimes(2);
  });

  it("forgets small leftovers after the wheel goes idle", () => {
    const p = setup();
    p.wheel(50);
    p.advance(300);
    p.wheel(50);
    expect(p.onNext).not.toHaveBeenCalled();
  });

  it("uses the horizontal axis when it dominates", () => {
    const p = setup();
    p.wheel(5, 100);
    expect(p.onNext).toHaveBeenCalledTimes(1);
  });
});
