import { describe, expect, it } from "vitest";
import type { TagNode } from "$bindings";
import {
  addToSelection,
  childNamed,
  chipClass,
  creationSwap,
  findTag,
  newPath,
  parseTypedPath,
  planPath,
  searchText,
  firstTreeClash,
  flattenTags,
  fold,
  hasTopLevelNamed,
  highlight,
  pickerRows,
  splitArchived,
  splitPath,
  subtreeIds,
  swapInSelection,
  treeConflict,
} from "./tags";

const tag = (id: number, name: string, over: Partial<TagNode> = {}): TagNode => ({
  id,
  parentId: 0,
  rootId: id,
  name,
  path: name,
  colorSlot: 1,
  ownColorSlot: 1,
  hidden: false,
  usage: 0,
  totalUsage: 0,
  children: [],
  ...over,
});

// Three trees: Casa (2) > Mercado (3) > Feira (6), and Casa > Aluguel (7); Lazer (4); Viagem (10).
// Secreta (5) is hidden.
const feira = tag(6, "Feira", { parentId: 3, rootId: 2, path: "Casa > Mercado > Feira" });
const mercado = tag(3, "Mercado", {
  parentId: 2,
  rootId: 2,
  path: "Casa > Mercado",
  ownColorSlot: 0,
  children: [feira],
});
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
      ["Casa", 0],
      ["Aluguel", 1],
      ["Mercado", 1],
      ["Feira", 2],
      ["Lazer", 0],
      ["Secreta", 0],
      ["Viagem", 0],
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
      ["Casa", 0],
      ["Aluguel", 1],
      ["Mercado", 1],
      ["Feira", 2],
      ["Lazer", 0],
      ["Viagem", 0],
    ]);
  });
  it("matches by name or path when searching, flat", () => {
    expect(pickerRows(tree, "casa").map((r) => [r.tag.name, r.depth])).toEqual([
      ["Casa", 0],
      ["Aluguel", 0],
      ["Mercado", 0],
      ["Feira", 0],
    ]);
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

describe("typing a path to create a tag", () => {
  it("splits the text on > or ›, trimming and collapsing spaces", () => {
    expect(parseTypedPath("Casa")).toEqual({ names: ["Casa"], complete: false });
    expect(parseTypedPath(" Casa >  Mercado  ")).toEqual({ names: ["Casa", "Mercado"], complete: true });
    expect(parseTypedPath("Casa›Mercado>Feira  nova")).toEqual({
      names: ["Casa", "Mercado", "Feira nova"],
      complete: true,
    });
  });
  it("is not complete while a name is still missing", () => {
    expect(parseTypedPath("Casa > ").complete).toBe(false);
    expect(parseTypedPath("Casa > > Feira").complete).toBe(false);
    expect(parseTypedPath("> Feira").complete).toBe(false);
  });
  it("searches with the stored separator, so a path finds the children of a tag", () => {
    expect(searchText("  casa>mer ")).toBe("casa > mer");
    expect(searchText("casa > ")).toBe("casa > ");
    expect(searchText(" Casa ")).toBe("Casa");
    expect(pickerRows(tree, "casa>mer").map((r) => r.tag.name)).toEqual(["Mercado", "Feira"]);
    expect(pickerRows(tree, "casa › ").map((r) => r.tag.name)).toEqual(["Aluguel", "Mercado", "Feira"]);
  });
  it("finds a child by name ignoring case and accents", () => {
    expect(childNamed(tree, undefined, "LAZER")?.id).toBe(4);
    expect(childNamed(tree, casa, " mercado ")?.id).toBe(3);
    expect(childNamed(tree, casa, "Feira")).toBeUndefined();
    expect(childNamed(tree, mercado, "feira")?.id).toBe(6);
  });
  it("plans the names that are missing below the deepest existing tag", () => {
    expect(planPath(tree, ["casa", "Mercado", "Padaria"])).toMatchObject({ parent: { id: 3 }, create: ["Padaria"] });
    expect(planPath(tree, ["Casa", "Reforma", "Pintura"])).toMatchObject({
      parent: { id: 2 },
      create: ["Reforma", "Pintura"],
    });
    expect(planPath(tree, ["Estudos", "Cursos"])).toMatchObject({ parent: undefined, create: ["Estudos", "Cursos"] });
  });
  it("plans nothing when the whole path exists, naming the tag", () => {
    const plan = planPath(tree, ["Casa", "Mercado", "Feira"]);
    expect(plan.create).toEqual([]);
    expect(plan.existing?.id).toBe(6);
  });
  it("builds the path the new tags will have", () => {
    expect(newPath(mercado, ["Padaria"])).toBe("Casa > Mercado > Padaria");
    expect(newPath(undefined, ["Estudos", "Cursos"])).toBe("Estudos > Cursos");
  });
});

describe("a new tag takes the place of the chosen tag of its tree", () => {
  it("finds nothing to replace for a new tree or an untouched tree", () => {
    expect(creationSwap(tree, [3], undefined)).toBeUndefined();
    expect(creationSwap(tree, [4], casa)).toBeUndefined();
    expect(creationSwap(tree, [], casa)).toBeUndefined();
  });
  it("replaces the parent itself or an ancestor, as a more specific tag", () => {
    expect(creationSwap(tree, [2], casa)).toMatchObject({ old: { id: 2 }, moreSpecific: true });
    expect(creationSwap(tree, [2], mercado)).toMatchObject({ old: { id: 2 }, moreSpecific: true });
    expect(creationSwap(tree, [3], mercado)).toMatchObject({ old: { id: 3 }, moreSpecific: true });
  });
  it("replaces an unrelated tag of the same tree and says so", () => {
    expect(creationSwap(tree, [7], mercado)).toMatchObject({ old: { id: 7 }, moreSpecific: false });
    expect(creationSwap(tree, [6], casa)).toMatchObject({ old: { id: 6 }, moreSpecific: false }); // a descendant is not an ancestor
  });
  it("the swapped selection ends with the new tag and keeps the other trees", () => {
    const created = tag(30, "Padaria", { parentId: 3, rootId: 2, path: "Casa > Mercado > Padaria", ownColorSlot: 0 });
    const next = [{ ...casa, children: [aluguel, { ...mercado, children: [feira, created] }] }, lazer, secreta, viagem];
    expect(swapInSelection(next, [7, 4], 30)).toEqual([4, 30]);
    expect(swapInSelection(next, [4], 30)).toEqual([4, 30]);
  });
});

describe("splitArchived", () => {
  it("moves archived tags to their own list, in tree order, and keeps one with a live child in place", () => {
    const oldTrip = tag(11, "Paris", { parentId: 10, rootId: 10, path: "Viagem > Paris", hidden: true });
    const live = tag(13, "Bahia", { parentId: 12, rootId: 12, path: "Festas > Bahia" });
    const parties = tag(12, "Festas", { hidden: true, children: [live] });
    const trips = tag(10, "Viagem", { children: [oldTrip] });
    const out = splitArchived([casa, secreta, trips, parties]);
    expect(out.archived.map((t) => t.id)).toEqual([5, 11]);
    expect(out.tree.map((t) => t.id)).toEqual([2, 10, 12]);
    expect(out.tree[1].children).toEqual([]);
    expect(out.tree[2].children?.map((t) => t.id)).toEqual([13]);
    expect(flattenTags(out.tree).map((f) => f.tag.id)).toContain(6);
  });
});
