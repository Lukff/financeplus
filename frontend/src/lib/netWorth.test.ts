import { describe, expect, it } from "vitest";
import {
  activeMonths,
  isEmptySeries,
  netWorthPath,
  netWorthRange,
  netWorthServiceFilter,
  netWorthVariations,
  parseMonths,
  variationOf,
  withMeses,
  type NetWorthPoint,
} from "./netWorth";
import { defaultFilter, withPeriod } from "./reportFilter";

const today = "2026-10-28";
const point = (month: string, net: number, assets = net, liabilities = 0): NetWorthPoint => ({ month, date: `${month}-28`, assets, liabilities, net });

describe("meses in the URL", () => {
  it("reads the four options and ignores anything else", () => {
    expect(parseMonths("/relatorios?aba=patrimonio&meses=6")).toBe(6);
    expect(parseMonths("/relatorios?meses=12")).toBe(12);
    expect(parseMonths("/relatorios?meses=24")).toBe(24);
    expect(parseMonths("/relatorios?meses=todos")).toBe("todos");
    expect(parseMonths("/relatorios?meses=7")).toBeNull();
    expect(parseMonths("/relatorios?meses=")).toBeNull();
    expect(parseMonths("/relatorios")).toBeNull();
  });

  it("sets and removes it without touching the rest of the query", () => {
    expect(withMeses("/relatorios?aba=patrimonio", 24)).toBe("/relatorios?aba=patrimonio&meses=24");
    expect(withMeses("/relatorios?aba=patrimonio&meses=6&contas=3", "todos")).toBe("/relatorios?aba=patrimonio&contas=3&meses=todos");
    expect(withMeses("/relatorios?aba=patrimonio&meses=6", null)).toBe("/relatorios?aba=patrimonio");
    expect(withMeses("/relatorios", null)).toBe("/relatorios");
  });

  it("builds the path of the tab with the filter and the choice", () => {
    const filter = { ...defaultFilter(today), accountIds: [4] };
    expect(netWorthPath(filter, 24)).toBe("/relatorios?aba=patrimonio&contas=4&meses=24");
    expect(netWorthPath(filter, null)).toBe("/relatorios?aba=patrimonio&contas=4");
  });
});

describe("range selection", () => {
  const filter = defaultFilter(today); // 2025-11-01 .. 2026-10-31
  it("uses the filter's own range without a choice", () => {
    expect(netWorthRange(filter, null)).toEqual({ from: "2025-11-01", to: "2026-10-31" });
  });

  it("counts N whole months ending in the month of the filter's end", () => {
    expect(netWorthRange(filter, 6)).toEqual({ from: "2026-05-01", to: "2026-10-31" });
    expect(netWorthRange(filter, 12)).toEqual({ from: "2025-11-01", to: "2026-10-31" });
    expect(netWorthRange(filter, 24)).toEqual({ from: "2024-11-01", to: "2026-10-31" });
  });

  it("crosses year boundaries", () => {
    expect(netWorthRange({ ...filter, to: "2026-02-28" }, 6)).toEqual({ from: "2025-09-01", to: "2026-02-28" });
  });

  it("todos has no start: since the first movement", () => {
    expect(netWorthRange(filter, "todos")).toEqual({ from: "", to: "2026-10-31" });
  });

  it("marks the active option from the URL, else from the period shortcut", () => {
    expect(activeMonths(filter, null)).toBe(12);
    expect(activeMonths(withPeriod(filter, "6-meses", today), null)).toBe(6);
    expect(activeMonths(withPeriod(filter, "este-ano", today), null)).toBeNull();
    expect(activeMonths(filter, 24)).toBe(24);
  });

  it("the service filter drops tags and keeps accounts", () => {
    const f = { ...filter, tagIds: [1, 2], includeUntagged: true, accountIds: [7, 8] };
    expect(netWorthServiceFilter(f, 6)).toEqual({ from: "2026-05-01", to: "2026-10-31", tagIds: [], accountIds: [7, 8], includeUntagged: false });
  });
});

describe("variation", () => {
  it("has an amount and a direction", () => {
    expect(variationOf(100, 250)).toEqual({ amount: 150, direction: "up" });
    expect(variationOf(250, 100)).toEqual({ amount: -150, direction: "down" });
    expect(variationOf(100, 100)).toEqual({ amount: 0, direction: "flat" });
    expect(variationOf(-500, -200)).toEqual({ amount: 300, direction: "up" });
  });

  it("compares the last point with the previous month and with the start", () => {
    const v = netWorthVariations([point("2026-08", 1000), point("2026-09", 1500), point("2026-10", 1200)]);
    expect(v.month).toEqual({ amount: -300, direction: "down" });
    expect(v.period).toEqual({ amount: 200, direction: "up" });
  });

  it("has nothing to compare with a single point or none", () => {
    expect(netWorthVariations([point("2026-10", 1)])).toEqual({ month: null, period: null });
    expect(netWorthVariations([])).toEqual({ month: null, period: null });
  });

  it("two points: both comparisons are the same change", () => {
    const v = netWorthVariations([point("2026-09", 10), point("2026-10", 40)]);
    expect(v.month).toEqual(v.period);
  });
});

describe("empty series", () => {
  it("is empty without points or with only zeros, not with debts only", () => {
    expect(isEmptySeries([])).toBe(true);
    expect(isEmptySeries([point("2026-10", 0, 0, 0)])).toBe(true);
    expect(isEmptySeries([point("2026-10", -50, 0, 50)])).toBe(false);
  });
});
