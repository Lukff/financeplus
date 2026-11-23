import { describe, expect, it } from "vitest";
import { attentionCounts, sortByAttention, spendStatus } from "./spendRow";

describe("spendStatus", () => {
  it.each([
    [
      "no limit: proportional to the largest",
      5000,
      null,
      10000,
      { state: "plain", bar: 50, percent: 0, remaining: 0, over: 0 },
    ],
    ["no limit: tiny amounts still show", 1, null, 100000, { state: "plain", bar: 2 }],
    ["no limit: zero is empty", 0, null, 100, { state: "plain", bar: 0 }],
    ["within", 7900, 10000, 0, { state: "within", percent: 79, bar: 79, remaining: 2100, over: 0 }],
    ["exactly 80% is near", 8000, 10000, 0, { state: "near", percent: 80 }],
    ["exactly 100% is still near", 10000, 10000, 0, { state: "near", percent: 100, remaining: 0, over: 0, bar: 100 }],
    ["over", 10001, 10000, 0, { state: "over", bar: 100, remaining: 0, over: 1 }],
    ["zero limit reads as no limit", 500, 0, 1000, { state: "plain", bar: 50 }],
  ] as const)("%s", (_, spent, limit, largest, want) => {
    expect(spendStatus(spent, limit, largest)).toMatchObject(want);
  });
});

describe("sortByAttention and attentionCounts", () => {
  const row = (value: number, limit: number | null) => ({ value, status: spendStatus(value, limit, 10000) });
  const rows = [row(300, null), row(500, 1000), row(950, 1000), row(1200, 1000), row(900, null)];

  it("puts over, near, within, then plain by amount", () => {
    expect(sortByAttention(rows).map((r) => r.status.state)).toEqual(["over", "near", "within", "plain", "plain"]);
    expect(
      sortByAttention(rows)
        .slice(3)
        .map((r) => r.value),
    ).toEqual([900, 300]);
  });

  it("counts over and near", () => {
    expect(attentionCounts(rows)).toEqual({ over: 1, near: 1 });
  });
});
