import { describe, expect, it } from "vitest";
import type { TagNode } from "$bindings";
import {
  addToSelection, chipClass, findTag, firstTreeClash, flattenTags, fold, hasTopLevelNamed, highlight, pickerRows, splitPath,
  subtreeIds, swapInSelection, treeConflict,
} from "./tags";

const tag = (id: number, name: string, over: Partial<TagNode> = {}): TagNode => ({
  id, parentId: 0, rootId: id, name, path: name, colorSlot: 1, ownColorSlot: 1, hidden: false, usage: 0, totalUsage: 0, children: [], ...over,
});

// Three trees: Casa (2) > Mercado (3) > Feira (6), and Casa > Aluguel (7); Lazer (4); Viagem (10).
// Secreta (5) is hidden.
const feira = tag(6, "Feira", { parentId: 3, rootId: 2, path: "Casa > Mercado > Feira" });
const mercado = tag(3, "Mercado", { parentId: 2, rootId: 2, path: "Casa > Mercado", ownColorSlot: 0, children: [feira] });
const aluguel = tag(7, "Aluguel", { parentId: 2, rootId: 2, path: "Casa > Aluguel", ownColorSlot: 0 });
const casa = tag(2, "Casa", { children: [aluguel, mercado] });
const lazer = tag(4, "Lazer", { colorSlot: 3, ownColorSlot: 3 });
const secreta = tag(5, "Secreta", { hidden: true });
const viagem = tag(10, "Viagem", { colorSlot: 0, ownColorSlot: 0 });
const tree = [casa, lazer, secreta, viagem];

describe("colors and names", () => {
  it("maps slots to chip classes, outlined without a slot", () => {
    expect(chipClass(1)).toBe("fp-chip--t1");
    expect(chipClass(8)).toBe("fp-chip--t8");
    expect(chipClass(0)).toBe("fp-chip--free");
    expect(chipClass(9)).toBe("fp-chip--free");
  });
  it("splits a path into parent and own name", () => {
    expect(splitPath("Casa > Mercado", "Mercado")).toEqual({ parent: "Casa", name: "Mercado" });
    expect(splitPath("A > B > C", "C")).toEqual({ parent: "A > B", name: "C" });
    expect(splitPath("Lazer", "Lazer")).toEqual({ parent: "", name: "Lazer" });
  });
});

describe("tree helpers", () => {
  it("flattens depth-first with depths", () => {
    expect(flattenTags(tree).map((f) => [f.tag.name, f.depth])).toEqual([
      ["Casa", 0], ["Aluguel", 1], ["Mercado", 1], ["Feira", 2], ["Lazer", 0], ["Secreta", 0], ["Viagem", 0],
    ]);
  });
  it("finds a tag at any depth, and a subtree", () => {
    expect(findTag(tree, 6)?.name).toBe("Feira");
    expect(findTag(tree, 10)?.name).toBe("Viagem");
    expect(findTag(tree, 99)).toBeUndefined();
    expect(subtreeIds(mercado)).toEqual([3, 6]);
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
    expect(pickerRows(tree, "").map((r) => [r.tag.name, r.depth])).toEqual([
      ["Casa", 0], ["Aluguel", 1], ["Mercado", 1], ["Feira", 2], ["Lazer", 0], ["Viagem", 0],
    ]);
  });
  it("matches by name or path when searching, flat", () => {
    expect(pickerRows(tree, "casa").map((r) => [r.tag.name, r.depth])).toEqual([["Casa", 0], ["Aluguel", 0], ["Mercado", 0], ["Feira", 0]]);
    expect(pickerRows(tree, "VIAGEM").map((r) => r.tag.name)).toEqual(["Viagem"]);
    expect(pickerRows(tree, "secreta")).toEqual([]);
  });
  it("detects an existing top-level name", () => {
    expect(hasTopLevelNamed(tree, " casa ")).toBe(true);
    expect(hasTopLevelNamed(tree, "Mercado")).toBe(false);
  });
});

describe("one tag per tree", () => {
  it("finds the chosen tag that blocks another by tree, whatever the depth or kinship", () => {
    expect(treeConflict(tree, [2], 3)?.id).toBe(2); // parent
    expect(treeConflict(tree, [6], 2)?.id).toBe(6); // child
    expect(treeConflict(tree, [3], 7)?.id).toBe(3); // sibling
    expect(treeConflict(tree, [6], 7)?.id).toBe(6); // cousin
  });
  it("does not block other trees, the tag itself or unknown tags", () => {
    expect(treeConflict(tree, [2], 4)).toBeUndefined();
    expect(treeConflict(tree, [2, 4], 10)).toBeUndefined();
    expect(treeConflict(tree, [3], 3)).toBeUndefined();
    expect(treeConflict(tree, [3], 99)).toBeUndefined();
  });
  it("adds tags of different trees and refuses a second tag of a tree", () => {
    expect(addToSelection(tree, [3], 4)).toEqual([3, 4]);
    expect(addToSelection(tree, [3, 4], 10)).toEqual([3, 4, 10]);
    expect(addToSelection(tree, [3], 7)).toEqual([3]);
    expect(addToSelection(tree, [3], 3)).toEqual([3]);
  });
  it("swaps the tag of the same tree on request", () => {
    expect(swapInSelection(tree, [3, 4], 7)).toEqual([4, 7]);
    expect(swapInSelection(tree, [3], 4)).toEqual([3, 4]);
  });
  it("names the first clash of a list", () => {
    expect(firstTreeClash(tree, [3, 4, 10])).toBeUndefined();
    expect(firstTreeClash(tree, [3, 4, 6])?.map((t) => t.id)).toEqual([3, 6]);
  });
});
