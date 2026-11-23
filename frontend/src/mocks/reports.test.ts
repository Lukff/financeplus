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

describe("mock ReportService", () => {
  it("adds up spending per month, zero-filled, refunds reducing the month", async () => {
    const r = await reports.SpendingByMonth(range, "expense");
    expect(r.months).toEqual([
      { month: "2026-01", amount: 15000, count: 2 },
      { month: "2026-02", amount: 2700, count: 3 },
      { month: "2026-03", amount: 0, count: 0 },
    ]);
    expect(r.total).toBe(17700);
    expect(r.count).toBe(5);
  });

  it("income has the sign flipped and transfers never count", async () => {
    expect((await reports.SpendingByMonth(range, "income")).total).toBe(90000);
  });

  it("a tag matches its descendants and a split counts once", async () => {
    const r = await reports.SpendingByMonth({ ...range, tagIds: [1, 3] }, "expense");
    expect(r.total).toBe(10000 + 5000 - 1000);
    expect(r.count).toBe(3);
  });

  it("includeUntagged adds the untagged splits to the tag filter", async () => {
    expect((await reports.SpendingByMonth({ ...range, includeUntagged: true }, "expense")).total).toBe(700);
    expect((await reports.SpendingByMonth({ ...range, tagIds: [4], includeUntagged: true }, "expense")).total).toBe(
      3700,
    );
  });

  it("the account filter looks at the real-account split, descendants included", async () => {
    expect((await reports.SpendingByMonth({ ...range, accountIds: [11] }, "expense")).total).toBe(5000);
    expect((await reports.SpendingByMonth({ ...range, accountIds: [10] }, "expense")).total).toBe(12700);
  });

  it("breaks down by tag, biggest first, with the totals of the filter", async () => {
    const top = await reports.SpendingByTag(range, "expense", 0);
    expect(top.rows.map((r) => [r.name, r.amount, r.count, r.hasChildren])).toEqual([
      ["Casa", 14000, 3, true],
      ["Trabalho", 10000, 1, false],
      ["Lazer", 3000, 1, false],
    ]);
    expect(top.total).toBe(17700);
    expect(top.untagged).toMatchObject({ amount: 700, count: 1 });
    const casa = await reports.SpendingByTag(range, "expense", 1);
    expect(casa.rows.map((r) => r.name)).toEqual(["Mercado"]);
    expect(casa.total).toBe(14000);
    expect(casa.direct).toMatchObject({ tagId: 1, amount: 0, count: 0 });
  });

  it("answers the overlap of tags of different trees", async () => {
    const o = await reports.TagOverlap(range, "expense", 1, 5);
    expect(o).toMatchObject({ a: 14000, aCount: 3, b: 10000, bCount: 1, both: 10000, bothCount: 1 });
  });

  it("fails with the Go error codes", async () => {
    expect(await code(() => reports.SpendingByMonth({ from: "2026-03-01", to: "2026-01-01" }, "expense"))).toBe(
      "report_range_invalid",
    );
    expect(await code(() => reports.SpendingByMonth({ from: "2026-02-30", to: "2026-03-01" }, "expense"))).toBe(
      "report_range_invalid",
    );
    expect(await code(() => reports.SpendingByMonth({ ...range, tagIds: [99] }, "expense"))).toBe(
      "report_filter_unknown_tag",
    );
    expect(await code(() => reports.SpendingByMonth({ ...range, accountIds: [20] }, "expense"))).toBe(
      "report_filter_unknown_account",
    );
    expect(await code(() => reports.SpendingByMonth(range, "nope"))).toBe("report_kind_unknown");
    expect(await code(() => reports.SpendingByTag(range, "expense", 99))).toBe("report_filter_unknown_tag");
    expect(await code(() => reports.TagOverlap(range, "expense", 1, 99))).toBe("report_filter_unknown_tag");
  });
});
