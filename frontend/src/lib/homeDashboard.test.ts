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
  mergeUpcoming,
  type DueRow,
  type UpcomingRow,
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
    expect(upcomingLink({ kind: "forecast", accountId: 0 })).toBe("/planejar");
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

describe("mergeUpcoming", () => {
  const due = (id: number, date: string, extra: Partial<DueRow> = {}): DueRow => ({
    transactionId: id, date, description: `d${id}`, payee: "", amount: 1000, unknown: false, estimated: false, overdue: false, ...extra,
  });
  const up = (kind: "forecast" | "statement", date: string, extra: Partial<UpcomingRow> = {}): UpcomingRow => ({
    kind, date, description: kind, amount: 500, estimated: false, flow: "expense", transactionId: 0, scheduleId: 0, accountId: 0, month: "", ...extra,
  });

  it.each([
    {
      name: "overdue first, then by date, statements included",
      due: [due(1, "2026-11-20"), due(2, "2026-11-01", { overdue: true }), due(3, "2026-10-20", { overdue: true })],
      upcoming: [up("statement", "2026-11-15", { accountId: 4, month: "2026-11" })],
      limit: 5,
      keys: ["f3", "f2", "s4-2026-11", "f1"],
      overdue: 2,
    },
    {
      name: "an entry in both lists counts once, and a farther forecast is added",
      due: [due(1, "2026-11-20")],
      upcoming: [up("forecast", "2026-11-20", { transactionId: 1 }), up("forecast", "2026-12-20", { transactionId: 9 })],
      limit: 5,
      keys: ["f1", "f9"],
      overdue: 0,
    },
    {
      name: "the limit cuts the rows but not the overdue count",
      due: [due(1, "2026-10-01", { overdue: true }), due(2, "2026-10-02", { overdue: true }), due(3, "2026-11-20")],
      upcoming: [],
      limit: 1,
      keys: ["f1"],
      overdue: 2,
    },
    { name: "nothing", due: [], upcoming: [], limit: 5, keys: [], overdue: 0 },
  ])("$name", ({ due: d, upcoming, limit, keys, overdue }) => {
    const out = mergeUpcoming(d, upcoming, limit);
    expect(out.rows.map((r) => r.key)).toEqual(keys);
    expect(out.overdueCount).toBe(overdue);
  });

  it("names a scheduled entry by its payee and keeps unknown amounts", () => {
    const out = mergeUpcoming([due(1, "2026-11-20", { payee: "Locadora", unknown: true, amount: 0 })], [], 5);
    expect(out.rows[0]).toMatchObject({ description: "Locadora", unknown: true, link: "/planejar" });
  });

  it("carries the direction: due kind, upcoming flow, statements always out", () => {
    const out = mergeUpcoming(
      [due(1, "2026-11-20", { kind: "income" }), due(2, "2026-11-21", { kind: "transfer" }), due(3, "2026-11-22")],
      [up("forecast", "2026-11-23", { transactionId: 4, flow: "income" }), up("statement", "2026-11-24", { accountId: 5, month: "2026-11", flow: "income" })],
      10,
    );
    expect(out.rows.map((r) => r.flow)).toEqual(["income", "transfer", "expense", "income", "expense"]);
  });
});
