import { describe, expect, it } from "vitest";
import { upcomingCutoff, upcomingInPeriod } from "./upcomingPeriod";

describe("upcomingCutoff", () => {
  it.each([
    ["2026-11-14", "1", "2026-12-14"],
    ["2026-11-14", "3", "2027-02-14"],
    ["2026-11-14", "6", "2027-05-14"],
    ["2026-01-31", "1", "2026-02-28"],
    ["2028-01-31", "1", "2028-02-29"],
    ["2026-08-31", "1", "2026-09-30"],
    ["2026-12-31", "1", "2027-01-31"],
    ["2026-11-30", "3", "2027-02-28"],
  ] as const)("%s + %s month(s) → %s", (today, period, want) => {
    expect(upcomingCutoff(today, period)).toBe(want);
  });

  it("has no limit for all", () => {
    expect(upcomingCutoff("2026-11-14", "all")).toBeNull();
  });
});

describe("upcomingInPeriod", () => {
  const rows = [
    { date: "2026-10-05" },
    { date: "2026-11-20" },
    { date: "2026-12-14" },
    { date: "2026-12-15" },
    { date: "2027-06-01" },
  ];

  it("keeps overdue rows and stops at the cutoff", () => {
    expect(upcomingInPeriod(rows, "2026-11-14", "1").map((r) => r.date)).toEqual([
      "2026-10-05",
      "2026-11-20",
      "2026-12-14",
    ]);
  });

  it("widens with the period", () => {
    expect(upcomingInPeriod(rows, "2026-11-14", "6")).toHaveLength(4);
    expect(upcomingInPeriod(rows, "2026-11-14", "all")).toHaveLength(5);
  });

  it("handles an empty list", () => {
    expect(upcomingInPeriod([], "2026-11-14", "1")).toEqual([]);
  });
});
