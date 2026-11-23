import { describe, expect, it } from "vitest";
import type { TagNode } from "$bindings";
import type { BudgetItem } from "./budgets";
import {
  hiddenRoots,
  homeSpending,
  limitsByTag,
  otherLimit,
  singleMonth,
  subLimits,
  treesWithoutBudget,
} from "./spendLimits";

const item = (id: number, tagId: number, planned: number, accountIds: number[] = []): BudgetItem => ({
  id,
  tagId,
  planned,
  realized: planned / 2,
  amount: planned,
  accountIds,
  month: "",
  fromDefault: true,
  remaining: 0,
  percent: 0,
  state: "within",
  forecastAhead: null,
});

describe("singleMonth", () => {
  it.each([
    ["2026-11-01", "2026-11-30", "2026-11"],
    ["2026-11-01", "2026-11-12", "2026-11"],
    ["2026-11-02", "2026-11-30", null],
    ["2026-10-01", "2026-11-30", null],
  ])("%s..%s", (from, to, want) => expect(singleMonth(from, to)).toBe(want));
});

describe("limitsByTag", () => {
  it("takes only the budget over exactly the accounts shown", () => {
    const items = [item(1, 5, 100, [3]), item(2, 5, 200), item(3, 5, 300, [4, 2]), item(4, 6, 50, [1])];
    expect(limitsByTag(items).get(5)?.planned).toBe(200);
    expect(limitsByTag(items).has(6)).toBe(false); // narrowed: not over every account
    expect(limitsByTag(items, [2, 4]).get(5)?.planned).toBe(300);
    expect(limitsByTag(items, [1]).get(6)?.planned).toBe(50);
  });
});

describe("subLimits", () => {
  const tag = (id: number, children: TagNode[] = []) =>
    ({ id, parentId: 0, name: `t${id}`, children }) as unknown as TagNode;
  const tree = [tag(1, [tag(2, [tag(3)]), tag(4)]), tag(9)];
  it("lists descendants with a limit in tree order", () => {
    const limits = limitsByTag([item(1, 4, 10), item(2, 3, 20), item(3, 1, 99), item(4, 9, 5)]);
    expect(subLimits(1, tree, limits).map((s) => s.tag.id)).toEqual([3, 4]);
    expect(subLimits(9, tree, limits)).toEqual([]);
  });
});

describe("homeSpending", () => {
  const withRealized = (id: number, tagId: number, planned: number, realized: number) => ({
    ...item(id, tagId, planned),
    realized,
  });
  it("lists limited tags by attention, then the largest top-level tags without a limit", () => {
    const limits = limitsByTag([
      withRealized(1, 1, 1000, 500),
      withRealized(2, 2, 1000, 1200),
      withRealized(3, 3, 1000, 900),
    ]);
    const bars = [
      { key: "tag:1", label: "A", value: 500 },
      { key: "tag:4", label: "D", value: 100 },
      { key: "tag:5", label: "E", value: 300 },
      { key: "untagged", label: "Sem tags", value: 999 },
      { key: "tag:6", label: "F", value: 0 },
    ];
    const got = homeSpending(
      bars,
      limits,
      (id) => `t${id}`,
      () => undefined,
      1,
    );
    expect(got.limited.map((r) => r.label)).toEqual(["t2", "t3", "t1"]);
    expect(got.plain.map((r) => r.label)).toEqual(["E"]);
  });
});

describe("hidden trees", () => {
  const root = (id: number) => ({ id, parentId: 0, name: `t${id}`, children: [] }) as unknown as TagNode;
  const tree = [root(1), root(2), root(3)];
  it("leaves hidden roots out of the card rows before taking the top ones", () => {
    const bars = [
      { key: "tag:4", label: "D", value: 400 },
      { key: "tag:5", label: "E", value: 300 },
      { key: "tag:6", label: "F", value: 200 },
    ];
    const got = homeSpending(
      bars,
      new Map(),
      () => "",
      () => undefined,
      2,
      new Set([4]),
    );
    expect(got.plain.map((r) => r.label)).toEqual(["E", "F"]);
  });
  it("offers the roots without a budget of their own, in tree order", () => {
    expect(treesWithoutBudget(tree, limitsByTag([item(1, 2, 100)])).map((t) => t.id)).toEqual([1, 3]);
  });
  it("ignores stored ids that are not roots any more", () => {
    expect([...hiddenRoots(tree, [3, 99, 1])].sort()).toEqual([1, 3]);
  });
});

describe("otherLimit", () => {
  const b = (tagId: number, amount: number, accountIds: number[]) => ({ tagId, amount, accountIds });
  it("names a budget of the tag over other accounts only when none matches", () => {
    const list = [b(7, 22800, [1, 2]), b(5, 100, [])];
    expect(otherLimit(list, 7, [])?.amount).toBe(22800);
    expect(otherLimit(list, 7, [2, 1])).toBeNull();
    expect(otherLimit(list, 5, [])).toBeNull();
    expect(otherLimit(list, 9, [])).toBeNull();
  });
});
