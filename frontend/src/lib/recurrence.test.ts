import { describe, expect, it } from "vitest";
import { between, ruleError, type Rule } from "./recurrence";

const days = (list: number[], months: number[] | null = null): Rule => ({
  day: { kind: "list", days: list },
  month: months ? { kind: "list", months } : { kind: "all" },
});

describe("recurrence (mock port of the Go engine)", () => {
  it("lists days of the month, negative from the end, skipping the ones that do not exist", () => {
    expect(between(days([31, 5, -2]), "2026-01-07", "2026-03-05")).toEqual([
      "2026-01-30",
      "2026-01-31",
      "2026-02-05",
      "2026-02-27",
      "2026-03-05",
    ]);
    expect(between(days([31]), "2026-03-31", "2026-08-31")).toEqual(["2026-05-31", "2026-07-31", "2026-08-31"]);
    expect(between(days([29], [2]), "2027-12-31", "2032-12-31")).toEqual(["2028-02-29", "2032-02-29"]);
  });

  it("repeats every N days from an anchor", () => {
    const rule: Rule = { day: { kind: "interval", every: 10, anchor: "2026-03-01" }, month: { kind: "all" } };
    expect(between(rule, "2026-03-11", "2026-03-31")).toEqual(["2026-03-21", "2026-03-31"]);
  });

  it("finds weekdays and the nth weekday of the month, from the start or the end", () => {
    const tuesdays: Rule = { day: { kind: "weekdays", weekdays: [3] }, month: { kind: "all" } };
    expect(between(tuesdays, "2023-10-22", "2023-11-21")).toEqual([
      "2023-10-24",
      "2023-10-31",
      "2023-11-07",
      "2023-11-14",
      "2023-11-21",
    ]);
    const lastFriday: Rule = {
      day: { kind: "nth_weekdays", weekdays: [6], nth: [-1] },
      month: { kind: "list", months: [1] },
    };
    expect(between(lastFriday, "2026-12-31", "2027-01-31")).toEqual(["2027-01-29"]);
    const firstAndLastSunday: Rule = {
      day: { kind: "nth_weekdays", weekdays: [1], nth: [1, -1] },
      month: { kind: "list", months: [1, 4] },
    };
    expect(between(firstAndLastSunday, "2022-04-10", "2023-04-30")).toEqual([
      "2022-04-24",
      "2023-01-01",
      "2023-01-29",
      "2023-04-02",
      "2023-04-30",
    ]);
  });

  it("repeats every N months from the month of the anchor", () => {
    const rule: Rule = {
      day: { kind: "list", days: [2, -1] },
      month: { kind: "interval", every: 3, anchor: "2022-08-01" },
    };
    expect(between(rule, "2022-08-10", "2023-08-05")).toEqual([
      "2022-08-31",
      "2022-11-02",
      "2022-11-30",
      "2023-02-02",
      "2023-02-28",
      "2023-05-02",
      "2023-05-31",
      "2023-08-02",
    ]);
  });

  it("honors start, until and count", () => {
    expect(between({ ...days([5]), start: "2026-01-01", until: "2026-04-05" }, "2025-12-31", "2027-12-31")).toEqual([
      "2026-01-05",
      "2026-02-05",
      "2026-03-05",
      "2026-04-05",
    ]);
    expect(between({ ...days([-1]), start: "2026-11-01", count: 4 }, "2026-12-31", "2027-12-31")).toEqual([
      "2027-01-31",
      "2027-02-28",
    ]);
  });

  it("validates like the Go engine", () => {
    expect(ruleError(days([5]))).toBeNull();
    expect(ruleError(days([0]))?.code).toBe("rule_invalid");
    expect(ruleError({ day: { kind: "interval", every: 5 }, month: { kind: "list", months: [2] } })?.code).toBe(
      "rule_unsupported_combination",
    );
    expect(ruleError({ ...days([5]), count: 3 })?.field).toBe("end");
  });
});
