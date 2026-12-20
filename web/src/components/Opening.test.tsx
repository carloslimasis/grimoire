import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import Opening, { shouldPlayOpening } from "./Opening";

describe("Opening", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("ends when its own fade-out finishes, not when a child animation does", () => {
    const onDone = vi.fn();
    render(<Opening onDone={onDone} />);
    const layer = screen.getByTestId("opening");

    fireEvent.animationEnd(layer.querySelector(".opening-scene") as Element);
    expect(onDone).not.toHaveBeenCalled();

    fireEvent.animationEnd(layer);
    expect(onDone).toHaveBeenCalled();
  });

  it("is skipped by any key, without the key reaching the page", () => {
    const onDone = vi.fn();
    const pageHandler = vi.fn();
    document.addEventListener("keydown", pageHandler);
    render(<Opening onDone={onDone} />);

    fireEvent.keyDown(document.body, { key: "Enter" });

    expect(onDone).toHaveBeenCalledTimes(1);
    expect(pageHandler).not.toHaveBeenCalled();
    document.removeEventListener("keydown", pageHandler);
  });

  it("is skipped by a click", () => {
    const onDone = vi.fn();
    render(<Opening onDone={onDone} />);
    fireEvent.pointerDown(screen.getByTestId("opening"));
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("dismisses itself if the animation never reports its end", () => {
    const onDone = vi.fn();
    render(<Opening onDone={onDone} />);
    vi.advanceTimersByTime(3500);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("is hidden from assistive technology", () => {
    render(<Opening onDone={() => {}} />);
    expect(screen.getByTestId("opening")).toHaveAttribute("aria-hidden", "true");
  });
});

describe("shouldPlayOpening", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    window.history.replaceState(null, "", "/");
  });

  it("plays when the Reader starts on the Shelf", () => {
    window.history.replaceState(null, "", "/");
    expect(shouldPlayOpening()).toBe(true);
  });

  it("does not play on a deep link into a book", () => {
    window.history.replaceState(null, "", "/read/epub/manning/x.epub");
    expect(shouldPlayOpening()).toBe(false);
  });

  it("does not play under browser automation", () => {
    vi.stubGlobal("navigator", { ...navigator, webdriver: true });
    expect(shouldPlayOpening()).toBe(false);
  });
});
