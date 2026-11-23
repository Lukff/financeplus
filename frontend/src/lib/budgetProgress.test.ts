import { describe, expect, it } from "vitest";
import type { TagNode } from "$bindings";
import { barWidth, exceededBy, monthRange, overCount, registerAccountFor, sortItems, type BudgetItem } from "./budgets";
import { registerPath } from "./register";

const node = (id: number, name: string) =>
  ({
    id,
    parentId: 0,
    name,
    path: name,
    colorSlot: 1,
    ownColorSlot: 1,
    hidden: false,
    rootId: id,
    children: [],
  }) as unknown as TagNode;
const tree = [node(1, "Casa"), node(2, "Lazer"), node(3, "Viagem")];

const item = (id: number, tagId: number, state: BudgetItem["state"], realized = 0, planned = 100): BudgetItem => ({
  id,
  month: "",
  tagId,
  amount: planned,
  accountIds: [],
  fromDefault: true,
  planned,
  realized,
  remaining: planned - realized,
  percent: Math.floor((realized * 100) / planned),
  state,
  forecastAhead: null,
});

describe("bar and amounts", () => {
  it("caps the fill at the full track and never goes below zero", () => {
    expect(barWidth({ realized: 50, planned: 100 })).toBe(50);
    expect(barWidth({ realized: 250, planned: 100 })).toBe(100);
    expect(barWidth({ realized: -20, planned: 100 })).toBe(0);
    expect(barWidth({ realized: 5, planned: 0 })).toBe(0);
  });

  it("reports how much a ceiling was exceeded by", () => {
    expect(exceededBy({ remaining: -1234 })).toBe(1234);
    expect(exceededBy({ remaining: 0 })).toBe(0);
    expect(exceededBy({ remaining: 40 })).toBe(0);
  });
});

describe("ordering and counts", () => {
  const list = [item(1, 1, "within"), item(2, 2, "over", 150), item(3, 3, "near", 90)];

  it("puts what needs attention first, then keeps the tag order", () => {
    expect(sortItems(list, tree).map((i) => i.state)).toEqual(["over", "near", "within"]);
    expect(sortItems([item(1, 2, "within"), item(2, 1, "within")], tree).map((i) => i.tagId)).toEqual([1, 2]);
  });

  it("counts only the over ones", () => {
    expect(overCount(list)).toBe(1);
    expect(overCount([])).toBe(0);
  });
});

describe("register link", () => {
  const accounts = [
    { id: 1, type: "asset", root: true, placeholder: false, closed: false },
    { id: 5, type: "asset", root: false, placeholder: false, closed: true },
    { id: 6, type: "liability", root: false, placeholder: false, closed: false },
  ];

  it("uses the first narrowed account, else the first open real one", () => {
    expect(registerAccountFor({ accountIds: [9, 6] }, accounts)).toBe(9);
    expect(registerAccountFor({ accountIds: [] }, accounts)).toBe(6);
    expect(registerAccountFor({ accountIds: [] }, [])).toBeNull();
  });

  it("carries the tag and the month period in the path", () => {
    const { from, to } = monthRange("2026-02");
    expect(from).toBe("2026-02-01");
    expect(to).toBe("2026-02-28");
    expect(monthRange("2028-02").to).toBe("2028-02-29");
    expect(registerPath(6, { tagId: 2, from, to })).toBe("/contas/6?tag=2&de=2026-02-01&ate=2026-02-28");
  });
});
