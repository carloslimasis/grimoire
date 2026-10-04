import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatRelativeTime } from "./relativeTime";

describe("formatRelativeTime", () => {
  const NOW = new Date("2026-01-15T12:00:00.000Z");

  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(NOW);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("returns an empty string for an unparseable date", () => {
    expect(formatRelativeTime("not-a-date")).toBe("");
  });

  it("returns 'just now' for under a minute", () => {
    const iso = new Date(NOW.getTime() - 30_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("just now");
  });

  it("returns minutes ago for under an hour", () => {
    const iso = new Date(NOW.getTime() - 5 * 60_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("5m ago");
  });

  it("returns hours ago for under a day", () => {
    const iso = new Date(NOW.getTime() - 3 * 3_600_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("3h ago");
  });

  it("returns 'yesterday' for exactly one day", () => {
    const iso = new Date(NOW.getTime() - 86_400_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("yesterday");
  });

  it("returns days ago for under a week", () => {
    const iso = new Date(NOW.getTime() - 3 * 86_400_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("3 days ago");
  });

  it("returns '1 week ago' for exactly one week", () => {
    const iso = new Date(NOW.getTime() - 7 * 86_400_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("1 week ago");
  });

  it("returns weeks ago for under a month", () => {
    const iso = new Date(NOW.getTime() - 14 * 86_400_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("2 weeks ago");
  });

  it("returns '1 month ago' for exactly one month", () => {
    const iso = new Date(NOW.getTime() - 30 * 86_400_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("1 month ago");
  });

  it("returns months ago for more than one month", () => {
    const iso = new Date(NOW.getTime() - 90 * 86_400_000).toISOString();
    expect(formatRelativeTime(iso)).toBe("3 months ago");
  });
});
