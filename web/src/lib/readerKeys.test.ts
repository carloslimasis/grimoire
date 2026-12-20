import { describe, expect, it } from "vitest";
import { actionForKey } from "./readerKeys";

function key(k: string, init: KeyboardEventInit = {}, target?: HTMLElement): KeyboardEvent {
  const e = new KeyboardEvent("keydown", { key: k, ...init });
  if (target) Object.defineProperty(e, "target", { value: target });
  return e;
}

describe("actionForKey", () => {
  it.each([
    ["ArrowRight", {}, "next"],
    ["PageDown", {}, "next"],
    [" ", {}, "next"],
    [" ", { shiftKey: true }, "prev"],
    ["ArrowLeft", {}, "prev"],
    ["PageUp", {}, "prev"],
    ["t", {}, "toc"],
    ["A", { shiftKey: true }, "settings"],
    ["/", {}, "search"],
    ["f", {}, "fullscreen"],
    ["?", { shiftKey: true }, "shortcuts"],
    ["+", { shiftKey: true }, "zoomIn"],
    ["=", {}, "zoomIn"],
    ["-", {}, "zoomOut"],
    ["0", {}, "zoomReset"],
    ["b", {}, "bookmark"],
    ["N", { shiftKey: true }, "annotations"],
    ["x", {}, null],
  ] as const)("%j %j → %s", (k, init, action) => {
    expect(actionForKey(key(k, init))).toBe(action);
  });

  it("leaves browser and OS chords alone", () => {
    expect(actionForKey(key("f", { metaKey: true }))).toBeNull();
    expect(actionForKey(key("ArrowLeft", { ctrlKey: true }))).toBeNull();
    expect(actionForKey(key("t", { ctrlKey: true }))).toBeNull();
  });

  it("goes back and forward with Alt+arrows or ⌘[ / ⌘]", () => {
    expect(actionForKey(key("ArrowLeft", { altKey: true }))).toBe("back");
    expect(actionForKey(key("ArrowRight", { altKey: true }))).toBe("forward");
    expect(actionForKey(key("[", { metaKey: true }))).toBe("back");
    expect(actionForKey(key("]", { metaKey: true }))).toBe("forward");
    expect(actionForKey(key("ArrowLeft", { altKey: true, shiftKey: true }))).toBeNull();
  });

  it("leaves the progress bar's own arrow keys to it", () => {
    const slider = document.createElement("div");
    slider.setAttribute("role", "slider");
    expect(actionForKey(key("ArrowRight", {}, slider))).toBeNull();
  });

  it("lets Space activate a focused button", () => {
    const button = document.createElement("button");
    expect(actionForKey(key(" ", {}, button))).toBeNull();
    expect(actionForKey(key("ArrowRight", {}, button))).toBe("next");
  });

  it("ignores keys typed into a field", () => {
    const input = document.createElement("input");
    expect(actionForKey(key("f", {}, input))).toBeNull();
    expect(actionForKey(key("ArrowRight", {}, input))).toBeNull();
  });
});
