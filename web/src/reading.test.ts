import { describe, expect, it } from "vitest";
import { lastActivityDay, isStaleDay } from "./reading";

describe("stale day", () => {
  it("takes the newest activity day", () => {
    expect(lastActivityDay(["2024-01-01", "2026-08-10", "2025-06-01"])).toBe("2026-08-10");
    expect(lastActivityDay([])).toBe("");
    expect(lastActivityDay(undefined)).toBe("");
  });

  it("flags days over a year old", () => {
    // Day strings are built from local date parts, matching how isStaleDay parses them; an
    // ISO-UTC slice would cross the local midnight and flip which side of the cutoff a sample
    // lands on depending on the timezone the tests run in.
    const localDay = (d: Date) =>
      `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    const yearAgo = new Date();
    yearAgo.setFullYear(yearAgo.getFullYear() - 1);
    const inside = new Date(yearAgo.getTime() + 86400000);
    const outside = new Date(yearAgo.getTime() - 86400000);
    expect(isStaleDay(localDay(outside))).toBe(true);
    expect(isStaleDay(localDay(inside))).toBe(false);
    expect(isStaleDay("2026-13-45")).toBe(false);
  });
});
