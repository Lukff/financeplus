import { describe, expect, it } from "vitest";
import type { TagNode } from "$bindings";
import {
  accountNames,
  alsoCountsIn,
  budgetAccountOptions,
  budgetsPath,
  isMonth,
  parseMonthParam,
  shiftMonth,
  sortRows,
  spendingPathFor,
  type BudgetRow,
} from "./budgets";

const node = (id: number, name: string, parentId: number, path: string, children: TagNode[] = []) =>
  ({
    id,
    parentId,
    name,
    path,
    colorSlot: 1,
    ownColorSlot: 1,
    hidden: false,
    rootId: 1,
    children,
  }) as unknown as TagNode;

const tree: TagNode[] = [
  node(1, "Casa", 0, "Casa", [
    node(2, "Mercado", 1, "Casa > Mercado", [node(3, "Feira", 2, "Casa > Mercado > Feira")]),
  ]),
  node(4, "Lazer", 0, "Lazer"),
];

const row = (id: number, tagId: number, amount = 100): BudgetRow => ({
  id,
  month: "",
  tagId,
  amount,
  accountIds: [],
  fromDefault: true,
});

describe("month helpers", () => {
  it("validates and shifts months across years", () => {
    expect(isMonth("2026-10")).toBe(true);
    expect(isMonth("2026-13")).toBe(false);
    expect(isMonth("2026-1")).toBe(false);
    expect(isMonth(null)).toBe(false);
    expect(shiftMonth("2026-01", -1)).toBe("2025-12");
    expect(shiftMonth("2026-12", 1)).toBe("2027-01");
    expect(shiftMonth("2026-10", 14)).toBe("2027-12");
  });

  it("reads ?mes= and falls back to the current month", () => {
    expect(parseMonthParam("/planejar?aba=orcamento&mes=2026-03", "2026-10-28")).toBe("2026-03");
    expect(parseMonthParam("/planejar?aba=orcamento&mes=abc", "2026-10-28")).toBe("2026-10");
    expect(parseMonthParam("/planejar?aba=orcamento", "2026-10-28")).toBe("2026-10");
    expect(budgetsPath("2026-03")).toBe("/planejar?aba=orcamento&mes=2026-03");
  });
});

describe("alsoCountsIn", () => {
  it("lists the ancestors that also have a budget, nearest first", () => {
    const rows = [row(1, 1), row(2, 2), row(3, 3), row(4, 4)];
    expect(alsoCountsIn(rows[2], rows, tree).map((t) => t.name)).toEqual(["Mercado", "Casa"]);
    expect(alsoCountsIn(rows[1], rows, tree).map((t) => t.name)).toEqual(["Casa"]);
    expect(alsoCountsIn(rows[0], rows, tree)).toEqual([]);
    expect(alsoCountsIn(rows[3], rows, tree)).toEqual([]);
  });

  it("skips ancestors without a budget", () => {
    const rows = [row(1, 1), row(3, 3)];
    expect(alsoCountsIn(rows[1], rows, tree).map((t) => t.name)).toEqual(["Casa"]);
  });
});

describe("sortRows and account helpers", () => {
  it("orders by tag path then by larger amount", () => {
    const rows = [row(1, 4), row(2, 3), row(3, 1, 50), row(4, 1, 90)];
    expect(sortRows(rows, tree).map((r) => r.id)).toEqual([4, 3, 2, 1]);
  });

  it("offers only real accounts and names the narrowed ones", () => {
    const accounts = [
      { id: 1, name: "Nubank", type: "asset", root: false, placeholder: false },
      { id: 2, name: "Cartão", type: "liability", root: false, placeholder: false },
      { id: 3, name: "Gastos", type: "expense", root: false, placeholder: false },
      { id: 4, name: "Bancos", type: "asset", root: false, placeholder: true },
      { id: 5, name: "Ativos", type: "asset", root: true, placeholder: false },
    ];
    expect(budgetAccountOptions(accounts).map((a) => a.id)).toEqual([1, 2]);
    expect(accountNames([2, 1, 99], accounts)).toBe("Cartão, Nubank");
    expect(accountNames([], accounts)).toBe("");
  });
});

describe("configuration view", () => {
  const b = (id: number, tagId: number, amount: number, month = "", accountIds: number[] = []) => ({
    id,
    tagId,
    amount,
    month,
    accountIds,
    fromDefault: month === "",
  });
  it("pairs an exception with its default and leaves a lone exception without one", async () => {
    const { configRows } = await import("./budgets");
    const got = configRows(
      [b(1, 5, 300), b(9, 6, 500, "2026-12"), b(10, 7, 50, "2026-12", [2])],
      [b(1, 5, 300), b(2, 6, 300)],
    );
    expect(got.map((r) => [r.monthly, r.exception])).toEqual([
      [300, null],
      [300, 500],
      [null, 50],
    ]);
  });
  it("totals the limits without counting a child inside its budgeted parent", async () => {
    const { limitsTotal } = await import("./budgets");
    const tree = [
      { id: 1, parentId: 0, name: "Casa", children: [{ id: 2, parentId: 1, name: "Mercado", children: [] }] },
      { id: 3, parentId: 0, name: "Lazer", children: [] },
    ] as never;
    expect(limitsTotal([b(1, 1, 1000), b(2, 2, 400), b(3, 3, 200)], tree)).toBe(1200);
  });
});

describe("spendingPathFor", () => {
  it("opens Gastos on the whole month, at the tag and on the limit's accounts", () => {
    const path = spendingPathFor("2026-02", 7, [3, 4]);
    const q = new URLSearchParams(path.slice(path.indexOf("?") + 1));
    expect(q.get("aba") ?? "gastos").toBe("gastos");
    expect([q.get("de"), q.get("ate")]).toEqual(["2026-02-01", "2026-02-28"]);
    expect(q.get("no")).toBe("7");
    expect(q.get("contas")).toBe("3,4");
  });
  it("without a tag opens the top of the month", () => {
    const q = new URLSearchParams(spendingPathFor("2026-11").split("?")[1]);
    expect(q.get("no")).toBeNull();
    expect(q.get("ate")).toBe("2026-11-30");
  });
});
