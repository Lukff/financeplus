import { describe, expect, it } from "vitest";
import type { MockAccount, MockSplit, MockTx } from "./accounts";
import { createReportBackend } from "./reports";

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
// 10 bank, 11 card, 12 card sub-account, 13 wallet; counterparts 20 Expenses, 30 Income.
const accounts = [
  acc(1, 0, "asset"),
  acc(10, 1, "asset"),
  acc(13, 1, "asset"),
  acc(11, 1, "liability"),
  acc(12, 11, "liability"),
  acc(2, 0, "expense"),
  acc(20, 2, "expense"),
  acc(3, 0, "income"),
  acc(30, 3, "income"),
];

let n = 0;
const split = (accountId: number, raw: number): MockSplit => ({
  id: ++n,
  accountId,
  raw,
  tagIds: [],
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
  tx("2025-12-20", [split(10, 100000), split(30, -100000)]), // before the range
  tx("2026-01-31", [split(20, 30000), split(12, -30000)]), // card debt on a sub-account, last day of month
  tx("2026-02-10", [split(10, -10000), split(13, 10000)]), // transfer between assets
  tx("2026-02-12", [split(11, 5000), split(10, -5000)]), // pays part of the card
  tx("2026-02-20", [split(20, 999), split(10, -999)], { forecast: true }), // never counts
  tx("2026-02-25", [split(10, 7000), split(30, -7000)]), // after "today" below
];
const service = (today: string) =>
  createReportBackend({ accounts: () => accounts, posted: () => posted, tags: () => [], today: () => today }).service;
const range = { from: "2026-01-01", to: "2026-03-31" };

describe("mock ReportService.NetWorth", () => {
  it("folds the history in, counts debt on sub-accounts and ignores transfers and forecasts", async () => {
    const r = await service("2026-12-31").NetWorth(range);
    expect(r.points).toEqual([
      { month: "2026-01", date: "2026-01-31", assets: 100000, liabilities: 30000, net: 70000 },
      { month: "2026-02", date: "2026-02-28", assets: 102000, liabilities: 25000, net: 77000 },
      { month: "2026-03", date: "2026-03-31", assets: 102000, liabilities: 25000, net: 77000 },
    ]);
  });

  it("measures the current month as of today and omits later months", async () => {
    const r = await service("2026-02-20").NetWorth(range);
    expect(r.points.map((p) => [p.month, p.date, p.net])).toEqual([
      ["2026-01", "2026-01-31", 70000],
      ["2026-02", "2026-02-20", 70000],
    ]);
  });

  it("an account filter narrows to the account and its descendants; tags are ignored", async () => {
    const r = await service("2026-12-31").NetWorth({ ...range, accountIds: [11], tagIds: [999] });
    expect(r.points.map((p) => [p.assets, p.liabilities])).toEqual([
      [0, 30000],
      [0, 25000],
      [0, 25000],
    ]);
  });

  it("an empty from starts at the first movement; an empty ledger has no points", async () => {
    const open = await service("2026-12-31").NetWorth({ from: "", to: "2026-03-31" });
    expect(open.points[0].month).toBe("2025-12");
    expect(open.points).toHaveLength(4);
    const none = createReportBackend({
      accounts: () => accounts,
      posted: () => [],
      tags: () => [],
      today: () => "2026-12-31",
    }).service;
    expect((await none.NetWorth({ from: "", to: "2026-03-31" })).points).toEqual([]);
    expect((await none.NetWorth(range)).points.every((p) => p.net === 0)).toBe(true);
  });

  it("rejects a bad range and a non-real account like Go", async () => {
    const code = async (run: () => Promise<unknown>) => {
      try {
        await run();
        return "ok";
      } catch (e) {
        return (e as { cause: { code: string } }).cause.code;
      }
    };
    expect(await code(async () => service("2026-12-31").NetWorth({ from: "2026-02-01", to: "2026-01-01" }))).toBe(
      "report_range_invalid",
    );
    expect(await code(async () => service("2026-12-31").NetWorth({ ...range, accountIds: [20] }))).toBe(
      "report_filter_unknown_account",
    );
  });
});
