import { describe, expect, it } from "vitest";
import type { SplitDetail, TransactionDetail } from "$bindings";
import {
  amountToClose,
  blankDraft,
  buildInput,
  draftsForDivide,
  draftsFromDetail,
  isSplittableExpense,
  remaining,
  saveBlock,
  sameDrafts,
  signedAmount,
  type SplitDraft,
} from "./splits";

const draft = (over: Partial<SplitDraft>): SplitDraft => ({ ...blankDraft(1), ...over });

function split(over: Partial<SplitDetail>): SplitDetail {
  return {
    id: 1,
    accountId: 1,
    accountPath: "",
    accountType: "asset",
    accountCurrency: "BRL",
    amount: 0,
    quantity: 0,
    side: "debit",
    estimated: false,
    memo: "",
    reconcileState: "none",
    reconcileDate: "",
    tags: null,
    ...over,
  };
}

function detail(splits: SplitDetail[], status = "posted"): TransactionDetail {
  return {
    id: 7,
    date: "2026-10-20",
    time: "",
    description: "Mercado",
    notes: "",
    status,
    payeeId: 0,
    payeeName: "",
    scheduleId: 0,
    scheduleName: "",
    splitCount: splits.length,
    splits,
  };
}

const expense = detail([
  split({
    id: 10,
    accountId: 5,
    accountType: "expense",
    amount: 30000,
    side: "debit",
    tags: [
      { id: 3, rootId: 2, name: "Mercado", path: "Casa > Mercado", colorSlot: 1 },
      { id: 8, rootId: 8, name: "Viagem", path: "Viagem", colorSlot: 2 },
    ],
  }),
  split({ id: 11, accountId: 2, accountType: "asset", amount: -30000, side: "credit" }),
]);

describe("remaining", () => {
  it("is zero when debits equal credits", () => {
    const r = remaining([draft({ amount: 30000, side: "debit" }), draft({ amount: 30000, side: "credit" })]);
    expect(r).toEqual({ amount: 0, side: "credit", balanced: true });
  });
  it("asks for a debit when credits exceed debits", () => {
    const r = remaining([draft({ amount: 25000, side: "debit" }), draft({ amount: 30000, side: "credit" })]);
    expect(r).toEqual({ amount: 5000, side: "debit", balanced: false });
  });
  it("asks for a credit when debits exceed credits, ignoring empty amounts", () => {
    const r = remaining([draft({ amount: 25000, side: "debit" }), draft({ amount: null, side: "credit" })]);
    expect(r).toEqual({ amount: 25000, side: "credit", balanced: false });
  });
});

describe("amountToClose", () => {
  it("fills the split with what the others leave open", () => {
    const ds = [
      draft({ key: 1, amount: 25000, side: "debit" }),
      draft({ key: 2, amount: 30000, side: "credit" }),
      draft({ key: 3, amount: null }),
    ];
    expect(amountToClose(ds, 3)).toEqual({ amount: 5000, side: "debit" });
  });
  it("returns null when the others already balance", () => {
    const ds = [
      draft({ key: 1, amount: 100, side: "debit" }),
      draft({ key: 2, amount: 100, side: "credit" }),
      draft({ key: 3, amount: null }),
    ];
    expect(amountToClose(ds, 3)).toBeNull();
  });
});

describe("saveBlock", () => {
  const ok = [
    draft({ amount: 100, side: "debit", accountId: 5 }),
    draft({ amount: 100, side: "credit", accountId: 2 }),
  ];
  it("allows a balanced transaction of two splits", () => expect(saveBlock(ok)).toBeNull());
  it("blocks fewer than two splits", () => expect(saveBlock([ok[0]])).toBe("too_few"));
  it("blocks a split without an account", () =>
    expect(saveBlock([ok[0], { ...ok[1], accountId: 0 }])).toBe("no_account"));
  it("blocks a split without an amount", () =>
    expect(saveBlock([ok[0], { ...ok[1], amount: null }])).toBe("no_amount"));
  it("blocks an unbalanced transaction", () => expect(saveBlock([ok[0], { ...ok[1], amount: 90 }])).toBe("unbalanced"));
});

describe("drafts and input", () => {
  it("reads the sides from the signs", () => {
    const ds = draftsFromDetail(expense);
    expect(ds.map((d) => [d.side, d.amount])).toEqual([
      ["debit", 30000],
      ["credit", 30000],
    ]);
    expect(ds[0].tagIds).toEqual([3, 8]);
    expect(signedAmount(ds[1])).toBe(-30000);
  });

  it("builds signed amounts and sends tags only for Income/Expenses accounts", () => {
    const ds = draftsFromDetail(expense);
    ds[1].tagIds = [9]; // never sent: the account takes no tags
    const input = buildInput(
      { date: "2026-10-20", time: "", description: "  Mercado ", notes: "" },
      ds,
      (id) => id === 5,
      true,
    );
    expect(input.description).toBe("Mercado");
    expect(input.confirmReconciled).toBe(true);
    expect(input).toMatchObject({ payeeId: 0, payeeName: "" }); // no payee selected: clears it
    expect(input.splits).toEqual([
      { id: 10, accountId: 5, amount: 30000, quantity: null, memo: "", tagIds: [3, 8] },
      { id: 11, accountId: 2, amount: -30000, quantity: null, memo: "", tagIds: [] },
    ]);
  });

  it("sends the payee by id, or by name when it is new", () => {
    const header = { date: "2026-10-20", time: "", description: "Mercado", notes: "" };
    const ds = draftsFromDetail(expense);
    const taggable = (id: number) => id === 5;
    expect(buildInput(header, ds, taggable, false, { id: 4, name: "Feira" })).toMatchObject({
      payeeId: 4,
      payeeName: "",
    });
    expect(buildInput(header, ds, taggable, false, { id: 0, name: " Padaria  Nova " })).toMatchObject({
      payeeId: null,
      payeeName: "Padaria Nova",
    });
  });

  it("recognizes a simple expense and prefills an extra part on the same expense account", () => {
    expect(isSplittableExpense(expense)).toBe(true);
    const ds = draftsForDivide(expense);
    expect(ds).toHaveLength(3);
    expect(ds[1]).toMatchObject({ id: 0, accountId: 5, amount: null, side: "debit" });
    expect(ds[2].id).toBe(11);
  });

  it("does not offer dividing an income, a forecast or a three-part entry", () => {
    const income = detail([
      split({ id: 1, accountId: 2, accountType: "asset", amount: 100 }),
      split({ id: 2, accountId: 8, accountType: "income", amount: -100, side: "credit" }),
    ]);
    expect(isSplittableExpense(income)).toBe(false);
    expect(isSplittableExpense({ ...expense, status: "forecast" })).toBe(false);
    expect(isSplittableExpense(detail([...(expense.splits ?? []), split({ id: 12 })]))).toBe(false);
  });

  it("compares drafts to detect edits", () => {
    const a = draftsFromDetail(expense);
    const b = draftsFromDetail(expense);
    expect(sameDrafts(a, b)).toBe(true);
    b[0].amount = 25000;
    expect(sameDrafts(a, b)).toBe(false);
  });
});
