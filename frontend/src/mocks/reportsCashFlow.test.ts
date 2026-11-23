import { describe, expect, it } from "vitest";
import type { MockAccount, MockSplit, MockTx } from "./accounts";
import { addMonthsClamped, createCashFlowBackend } from "./reportsCashFlow";

const acc = (
  id: number,
  parentId: number,
  type: MockAccount["type"],
  over: Partial<MockAccount> = {},
): MockAccount => ({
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
  ...over,
});
// 10 bank, 13 wallet, 11 card (closes 10, due 20); counterparts 20 Expenses, 30 Income.
const accounts = [
  acc(1, 0, "asset", { placeholder: true }),
  acc(10, 1, "asset"),
  acc(13, 1, "asset"),
  acc(5, 0, "liability", { placeholder: true }),
  acc(11, 5, "liability", { subtype: "credit_card", closingDay: 10, dueDay: 20 }),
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
  description: `t${n}`,
  notes: "",
  payeeId: 0,
  splits,
  ...over,
});
const TODAY = "2026-10-15";

function backend(
  posted: MockTx[],
  forecasts: MockTx[],
  statement?: (card: number, month: string) => Record<string, unknown>,
) {
  return createCashFlowBackend({
    accounts: () => accounts,
    posted: () => posted,
    forecasts: () => forecasts,
    today: () => TODAY,
    calendar: () => ({ closingDay: 10, dueDay: 20 }),
    statement: (card, month) =>
      ({
        total: 0,
        forecast: 0,
        paid: 0,
        due: `${month}-20`,
        end: `${month}-10`,
        state: month > "2026-10" ? "open" : "closed",
        ...statement?.(card, month),
      }) as never,
  });
}

describe("mock ReportService.CashFlow", () => {
  const posted = [
    tx("2026-09-01", [split(10, 100000), split(30, -100000)]),
    tx("2026-09-02", [split(13, 5000), split(30, -5000)]),
  ];

  it("starts at today's posted balance, never counting forecasts, and lists the pending ones", async () => {
    const forecasts = [
      tx("2026-10-20", [split(10, -3000), split(20, 3000)]),
      tx("2026-10-25", [split(10, -4000), split(20, 4000)], { estimated: true }),
      tx("2026-10-30", [split(10, 0), split(20, 0)], { unknownAmount: true }),
      tx("2026-10-01", [split(10, -999), split(20, 999)]),
      tx("2027-11-01", [split(10, -1), split(20, 1)]),
    ];
    const r = await backend(posted, forecasts).CashFlow({}, 3, []);
    expect(r.startBalance).toBe(105000);
    expect(r.points[0]).toEqual({ date: TODAY, balance: 105000, kind: "start" });
    expect(r.events.map((e) => [e.amount, e.estimated, e.balance])).toEqual([
      [-3000, false, 102000],
      [-4000, true, 98000],
    ]);
    expect(r.pending.map((p) => p.kind).sort()).toEqual(["no_amount", "overdue"]);
    expect(r.lowest).toEqual({ date: "2026-10-25", balance: 98000 });
    expect(r.points[r.points.length - 1]).toEqual({ date: "2027-01-15", balance: 98000, kind: "end" });
  });

  it("reports the first negative day and nets transfers between selected accounts to zero", async () => {
    const forecasts = [
      tx("2026-10-20", [split(10, -150000), split(20, 150000)]),
      tx("2026-10-22", [split(13, 1000), split(10, -1000)]), // bank to wallet, both selected
    ];
    const r = await backend(posted, forecasts).CashFlow({}, 3, []);
    expect(r.events).toHaveLength(1);
    expect(r.firstNegativeDate).toBe("2026-10-20");
    expect(r.lowest.balance).toBe(-45000);
    const bankOnly = await backend(posted, forecasts).CashFlow({ accountIds: [10] }, 3, []);
    expect(bankOnly.events).toHaveLength(2);
    expect(bankOnly.startBalance).toBe(100000);
  });

  it("rejects a bad horizon and a card as a cash account", async () => {
    await expect(backend(posted, []).CashFlow({}, 5, [])).rejects.toMatchObject({
      cause: { code: "report_horizon_invalid" },
    });
    await expect(backend(posted, []).CashFlow({ accountIds: [11] }, 3, [])).rejects.toMatchObject({
      cause: { code: "report_filter_unknown_account" },
    });
  });

  it("counts a statement at its due date out of the payer, and asks for a payer when there is none", async () => {
    const stmt = (_c: number, month: string) => (month === "2026-10" ? { total: 5000, paid: 2000 } : {});
    const b = backend(posted, [], stmt);
    const asked = await b.CashFlow({}, 3, []);
    expect(asked.cards[0].needsPayerAccount).toBe(true);
    expect(asked.events).toHaveLength(0);
    const r = await b.CashFlow({}, 3, [{ cardAccountId: 11, accountId: 10 }]);
    expect(r.events).toHaveLength(1);
    expect(r.events[0]).toMatchObject({
      date: "2026-10-20",
      kind: "statement",
      amount: -3000,
      accountId: 10,
      cardAccountId: 11,
      month: "2026-10",
    });
    expect(r.cards[0]).toMatchObject({ needsPayerAccount: false, payerSource: "chosen" });
  });

  it("uses the account of the last payment", async () => {
    const paid = [...posted, tx("2026-10-05", [split(11, 100), split(13, -100)])];
    const r = await backend(paid, [], (_c, month) => (month === "2026-10" ? { total: 5000 } : {})).CashFlow({}, 3, []);
    expect(r.cards[0]).toMatchObject({ payerAccountId: 13, payerSource: "last_payment" });
    expect(r.events[0].accountId).toBe(13);
  });

  it("a scheduled transfer into the card replaces the statement estimate", async () => {
    const transfer = tx("2026-10-18", [split(11, 4000), split(10, -4000)]);
    const r = await backend(posted, [transfer], (_c, month) => (month === "2026-10" ? { total: 5000 } : {})).CashFlow(
      {},
      3,
      [],
    );
    expect(r.events.map((e) => e.kind)).toEqual(["forecast"]);
    expect(r.events[0]).toMatchObject({ amount: -4000, paysCardId: 11 });
    expect(r.statements[0]).toMatchObject({ replacedByScheduled: true, counted: false });
  });

  it("lists an unpaid statement past its due date without counting it", async () => {
    const r = await backend(posted, [], (_c, month) => (month === "2026-09" ? { total: 7000 } : {})).CashFlow({}, 3, [
      { cardAccountId: 11, accountId: 10 },
    ]);
    expect(r.events).toHaveLength(0);
    expect(r.pending).toMatchObject([{ kind: "statement_overdue", month: "2026-09", amount: 7000 }]);
  });

  it("clamps month ends", () => {
    expect(addMonthsClamped("2026-08-31", 6)).toBe("2027-02-28");
    expect(addMonthsClamped("2027-10-15", 12)).toBe("2028-10-15");
  });
});
