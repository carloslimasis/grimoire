import { describe, expect, it } from "vitest";
import { gradientForTitle } from "./coverPlaceholder";

describe("gradientForTitle", () => {
  it("returns the same gradient for the same title every time", () => {
    const first = gradientForTitle("The Pragmatic Programmer");
    const second = gradientForTitle("The Pragmatic Programmer");
    expect(first).toEqual(second);
  });

  it("returns a [from, to] pair of CSS colors", () => {
    const [from, to] = gradientForTitle("Clean Code");
    expect(from).toMatch(/^#[0-9a-f]{6}$/i);
    expect(to).toMatch(/^#[0-9a-f]{6}$/i);
  });

  it("handles an empty title without throwing", () => {
    expect(() => gradientForTitle("")).not.toThrow();
  });

  it("can pick different gradients for different titles", () => {
    const titles = ["Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta"];
    const gradients = new Set(titles.map((t) => gradientForTitle(t)[0]));
    expect(gradients.size).toBeGreaterThan(1);
  });
});
