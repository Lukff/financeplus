import { describe, expect, it } from "vitest";
import {
  HOME_CARDS,
  canMoveRow,
  cashWarning,
  cleanLayout,
  defaultLayout,
  layoutFromRows,
  monthStartBack,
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
    expect(cleanLayout(["spending", "nope", "upcoming", "spending", 3, ""])).toEqual(["spending", "upcoming"]);
    expect(cleanLayout([])).toEqual([]);
  });
  it("maps a retired card id to its replacement, in the first of their places", () => {
    expect(cleanLayout(["networth", "budget", "upcoming", "spending"])).toEqual(["networth", "spending", "upcoming"]);
    expect(cleanLayout(["budget"])).toEqual(["spending"]);
  });
  it("default layout is every card, as a copy", () => {
    const a = defaultLayout();
    a.pop();
    expect(defaultLayout()).toEqual([...HOME_CARDS]);
  });
});

describe("customize rows", () => {
  it("lists the visible cards first, then the hidden ones in default order", () => {
    const rows = rowsFromLayout(["cashflow", "upcoming"]);
    expect(rows.map((r) => `${r.id}:${r.visible}`)).toEqual([
      "cashflow:true",
      "upcoming:true",
      "spending:false",
      "networth:false",
    ]);
    expect(layoutFromRows(rows)).toEqual(["cashflow", "upcoming"]);
  });
  it("toggles and moves rows, and stays put at the ends", () => {
    let rows = rowsFromLayout(defaultLayout());
    rows = toggleRow(rows, "networth");
    expect(layoutFromRows(rows)).toEqual(["spending", "upcoming", "cashflow"]);
    rows = moveRow(rows, "cashflow", -1);
    expect(rows.map((r) => r.id)).toEqual(["spending", "networth", "cashflow", "upcoming"]);
    expect(moveRow(rows, "spending", -1).map((r) => r.id)).toEqual(rows.map((r) => r.id));
    expect(moveRow(rows, "upcoming", 1).map((r) => r.id)).toEqual(rows.map((r) => r.id));
  });
  it("moves past hidden rows instead of swapping with them", () => {
    const rows = toggleRow(rowsFromLayout(defaultLayout()), "networth");
    expect(canMoveRow(rows, "upcoming", -1)).toBe(true);
    expect(moveRow(rows, "upcoming", -1).map((r) => r.id)).toEqual(["upcoming", "networth", "spending", "cashflow"]);
    expect(canMoveRow(rows, "networth", -1)).toBe(false);
    expect(canMoveRow(rows, "networth", 1)).toBe(false);
    expect(canMoveRow(rows, "spending", -1)).toBe(false);
    expect(canMoveRow(rows, "cashflow", 1)).toBe(false);
  });
  it("turning everything off gives an empty layout", () => {
    let rows = rowsFromLayout(defaultLayout());
    for (const id of HOME_CARDS) rows = toggleRow(rows, id);
    expect(layoutFromRows(rows)).toEqual([]);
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
  it("a statement leads to the card, a schedule's forecast to the scheduled list, a one-off to Avulsos", () => {
    expect(upcomingLink({ kind: "statement", accountId: 7, scheduleId: 0 })).toBe("/contas/7?aba=faturas");
    expect(upcomingLink({ kind: "forecast", accountId: 0, scheduleId: 3 })).toBe("/planejar");
    expect(upcomingLink({ kind: "forecast", accountId: 0, scheduleId: 0 })).toBe("/planejar?aba=avulsos");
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
    transactionId: id,
    date,
    description: `d${id}`,
    payee: "",
    amount: 1000,
    unknown: false,
    estimated: false,
    overdue: false,
    ...extra,
  });
  const up = (kind: "forecast" | "statement", date: string, extra: Partial<UpcomingRow> = {}): UpcomingRow => ({
    kind,
    date,
    description: kind,
    amount: 500,
    currency: "",
    estimated: false,
    flow: "expense",
    transactionId: 0,
    scheduleId: 0,
    accountId: 0,
    month: "",
    ...extra,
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
      upcoming: [
        up("forecast", "2026-11-20", { transactionId: 1 }),
        up("forecast", "2026-12-20", { transactionId: 9 }),
      ],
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

  it("a one-off keeps its link, and Resolver leads to the oldest overdue entry's list", () => {
    const out = mergeUpcoming(
      [due(1, "2026-11-01", { overdue: true }), due(2, "2026-10-20", { overdue: true, link: "/planejar?aba=avulsos" })],
      [],
      5,
    );
    expect(out.rows.map((r) => r.link)).toEqual(["/planejar?aba=avulsos", "/planejar"]);
    expect(out.overdueLink).toBe("/planejar?aba=avulsos");
    expect(mergeUpcoming([], [], 5).overdueLink).toBe("/planejar");
  });

  it("names a scheduled entry by its payee and keeps unknown amounts", () => {
    const out = mergeUpcoming([due(1, "2026-11-20", { payee: "Locadora", unknown: true, amount: 0 })], [], 5);
    expect(out.rows[0]).toMatchObject({ description: "Locadora", unknown: true, link: "/planejar" });
  });

  it("carries the direction: due kind, upcoming flow, statements always out", () => {
    const out = mergeUpcoming(
      [due(1, "2026-11-20", { kind: "income" }), due(2, "2026-11-21", { kind: "transfer" }), due(3, "2026-11-22")],
      [
        up("forecast", "2026-11-23", { transactionId: 4, flow: "income" }),
        up("statement", "2026-11-24", { accountId: 5, month: "2026-11", flow: "income" }),
      ],
      10,
    );
    expect(out.rows.map((r) => r.flow)).toEqual(["income", "transfer", "expense", "income", "expense"]);
  });
  it("keeps each bill's currency: a dollar account's schedule is in dollars, the rest in the main one", () => {
    const out = mergeUpcoming(
      [due(1, "2026-11-20", { currency: "USD" }), due(2, "2026-11-21")],
      [
        up("forecast", "2026-11-23", { transactionId: 3, currency: "USD" }),
        up("statement", "2026-11-24", { accountId: 5, month: "2026-11" }),
      ],
      10,
    );
    expect(out.rows.map((r) => r.currency)).toEqual(["USD", "", "USD", ""]);
  });
});
