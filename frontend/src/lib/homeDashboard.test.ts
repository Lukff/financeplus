import { describe, expect, it } from "vitest";
import {
  HOME_CARDS,
  canMoveRow,
  budgetCounts,
  cashWarning,
  cleanLayout,
  defaultLayout,
  layoutFromRows,
  monthStartBack,
  mostUsed,
  moveRow,
  netWorthWindow,
  rowsFromLayout,
  spendingWindow,
  toggleRow,
  upcomingLink,
} from "./homeDashboard";

describe("cleanLayout", () => {
  it("keeps known ids in order and drops unknown and repeated ones", () => {
    expect(cleanLayout(["spending", "nope", "budget", "spending", 3, ""])).toEqual(["spending", "budget"]);
    expect(cleanLayout([])).toEqual([]);
  });
  it("default layout is every card, as a copy", () => {
    const a = defaultLayout();
    a.pop();
    expect(defaultLayout()).toEqual([...HOME_CARDS]);
  });
});

describe("customize rows", () => {
  it("lists the visible cards first, then the hidden ones in default order", () => {
    const rows = rowsFromLayout(["cashflow", "budget"]);
    expect(rows.map((r) => `${r.id}:${r.visible}`)).toEqual(["cashflow:true", "budget:true", "spending:false", "networth:false", "upcoming:false"]);
    expect(layoutFromRows(rows)).toEqual(["cashflow", "budget"]);
  });
  it("toggles and moves rows, and stays put at the ends", () => {
    let rows = rowsFromLayout(defaultLayout());
    rows = toggleRow(rows, "spending");
    expect(layoutFromRows(rows)).toEqual(["budget", "networth", "upcoming", "cashflow"]);
    rows = moveRow(rows, "cashflow", -1);
    expect(rows.map((r) => r.id)).toEqual(["budget", "spending", "networth", "cashflow", "upcoming"]);
    expect(moveRow(rows, "budget", -1).map((r) => r.id)).toEqual(rows.map((r) => r.id));
    expect(moveRow(rows, "upcoming", 1).map((r) => r.id)).toEqual(rows.map((r) => r.id));
  });
  it("moves past hidden rows instead of swapping with them", () => {
    const rows = toggleRow(rowsFromLayout(defaultLayout()), "spending");
    expect(canMoveRow(rows, "networth", -1)).toBe(true);
    expect(moveRow(rows, "networth", -1).map((r) => r.id)).toEqual(["networth", "spending", "budget", "upcoming", "cashflow"]);
    expect(canMoveRow(rows, "spending", -1)).toBe(false);
    expect(canMoveRow(rows, "spending", 1)).toBe(false);
    expect(canMoveRow(rows, "budget", -1)).toBe(false);
    expect(canMoveRow(rows, "cashflow", 1)).toBe(false);
  });
  it("turning everything off gives an empty layout", () => {
    let rows = rowsFromLayout(defaultLayout());
    for (const id of HOME_CARDS) rows = toggleRow(rows, id);
    expect(layoutFromRows(rows)).toEqual([]);
  });
});

describe("budget card", () => {
  it("counts by state", () => {
    expect(budgetCounts([{ state: "within" }, { state: "over" }, { state: "over" }, { state: "near" }])).toEqual({ within: 1, near: 1, over: 2, total: 4 });
    expect(budgetCounts([])).toEqual({ within: 0, near: 0, over: 0, total: 0 });
  });
  it("picks the three that used the most of their limit", () => {
    const items = [
      { id: 1, percent: 40, realized: 400 },
      { id: 2, percent: 120, realized: 1200 },
      { id: 3, percent: 90, realized: 900 },
      { id: 4, percent: 90, realized: 9000 },
      { id: 5, percent: 10, realized: 10 },
    ];
    expect(mostUsed(items).map((i) => i.id)).toEqual([2, 4, 3]);
    expect(mostUsed(items, 1)).toHaveLength(1);
  });
});

describe("ranges", () => {
  it("steps back whole months across a year", () => {
    expect(monthStartBack("2026-03-15", 5)).toBe("2025-10-01");
    expect(monthStartBack("2026-10-29", 0)).toBe("2026-10-01");
    expect(monthStartBack("2026-01-31", 1)).toBe("2025-12-01");
  });
  it("windows", () => {
    expect(netWorthWindow("2026-10-29", 6)).toMatchObject({ from: "2026-05-01", to: "2026-10-29" });
    expect(spendingWindow("2026-02-10")).toMatchObject({ from: "2026-02-01", to: "2026-02-10", tagIds: [] });
  });
});

describe("links and cash warning", () => {
  it("a statement leads to the card, a forecast to the scheduled list", () => {
    expect(upcomingLink({ kind: "statement", accountId: 7 })).toBe("/contas/7?aba=faturas");
    expect(upcomingLink({ kind: "forecast", accountId: 0 })).toBe("/agendados");
  });
  it("warns only when the balance goes negative", () => {
    expect(cashWarning(null)).toBeNull();
    expect(cashWarning({ firstNegativeDate: "", lowest: { date: "2026-11-01", balance: 500 } })).toBeNull();
    expect(cashWarning({ firstNegativeDate: "2026-11-05", lowest: { date: "2026-11-20", balance: -3000 } })).toEqual({
      firstNegativeDate: "2026-11-05",
      lowestDate: "2026-11-20",
      lowestBalance: -3000,
    });
  });
});
