import { describe, expect, it } from "vitest";
import { formatMinutes } from "./timeLeft";

describe("formatMinutes", () => {
  it.each([
    [0, "less than a minute"],
    [0.4, "less than a minute"],
    [1, "1 min"],
    [42.6, "43 min"],
    [60, "1 h"],
    [135, "2 h 15 min"],
  ])("%d → %s", (minutes, text) => {
    expect(formatMinutes(minutes)).toBe(text);
  });
});
