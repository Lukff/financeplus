import { describe, expect, it } from "vitest";
import {
  balanceAfter,
  canAdjustOpening,
  dayBefore,
  defaultOpeningDate,
  fromNatural,
  openingChange,
  previewParts,
  toNatural,
  todayISO,
  type OpeningState,
} from "./opening";

const none: OpeningState = { exists: false, amount: 0, date: "", earliestDate: "" };
const some: OpeningState = { exists: true, amount: 100000, date: "2026-03-04", earliestDate: "2026-03-05" };

describe("dayBefore", () => {
  it.each([
    ["2026-03-05", "2026-03-04"],
    ["2026-03-01", "2026-02-28"],
    ["2024-03-01", "2024-02-29"],
    ["2026-01-01", "2025-12-31"],
  ])("%s → %s", (iso, want) => expect(dayBefore(iso)).toBe(want));
});

describe("defaultOpeningDate", () => {
  it("keeps the existing entry's date", () => expect(defaultOpeningDate(some, "2026-10-23")).toBe("2026-03-04"));
  it("proposes the day before the earliest entry", () =>
    expect(defaultOpeningDate({ ...none, earliestDate: "2026-01-01" }, "2026-10-23")).toBe("2025-12-31"));
  it("falls back to today", () => expect(defaultOpeningDate(none, "2026-10-23")).toBe("2026-10-23"));
});

describe("balanceAfter", () => {
  it("adds a new opening balance", () => expect(balanceAfter(-5000, none, 100000)).toBe(95000));
  it("replaces the current one", () => expect(balanceAfter(95000, some, 120000)).toBe(115000));
  it("removes it", () => expect(balanceAfter(95000, some, 0)).toBe(-5000));
});

describe("openingChange", () => {
  it.each<[OpeningState, number, string, string]>([
    [none, 0, "2026-01-01", "none"],
    [none, 500, "2026-01-01", "create"],
    [some, 0, "2026-03-04", "remove"],
    [some, 100000, "2026-03-04", "none"],
    [some, 100000, "2026-03-07", "update"],
    [some, 1, "2026-03-04", "update"],
  ])("%o %d %s → %s", (state, amount, date, want) => expect(openingChange(state, amount, date)).toBe(want));
});

describe("canAdjustOpening", () => {
  const base = { type: "asset", root: false, placeholder: false, closed: false };
  it("allows open real accounts", () => {
    expect(canAdjustOpening(base)).toBe(true);
    expect(canAdjustOpening({ ...base, type: "liability" })).toBe(true);
  });
  it("refuses the rest", () => {
    expect(canAdjustOpening(null)).toBe(false);
    expect(canAdjustOpening({ ...base, type: "income" })).toBe(false);
    expect(canAdjustOpening({ ...base, root: true })).toBe(false);
    expect(canAdjustOpening({ ...base, placeholder: true })).toBe(false);
    expect(canAdjustOpening({ ...base, closed: true })).toBe(false);
  });
});

it("todayISO pads", () => expect(todayISO(new Date(2026, 0, 5))).toBe("2026-01-05"));

describe("opening helpers with negative amounts", () => {
  const overdrawn: OpeningState = { exists: true, amount: -20000, date: "2026-03-04", earliestDate: "" };

  it("balanceAfter swaps the old (negative) opening for the new one", () => {
    expect(balanceAfter(-15000, overdrawn, 5000)).toBe(10000); // -150 - (-200) + 50
    expect(balanceAfter(-15000, overdrawn, -30000)).toBe(-25000);
    expect(balanceAfter(0, none, -4000)).toBe(-4000);
  });
  it("a negative amount creates, updates and is detected as unchanged", () => {
    expect(openingChange(none, -4000, "2026-01-01")).toBe("create");
    expect(openingChange(overdrawn, -10000, "2026-03-04")).toBe("update");
    expect(openingChange(overdrawn, -20000, "2026-03-04")).toBe("none");
    expect(openingChange(overdrawn, -20000, "2026-03-05")).toBe("update");
  });
  it("zero still removes an overdrawn opening balance", () =>
    expect(openingChange(overdrawn, 0, "2026-03-04")).toBe("remove"));
});

describe("toNatural / fromNatural", () => {
  it.each([
    [null, "usual", 0],
    [null, "unusual", 0],
    [0, "unusual", 0],
    [5000, "usual", 5000],
    [5000, "unusual", -5000],
  ] as const)("toNatural(%s, %s) = %s", (magnitude, direction, want) => {
    expect(toNatural(magnitude, direction)).toBe(want);
    expect(Object.is(toNatural(magnitude, direction), -0)).toBe(false);
  });
  it.each([
    [5000, 5000, "usual"],
    [-5000, 5000, "unusual"],
    [0, 0, "usual"],
  ] as const)("fromNatural(%s)", (natural, magnitude, direction) => {
    expect(fromNatural(natural)).toEqual({ magnitude, direction });
  });
  it("round-trips", () => {
    for (const n of [-99999999, -1, 1, 250000]) {
      const { magnitude, direction } = fromNatural(n);
      expect(toNatural(magnitude, direction)).toBe(n);
    }
  });
});

describe("previewParts", () => {
  it("splits a message around its amount markers", () => {
    expect(previewParts("passa de @a para @b.", { "@a": -100, "@b": 250 })).toEqual([
      "passa de ",
      -100,
      " para ",
      250,
      ".",
    ]);
  });
  it("handles markers with regex characters and a message without markers", () => {
    expect(previewParts("x a y", { "a": 5 })).toEqual(["x ", 5, " y"]);
    expect(previewParts("plain", {})).toEqual(["plain"]);
  });
});
