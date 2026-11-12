import { describe, expect, it } from "vitest";
import { currentValueLabel, isEmptySeries, netWorthPath, netWorthServiceFilter, netWorthVariations, variationOf, type NetWorthPoint } from "./netWorth";
import { defaultFilter, withPeriod } from "./reportFilter";

const today = "2026-10-28";
const point = (month: string, net: number, assets = net, liabilities = 0): NetWorthPoint => ({ month, date: `${month}-28`, assets, liabilities, net });

describe("period of the tab", () => {
  const filter = defaultFilter(today); // 2025-11-01 .. 2026-10-31
  it("is the shared period, with no tab-local range", () => {
    expect(netWorthPath({ ...filter, accountIds: [4] })).toBe("/relatorios?aba=patrimonio&contas=4");
    expect(netWorthPath(withPeriod(filter, "24-meses", today))).toBe("/relatorios?aba=patrimonio&periodo=24-meses");
  });

  it("the service filter takes the range of the period, drops tags and keeps accounts", () => {
    const f = { ...withPeriod(filter, "6-meses", today), tagIds: [1, 2], includeUntagged: true, accountIds: [7, 8] };
    expect(netWorthServiceFilter(f)).toEqual({ from: "2026-05-01", to: "2026-10-31", tagIds: [], accountIds: [7, 8], includeUntagged: false });
  });

  it("tudo has no start: since the first movement", () => {
    expect(netWorthServiceFilter(withPeriod(filter, "tudo", today))).toMatchObject({ from: "", to: "2026-10-31" });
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

// Moved from e2e/reports-networth.spec.ts ("the value label says Hoje only when the period ends today ...").
describe("current value label", () => {
  it("says Hoje when the figures are as of today", () => {
    expect(currentValueLabel(today, today)).toBe("Hoje");
  });

  it("says the date when the period ended before today", () => {
    expect(currentValueLabel("2026-09-30", today)).toBe("Em 30/09/2026");
    expect(currentValueLabel("2026-09-30", today)).not.toBe("Hoje");
  });
});
