import { describe, expect, it } from "vitest";
import type { MockAccount, MockSplit, MockTx } from "./accounts";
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

// Real accounts: 10 bank, 11 card, 12 card sub-account; counterparts: 20 Expenses, 30 Income.
const accounts = [
  acc(1, 0, "asset"),
  acc(10, 1, "asset"),
  acc(11, 1, "liability"),
  acc(12, 11, "liability"),
  acc(2, 0, "expense"),
  acc(20, 2, "expense"),
  acc(3, 0, "income"),
  acc(30, 3, "income"),
];
// Tag trees: Casa(1) > Mercado(2) > Feira(3); Lazer(4); Trabalho(5).
const tags = [tag(1, 0, "Casa"), tag(2, 1, "Mercado"), tag(3, 2, "Feira"), tag(4, 0, "Lazer"), tag(5, 0, "Trabalho")];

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

const posted: MockTx[] = [
  tx("2026-01-10", [split(20, 10000, [2, 5]), split(10, -10000)]), // Mercado + Trabalho, bank
  tx("2026-01-31", [split(20, 5000, [3]), split(12, -5000)]), // Feira, card sub-account
  tx("2026-02-01", [split(20, 3000, [4]), split(10, -3000)]), // Lazer
  tx("2026-02-02", [split(20, -1000, [2]), split(10, 1000)]), // refund of Mercado
  tx("2026-02-03", [split(20, 700), split(10, -700)]), // untagged
  tx("2026-02-04", [split(10, 5000), split(11, -5000)]), // transfer
  tx("2026-02-05", [split(10, 90000), split(30, -90000, [5])]), // income
  tx("2026-02-06", [split(20, 999, [1]), split(10, -999)], { forecast: true }), // forecast never counts
];

const reports = createReportBackend({ accounts: () => accounts, posted: () => posted, tags: () => tags }).service;
const range = { from: "2026-01-01", to: "2026-03-31" };
const code = async (run: () => Promise<unknown>) => {
  try {
    await run();
    return "ok";
  } catch (e) {
    return (e as { cause: { code: string } }).cause.code;
  }
};

describe("mock ReportService.SpendingByTagMonthly", () => {
  it("spreads each level over zero-filled months and adds up to SpendingByTag", async () => {
    const monthly = await reports.SpendingByTagMonthly(range, "expense", 0);
    const flat = await reports.SpendingByTag(range, "expense", 0);
    expect(monthly.months).toEqual(["2026-01", "2026-02", "2026-03"]);
    expect(monthly.series.map((s) => [s.tagId, s.amounts])).toEqual([
      [1, [15000, -1000, 0]],
      [5, [10000, 0, 0]],
      [4, [0, 3000, 0]],
    ]);
    expect(monthly.series.map((s) => s.total)).toEqual(flat.rows.map((r) => r.amount));
    expect(monthly.untagged.amounts).toEqual([0, 700, 0]);
    expect(monthly.totals).toEqual([15000, 2700, 0]);
    expect(monthly.total).toBe(flat.total);
    expect(monthly.count).toBe(flat.count);
  });

  it("children plus direct equal the parent in a node", async () => {
    const node = await reports.SpendingByTagMonthly(range, "expense", 2);
    const flat = await reports.SpendingByTag(range, "expense", 2);
    expect(node.series.map((s) => s.tagId)).toEqual([3]);
    expect(node.direct.tagId).toBe(2);
    node.months.forEach((_, i) =>
      expect(node.series.reduce((a, s) => a + s.amounts[i], 0) + node.direct.amounts[i]).toBe(node.totals[i]),
    );
    expect(node.total).toBe(flat.total);
    expect(node.direct.total).toBe(flat.direct.amount);
  });

  it("rejects an unknown tag and a bad kind like Go", async () => {
    expect(await code(() => reports.SpendingByTagMonthly(range, "expense", 99))).toBe("report_filter_unknown_tag");
    expect(await code(() => reports.SpendingByTagMonthly(range, "x", 0))).toBe("report_kind_unknown");
  });
});
