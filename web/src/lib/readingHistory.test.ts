import { describe, expect, it, vi } from "vitest";
import { ReadingHistory } from "./readingHistory";

function visited() {
  const h = new ReadingHistory<number>();
  const popped: number[] = [];
  h.addEventListener("popstate", (e) => {
    popped.push((e as CustomEvent<{ state: number }>).detail.state);
  });
  return { h, popped };
}

describe("ReadingHistory", () => {
  it("has nowhere to go before a jump", () => {
    const { h } = visited();
    h.pushState(1);
    expect(h.canGoBack).toBe(false);
    expect(h.canGoForward).toBe(false);
    expect(h.peekBack()).toBeUndefined();
  });

  it("goes back to where the reader turned pages to, not where they landed", () => {
    const { h, popped } = visited();
    h.pushState(1); // opened at page 1
    h.replaceState(7); // read on to page 7
    h.pushState(40); // jumped
    expect(h.peekBack()).toBe(7);
    h.back();
    expect(popped).toEqual([7]);
    expect(h.peekForward()).toBe(40);
    h.forward();
    expect(popped).toEqual([7, 40]);
  });

  it("drops the forward entries on a new jump", () => {
    const { h } = visited();
    h.pushState(1);
    h.pushState(2);
    h.pushState(3);
    h.back();
    h.back();
    h.pushState(9);
    expect(h.canGoForward).toBe(false);
    expect(h.peekBack()).toBe(1);
  });

  it("ignores a jump to where the reader already is", () => {
    const { h } = visited();
    h.pushState(5);
    h.pushState(5);
    expect(h.canGoBack).toBe(false);
  });

  it("treats two {fraction} states at the same point as one, as foliate does", () => {
    const h = new ReadingHistory<{ fraction: number } | string>();
    h.pushState({ fraction: 0.5 });
    h.pushState({ fraction: 0.5 });
    expect(h.canGoBack).toBe(false);
  });

  it("does nothing past either end", () => {
    const { h, popped } = visited();
    h.pushState(1);
    h.back();
    h.forward();
    expect(popped).toEqual([]);
  });

  it("announces every change of position", () => {
    const { h } = visited();
    const changed = vi.fn();
    h.addEventListener("index-change", changed);
    h.pushState(1);
    h.pushState(2);
    h.back();
    h.replaceState(3); // a page turn isn't a change of entry
    h.clear();
    expect(changed).toHaveBeenCalledTimes(4);
  });
});
