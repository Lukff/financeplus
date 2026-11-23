import { describe, expect, it } from "vitest";
import type { MockAccount, MockSplit, MockTx } from "./accounts";
import { createBudgetBackend, forecastSum, percentOf, stateOf } from "./budgets";
import { createReportBackend } from "./reports";
import type { MockTag } from "./tags";

const acc = (id: number, parentId: number, type: MockAccount["type"]): MockAccount => ({
  id,
  parentId,
  name: `a${id}`,
  type,
  subtype: "",
  placeholder: false,
  hidden: false,
  closed: false,
  raw: 0,
  entries: 0,
});
const tag = (id: number, parentId: number, name: string): MockTag => ({
  id,
  parentId,
  name,
  colorSlot: 0,
  hidden: false,
});

// Real accounts: 10 bank, 11 card A, 12 card B; counterpart: 20 Expenses.
const accounts = [
  acc(1, 0, "asset"),
  acc(10, 1, "asset"),
  acc(11, 1, "liability"),
  acc(12, 1, "liability"),
  acc(2, 0, "expense"),
  acc(20, 2, "expense"),
];
// Casa(1) > Mercado(2); Lazer(3).
const tags = [tag(1, 0, "Casa"), tag(2, 1, "Mercado"), tag(3, 0, "Lazer")];

let n = 0;
const split = (accountId: number, raw: number, tagIds: number[] = []): MockSplit => ({
  id: ++n,
  accountId,
  raw,
  tagIds,
  memo: "",
  reconcile: "none",
});
const tx = (date: string, splits: MockSplit[], over: Partial<MockTx> = {}): MockTx => ({
  id: ++n,
  date,
  time: "",
  description: "",
  notes: "",
  payeeId: 0,
  splits,
  ...over,
});
const spend = (date: string, amount: number, from: number, tagIds: number[] = []) =>
  tx(date, [split(20, amount, tagIds), split(from, -amount)]);

const posted: MockTx[] = [
  spend("2026-10-02", 5000, 10, [2]), // Mercado, bank
  spend("2026-10-03", 2000, 11, [1]), // Casa, card A
  spend("2026-10-04", 900, 12, [3]), // Lazer, card B
  tx("2026-10-05", [split(20, -500, [2]), split(10, 500)]), // refund of Mercado
  spend("2026-09-10", 12000, 10, [3]),
];
const forecasts: MockTx[] = [
  spend("2026-10-29", 111, 10, [1]), // today, not ahead
  spend("2026-10-30", 1000, 10, [2]), // ahead
  spend("2026-11-02", 7000, 10, [1]), // another month
].map((t) => ({ ...t, forecast: true }));

const reports = createReportBackend({ accounts: () => accounts, posted: () => posted, tags: () => tags }).service;
const svc = createBudgetBackend({
  ledgerId: () => "a",
  tagIds: async () => tags.map((t) => t.id),
  accountIds: async () => [10, 11, 12],
  spendingByMonth: (f) =>
    reports.SpendingByMonth({ ...f }, "expense") as Promise<{ months: { month: string; amount: number }[] }>,
  forecasts: () => forecasts,
  accounts: () => accounts,
  tags: () => tags,
  today: () => "2026-10-29",
}).service;

interface Item {
  id: number;
  state: string;
  realized: number;
  remaining: number;
  percent: number;
  forecastAhead: number | null;
  planned: number;
}
const items = async (month: string) => ((await svc.Progress(month)) as { items: Item[]; current: boolean }).items;

describe("state helpers", () => {
  it("decides on exact boundaries", () => {
    expect(stateOf(7999, 10000)).toBe("within");
    expect(stateOf(8000, 10000)).toBe("near");
    expect(stateOf(10000, 10000)).toBe("near");
    expect(stateOf(10001, 10000)).toBe("over");
    expect(percentOf(10001, 10000)).toBe(100);
    expect(percentOf(-5, 10000)).toBe(0);
  });
});

describe("forecastSum", () => {
  it("counts the subtree and the account narrowing, only forecasts in range", () => {
    expect(
      forecastSum([...forecasts, ...posted], accounts, tags, {
        from: "2026-10-30",
        to: "2026-10-31",
        tagId: 1,
        accountIds: [],
      }),
    ).toBe(1000);
    expect(
      forecastSum(forecasts, accounts, tags, { from: "2026-10-30", to: "2026-10-31", tagId: 1, accountIds: [11] }),
    ).toBe(0);
    expect(
      forecastSum(forecasts, accounts, tags, { from: "2026-10-30", to: "2026-10-31", tagId: 1, accountIds: [10] }),
    ).toBe(1000);
  });
});

describe("mock BudgetService progress", () => {
  it("computes realized, remaining, percent and state, with refunds and subtrees", async () => {
    const casa = (await svc.Create({ tagId: 1, amount: 8000 })) as number; // Casa: 5000 + 2000 - 500 = 6500 (81%)
    const lazer = (await svc.Create({ tagId: 3, amount: 900 })) as number; // exactly 100%
    const card = (await svc.Create({ tagId: 3, month: "2026-10", amount: 800, accountIds: [11] })) as number; // card A only: 0
    const list = await items("2026-10");
    const by = (id: number) => list.find((i) => i.id === id)!;
    expect(by(casa)).toMatchObject({ realized: 6500, remaining: 1500, percent: 81, state: "near", planned: 8000 });
    // The exception of Lazer replaces its default as a whole: the default does not show in October.
    expect(list.find((i) => i.id === lazer)).toBeUndefined();
    expect(by(card)).toMatchObject({ realized: 0, state: "within" });
    // September falls back to the default.
    const sep = await items("2026-09");
    expect(sep.find((i) => i.id === lazer)).toMatchObject({ realized: 12000, state: "over", remaining: -11100 });
  });

  it("shows the forecast line only in the current month and never in realized", async () => {
    const id = (await svc.Create({ tagId: 1, amount: 9000, month: "2026-11", accountIds: [10] })) as number;
    void id;
    const oct = await items("2026-10");
    const casa = oct.find((i) => i.realized === 6500)!;
    expect(casa.forecastAhead).toBe(1000);
    const nov = await items("2026-11");
    expect(nov.every((i) => i.forecastAhead === null)).toBe(true);
    expect(nov.find((i) => i.planned === 9000)!.realized).toBe(0);
  });

  it("builds a zero-filled history that matches the account set", async () => {
    const lazerDefault = ((await svc.ListMonth("2026-09")) as { id: number; tagId: number }[]).find(
      (b) => b.tagId === 3,
    )!.id;
    const h = (await svc.History(lazerDefault, 6)) as {
      points: { month: string; planned: number; realized: number; budgeted: boolean }[];
    };
    expect(h.points.map((p) => p.month)).toEqual(["2026-05", "2026-06", "2026-07", "2026-08", "2026-09", "2026-10"]);
    expect(h.points[4]).toEqual({ month: "2026-09", planned: 900, realized: 12000, budgeted: true });
    // October has an exception narrowed to card A: the all-accounts default does not apply there.
    expect(h.points[5]).toEqual({ month: "2026-10", planned: 0, realized: 900, budgeted: false });
    expect(h.points[0]).toEqual({ month: "2026-05", planned: 900, realized: 0, budgeted: true });
    expect(((await svc.History(lazerDefault, 0)) as { points: unknown[] }).points).toHaveLength(12);
  });

  it("counts the over budgets of the current month", async () => {
    expect(await svc.OverCount()).toBe(0);
    await svc.Create({ tagId: 2, month: "2026-10", amount: 100 }); // Mercado: 4500 > 100
    expect(await svc.OverCount()).toBe(1);
  });

  it("refuses a bad history length like Go", async () => {
    const id = ((await svc.ListMonth("2026-09")) as { id: number }[])[0].id;
    for (const bad of [-1, 61]) {
      const code = await svc.History(id, bad).then(
        () => "ok",
        (e) => (e as { cause: { code: string } }).cause.code,
      );
      expect(code).toBe("budget_history_months_invalid");
    }
  });
});
