import { describe, expect, it } from "vitest";
import {
  allSelected,
  clampIndex,
  clickSelection,
  emptySelection,
  modsOf,
  rangeIds,
  selectAll,
  sumKnown,
  toggled,
} from "./selection";

const ordered = [50, 40, 30, 20, 10];
const plain = { shift: false, toggle: false };

describe("rangeIds", () => {
  it("is inclusive and works in either direction", () => {
    expect(rangeIds(ordered, 1, 3)).toEqual([40, 30, 20]);
    expect(rangeIds(ordered, 3, 1)).toEqual([40, 30, 20]);
    expect(rangeIds(ordered, 2, 2)).toEqual([30]);
  });
  it("clamps to the list and handles an empty one", () => {
    expect(rangeIds(ordered, -4, 1)).toEqual([50, 40]);
    expect(rangeIds(ordered, 3, 99)).toEqual([20, 10]);
    expect(rangeIds([], 0, 3)).toEqual([]);
  });
});

describe("clickSelection", () => {
  it("toggles a row and anchors on it", () => {
    let s = clickSelection(emptySelection, 2, 30, plain, null);
    expect([...s.ids]).toEqual([30]);
    expect(s.anchor).toBe(2);
    s = clickSelection(s, 2, 30, { shift: false, toggle: true }, null);
    expect(s.ids.size).toBe(0);
  });
  it("shift adds the range from the anchor and keeps the anchor and earlier picks", () => {
    let s = clickSelection(emptySelection, 0, 50, plain, ordered);
    s = clickSelection(s, 3, 20, { shift: true, toggle: false }, ordered);
    expect([...s.ids].sort()).toEqual([20, 30, 40, 50]);
    expect(s.anchor).toBe(0);
    s = clickSelection(s, 4, 10, { shift: true, toggle: false }, ordered);
    expect(s.ids.size).toBe(5);
  });
  it("shift without an anchor, or without the ordered ids, just toggles", () => {
    expect([...clickSelection(emptySelection, 2, 30, { shift: true, toggle: false }, ordered).ids]).toEqual([30]);
    const anchored = clickSelection(emptySelection, 0, 50, plain, null);
    expect([...clickSelection(anchored, 3, 20, { shift: true, toggle: false }, null).ids].sort()).toEqual([20, 50]);
  });
  it("does not mutate the previous state", () => {
    const first = clickSelection(emptySelection, 0, 50, plain, null);
    clickSelection(first, 1, 40, plain, null);
    expect([...first.ids]).toEqual([50]);
  });
});

describe("helpers", () => {
  it("selectAll and allSelected", () => {
    const s = selectAll(ordered);
    expect(s.ids.size).toBe(5);
    expect(allSelected(s.ids, ordered)).toBe(true);
    expect(allSelected(toggled(s.ids, 30), ordered)).toBe(false);
    expect(allSelected(new Set(), [])).toBe(false);
    expect(selectAll([]).anchor).toBeNull();
  });
  it("clampIndex stays inside the list", () => {
    expect(clampIndex(0, -1, 5)).toBe(0);
    expect(clampIndex(4, 1, 5)).toBe(4);
    expect(clampIndex(2, 1, 5)).toBe(3);
    expect(clampIndex(0, 1, 0)).toBe(0);
  });
  it("modsOf treats cmd as ctrl", () => {
    expect(modsOf({ shiftKey: true, ctrlKey: false, metaKey: false })).toEqual({ shift: true, toggle: false });
    expect(modsOf({ shiftKey: false, ctrlKey: false, metaKey: true })).toEqual({ shift: false, toggle: true });
  });
});

describe("sumKnown", () => {
  const amounts = new Map([
    [1, -1000],
    [2, 250],
    [3, -50],
  ]);
  it("adds known amounts with their sign", () => {
    expect(sumKnown([1, 2, 3], amounts)).toEqual({ total: -800, unknown: [] });
  });
  it("lists the ids it cannot sum", () => {
    expect(sumKnown(new Set([2, 9, 8]), amounts)).toEqual({ total: 250, unknown: [9, 8] });
  });
  it("is zero for an empty selection", () => {
    expect(sumKnown([], amounts)).toEqual({ total: 0, unknown: [] });
  });
});
