import { describe, expect, it } from "vitest";
import type { TagGroupNode, TagNode } from "$bindings";
import {
  addToSelection, categoryGroup, chipClass, findTag, flattenTags, fold, groupLabel, hasTopLevelNamed, highlight, pickerRows, splitPath,
  splitTagIds, subtreeIds,
} from "./tags";

const tag = (id: number, name: string, over: Partial<TagNode> = {}): TagNode => ({
  id, groupId: 1, parentId: 0, name, path: name, colorSlot: 1, ownColorSlot: 1, hidden: false, usage: 0, totalUsage: 0, children: [], ...over,
});

const mercado = tag(3, "Mercado", { parentId: 2, path: "Casa > Mercado", ownColorSlot: 0 });
const casa = tag(2, "Casa", { children: [mercado] });
const lazer = tag(4, "Lazer", { colorSlot: 3, ownColorSlot: 3 });
const secreta = tag(5, "Secreta", { hidden: true });
const categories: TagGroupNode = { id: 1, name: "Category", kind: "category", exclusive: true, tags: [casa, lazer, secreta] };
const viagem = tag(10, "Viagem", { groupId: 9, colorSlot: 0, ownColorSlot: 0 });
const reembolso = tag(11, "Reembolsável", { groupId: 9, colorSlot: 0, ownColorSlot: 0 });
const custom: TagGroupNode = { id: 9, name: "Extras", kind: "custom", exclusive: false, tags: [reembolso, viagem] };
const exclusiveCustom: TagGroupNode = {
  id: 8, name: "Quem", kind: "custom", exclusive: true, tags: [tag(20, "Eu", { groupId: 8 }), tag(21, "Ela", { groupId: 8 })],
};
const groups = [categories, custom];

describe("colors and names", () => {
  it("maps slots to chip classes, outlined without a slot", () => {
    expect(chipClass(1)).toBe("fp-chip--t1");
    expect(chipClass(8)).toBe("fp-chip--t8");
    expect(chipClass(0)).toBe("fp-chip--free");
    expect(chipClass(9)).toBe("fp-chip--free");
  });
  it("shows the seeded group in PT-BR until it is renamed", () => {
    expect(groupLabel(categories, "Categorias")).toBe("Categorias");
    expect(groupLabel({ kind: "category", name: "Gastos" }, "Categorias")).toBe("Gastos");
    expect(groupLabel(custom, "Categorias")).toBe("Extras");
  });
  it("splits a path into parent and own name", () => {
    expect(splitPath("Casa > Mercado", "Mercado")).toEqual({ parent: "Casa", name: "Mercado" });
    expect(splitPath("A > B > C", "C")).toEqual({ parent: "A > B", name: "C" });
    expect(splitPath("Lazer", "Lazer")).toEqual({ parent: "", name: "Lazer" });
  });
});

describe("tree helpers", () => {
  it("flattens depth-first with depths", () => {
    expect(flattenTags(categories.tags).map((f) => [f.tag.name, f.depth])).toEqual([["Casa", 0], ["Mercado", 1], ["Lazer", 0], ["Secreta", 0]]);
  });
  it("finds a tag and its group, and a subtree", () => {
    expect(findTag(groups, 3)?.group.id).toBe(1);
    expect(findTag(groups, 99)).toBeUndefined();
    expect(subtreeIds(casa)).toEqual([2, 3]);
  });
  it("finds the category group", () => {
    expect(categoryGroup(groups)?.id).toBe(1);
    expect(categoryGroup([custom])).toBeUndefined();
  });
});

describe("search", () => {
  it("folds accents and case", () => {
    expect(fold("Reembolsável")).toBe("reembolsavel");
    expect(fold("AÇÃO")).toBe("acao");
  });
  it("highlights the first match ignoring accents", () => {
    expect(highlight("Reembolsável", "sav")).toEqual({ before: "Reembol", match: "sáv", after: "el" });
    expect(highlight("Casa", "")).toEqual({ before: "Casa", match: "", after: "" });
    expect(highlight("Casa", "zzz")).toEqual({ before: "Casa", match: "", after: "" });
  });
  it("lists the trees without a query, skipping hidden tags", () => {
    expect(pickerRows(groups, "").map((r) => [r.tag.name, r.depth])).toEqual([
      ["Casa", 0], ["Mercado", 1], ["Lazer", 0], ["Reembolsável", 0], ["Viagem", 0],
    ]);
  });
  it("matches by name or path when searching, flat", () => {
    expect(pickerRows(groups, "casa").map((r) => [r.tag.name, r.depth])).toEqual([["Casa", 0], ["Mercado", 0]]);
    expect(pickerRows(groups, "REEMBOLSAVEL").map((r) => r.tag.name)).toEqual(["Reembolsável"]);
    expect(pickerRows(groups, "secreta")).toEqual([]);
  });
  it("detects an existing top-level name", () => {
    expect(hasTopLevelNamed(categories, " casa ")).toBe(true);
    expect(hasTopLevelNamed(categories, "Mercado")).toBe(false);
  });
});

describe("selection", () => {
  it("adds to a non-exclusive group", () => {
    expect(addToSelection([custom], [10], 11)).toEqual([10, 11]);
    expect(addToSelection([custom], [10], 10)).toEqual([10]);
  });
  it("replaces the tag of the same exclusive group, including its subtree", () => {
    expect(addToSelection([categories, custom], [2, 10], 4)).toEqual([10, 4]);
    expect(addToSelection([exclusiveCustom], [20], 21)).toEqual([21]);
  });
});

describe("splitTagIds", () => {
  const leaf = (id: number, groupId: number) => ({ id, groupId, parentId: 0, name: `t${id}`, path: `t${id}`, colorSlot: 0, ownColorSlot: 0, hidden: false, usage: 0, totalUsage: 0, children: [] });
  const category = { id: 1, name: "Category", kind: "category", exclusive: true, tags: [leaf(10, 1), leaf(11, 1)] } as never;

  it("separates the category tag from the other tags, keeping the order", () => {
    expect(splitTagIds(category, [20, 10, 21])).toEqual({ categoryIds: [10], otherIds: [20, 21] });
  });

  it("keeps at most one category and treats everything as other when there is no category group", () => {
    expect(splitTagIds(category, [10, 11]).categoryIds).toEqual([10]);
    expect(splitTagIds(undefined, [10, 20])).toEqual({ categoryIds: [], otherIds: [10, 20] });
  });
});
