import { describe, expect, it } from "vitest";
import {
  accountIdFromPath,
  entryToForm,
  fetchPages,
  forecastEntryForm,
  mergeReload,
  pagesFor,
  registerLinkFromPath,
  registerPath,
  visibleRange,
  type AccountRef,
  type EntryLine,
} from "./register";

const bank: AccountRef = { id: 10, type: "asset", root: false };
const other: AccountRef = { id: 11, type: "asset", root: false };
const card: AccountRef = { id: 12, type: "liability", root: false };
const expenses: AccountRef = { id: 4, type: "expense", root: true };
const groceries: AccountRef = { id: 40, type: "expense", root: false };
const income: AccountRef = { id: 3, type: "income", root: true };
const equity: AccountRef = { id: 5, type: "equity", root: false };

const line = (over: Partial<EntryLine> = {}): EntryLine => ({
  splitCount: 2,
  multiple: false,
  rawAmount: -5000,
  date: "2026-10-20",
  time: "12:30",
  description: "Almoço",
  notes: "n",
  ...over,
});

describe("paths", () => {
  it("round-trips an account id", () => {
    expect(accountIdFromPath(registerPath(42))).toBe(42);
  });
  it.each(["/contas", "/contas/", "/contas/abc", "/contas/0", "/contas/1/2", "/tags/3", "/contas/?tag=2"])(
    "rejects %s",
    (p) => {
      expect(accountIdFromPath(p)).toBeNull();
    },
  );
  it("ignores the query string when reading the account", () => {
    expect(accountIdFromPath("/contas/42?tag=7")).toBe(42);
  });
  it("round-trips the register filters of a link", () => {
    expect(registerPath(5, { tagId: 12 })).toBe("/contas/5?tag=12");
    expect(registerPath(5, { untagged: true })).toBe("/contas/5?sem-tags=1");
    expect(registerPath(5, { untagged: true, tagId: 12 })).toBe("/contas/5?sem-tags=1");
    expect(registerLinkFromPath("/contas/5?tag=12")).toEqual({ tagId: 12 });
    expect(registerLinkFromPath("/contas/5?sem-tags=1")).toEqual({ untagged: true });
    expect(registerLinkFromPath("/contas/5")).toEqual({});
    expect(registerLinkFromPath("/contas/5?tag=abc")).toEqual({});
  });
  it("carries the entry to select", () => {
    expect(registerPath(5, { from: "2026-11-02", to: "2026-11-02", transactionId: 8 })).toBe(
      "/contas/5?de=2026-11-02&ate=2026-11-02&lancamento=8",
    );
    expect(registerLinkFromPath("/contas/5?lancamento=8")).toEqual({ transactionId: 8 });
    expect(registerLinkFromPath("/contas/5?lancamento=0")).toEqual({});
  });
  it("carries a payee filter alone or with a tag", () => {
    expect(registerPath(5, { payeeId: 3 })).toBe("/contas/5?favorecido=3");
    expect(registerPath(5, { tagId: 12, payeeId: 3 })).toBe("/contas/5?tag=12&favorecido=3");
    expect(registerLinkFromPath("/contas/5?favorecido=3")).toEqual({ payeeId: 3 });
    expect(registerLinkFromPath("/contas/5?tag=12&favorecido=3")).toEqual({ tagId: 12, payeeId: 3 });
    expect(registerLinkFromPath("/contas/5?favorecido=x")).toEqual({});
  });
  it("carries an import batch filter", () => {
    expect(registerPath(5, { batchId: 9 })).toBe("/contas/5?importacao=9");
    expect(registerLinkFromPath("/contas/5?importacao=9")).toEqual({ batchId: 9 });
    expect(registerLinkFromPath("/contas/5?importacao=0")).toEqual({});
  });
});

describe("entryToForm", () => {
  it("reads an outgoing line to Expenses as an expense with the root as account 0", () => {
    expect(entryToForm(line(), bank, expenses)).toEqual({
      kind: "expense",
      amount: 5000,
      fromId: 10,
      toId: 0,
      date: "2026-10-20",
      time: "12:30",
      description: "Almoço",
      notes: "n",
      tagIds: [],
      payee: null,
    });
  });
  it("carries all the tags of the line, and none for a transfer", () => {
    const tagged = { tags: [{ id: 7 }, { id: 9 }, { id: 11 }] };
    expect(entryToForm(line(tagged), bank, expenses)).toMatchObject({ tagIds: [7, 9, 11] });
    expect(entryToForm(line({ ...tagged, rawAmount: 1000 }), bank, other)).toMatchObject({
      kind: "transfer",
      tagIds: [],
    });
  });
  it("carries the payee of the line", () => {
    expect(entryToForm(line({ payee: { id: 4, name: "Feira" } }), bank, expenses)).toMatchObject({
      payee: { id: 4, name: "Feira" },
    });
    expect(entryToForm(line({ payee: null }), bank, expenses)).toMatchObject({ payee: null });
  });
  it("keeps an expense subaccount", () => {
    expect(entryToForm(line(), card, groceries)).toMatchObject({ kind: "expense", fromId: 12, toId: 40 });
  });
  it("reads an incoming line from Income as income", () => {
    expect(entryToForm(line({ rawAmount: 250000 }), bank, income)).toMatchObject({
      kind: "income",
      amount: 250000,
      fromId: 0,
      toId: 10,
    });
  });
  it("reads lines between own accounts as transfers in the right direction", () => {
    expect(entryToForm(line({ rawAmount: 1000 }), bank, other)).toMatchObject({
      kind: "transfer",
      fromId: 11,
      toId: 10,
    });
    expect(entryToForm(line({ rawAmount: -1000 }), bank, other)).toMatchObject({
      kind: "transfer",
      fromId: 10,
      toId: 11,
    });
  });
  it("refuses lines with more than two splits, multiple counterparts or no counterpart", () => {
    expect(entryToForm(line({ splitCount: 3 }), bank, expenses)).toBeNull();
    expect(entryToForm(line({ multiple: true }), bank, undefined)).toBeNull();
    expect(entryToForm(line(), bank, undefined)).toBeNull();
  });
  it("refuses lines that do not fit the simple kinds, like an opening balance", () => {
    expect(entryToForm(line({ rawAmount: 100000 }), bank, equity)).toBeNull();
  });
});

describe("windowing", () => {
  it("computes the visible rows with overscan, clamped", () => {
    expect(visibleRange(0, 320, 32, 10_000, 5)).toEqual({ start: 0, end: 15 });
    expect(visibleRange(3200, 320, 32, 10_000, 5)).toEqual({ start: 95, end: 115 });
    expect(visibleRange(1_000_000, 320, 32, 100, 5)).toEqual({ start: 100 - 0, end: 100 });
  });
  it("is empty without rows", () => {
    expect(visibleRange(0, 320, 32, 0)).toEqual({ start: 0, end: 0 });
  });
  it("lists the pages covering a range", () => {
    expect(pagesFor(0, 15, 100)).toEqual([0]);
    expect(pagesFor(95, 205, 100)).toEqual([0, 1, 2]);
    expect(pagesFor(100, 200, 100)).toEqual([1]);
    expect(pagesFor(5, 5, 100)).toEqual([]);
  });

  it("carries a period as de and ate", () => {
    expect(registerPath(5, { tagId: 12, from: "2026-01-01", to: "2026-03-31" })).toBe(
      "/contas/5?tag=12&de=2026-01-01&ate=2026-03-31",
    );
    expect(registerLinkFromPath("/contas/5?tag=12&de=2026-01-01&ate=2026-03-31")).toEqual({
      tagId: 12,
      from: "2026-01-01",
      to: "2026-03-31",
    });
    expect(registerLinkFromPath("/contas/5?de=ontem")).toEqual({});
  });
});

describe("mergeReload", () => {
  const old = new Map([
    [0, ["a0"]],
    [1, ["a1"]],
    [2, ["a2"]],
    [5, ["a5"]],
  ]);
  it("keeps fresh pages, pages loaded meanwhile and stale pages in view, and lists those to refetch", () => {
    const fresh = new Map([[0, ["f0"]]]);
    const { pages, refetch } = mergeReload(old, fresh, new Set([1]), [0, 1, 2]);
    expect([...pages.entries()].sort()).toEqual([
      [0, ["f0"]],
      [1, ["a1"]],
      [2, ["a2"]],
    ]);
    expect(refetch).toEqual([2]);
  });
  it("drops stale pages out of view", () => {
    const { pages } = mergeReload(old, new Map([[0, ["f0"]]]), new Set(), [0]);
    expect([...pages.keys()]).toEqual([0]);
  });
});

describe("fetchPages", () => {
  it("returns the pages by number with the last total", async () => {
    const out = await fetchPages([2, 3], async (p) => ({ entries: p === 2 ? ["x"] : null, total: 10 + p }));
    expect([...out.pages.entries()]).toEqual([
      [2, ["x"]],
      [3, []],
    ]);
    expect(out.total).toBe(13);
  });
});

describe("forecastEntryForm", () => {
  const detail = (
    splits: {
      accountId: number;
      accountType: string;
      amount: number | null;
      estimated?: boolean;
      tags?: { id: number }[];
    }[],
  ) => ({
    id: 5,
    date: "2026-12-05",
    time: "",
    description: "Buffet",
    notes: "",
    payeeId: 0,
    payeeName: "",
    splits: splits.map((s) => ({ estimated: false, ...s })),
  });
  const isRoot = (id: number) => id === 1 || id === 2;

  it("reads an estimated expense with its tags, the Expenses root as account 0", () => {
    const form = forecastEntryForm(
      detail([
        { accountId: 1, accountType: "expense", amount: 250000, estimated: true, tags: [{ id: 7 }] },
        { accountId: 10, accountType: "asset", amount: -250000, estimated: true },
      ]),
      isRoot,
    );
    expect(form).toMatchObject({
      kind: "expense",
      amount: 250000,
      fromId: 10,
      toId: 0,
      tagIds: [7],
      amountState: "estimated",
    });
  });

  it("reads an unknown income and a fixed transfer, whatever order the splits come in", () => {
    expect(
      forecastEntryForm(
        detail([
          { accountId: 10, accountType: "asset", amount: null },
          { accountId: 2, accountType: "income", amount: null },
        ]),
        isRoot,
      ),
    ).toMatchObject({ kind: "income", amount: 0, fromId: 0, toId: 10, amountState: "unknown" });
    expect(
      forecastEntryForm(
        detail([
          { accountId: 10, accountType: "asset", amount: -30000 },
          { accountId: 11, accountType: "asset", amount: 30000 },
        ]),
        isRoot,
      ),
    ).toMatchObject({ kind: "transfer", amount: 30000, fromId: 10, toId: 11, tagIds: [], amountState: "fixed" });
  });

  it("refuses what the simple form cannot hold", () => {
    expect(forecastEntryForm(detail([{ accountId: 10, accountType: "asset", amount: null }]), isRoot)).toBeNull();
    expect(
      forecastEntryForm(
        detail([
          { accountId: 1, accountType: "expense", amount: 100 },
          { accountId: 2, accountType: "income", amount: -100 },
        ]),
        isRoot,
      ),
    ).toBeNull();
  });
});
