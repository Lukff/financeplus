import { describe, expect, it } from "vitest";
import {
  NEUTRAL_COLOR,
  divergingColor,
  sequentialColor,
  sequentialStep,
  seriesColors,
  slotFor,
  tagColor,
  tagSoftColors,
} from "./chartColors";

describe("slotFor", () => {
  it.each([
    [1, 1],
    [8, 8],
    [9, 1],
    [10, 2],
    [16, 8],
    [17, 1],
    [0, 8],
  ])("position %i uses slot %i", (index, slot) => {
    expect(slotFor(index)).toBe(slot);
  });
});

describe("tagColor", () => {
  it("maps a slot to its token", () => {
    expect(tagColor(1)).toBe("var(--tag-1)");
    expect(tagColor(8)).toBe("var(--tag-8)");
  });
  it("cycles past eight", () => {
    expect(tagColor(9)).toBe("var(--tag-1)");
  });
  it.each([null, undefined, 0, -3, Number.NaN])("uses the neutral color for %s", (slot) => {
    expect(tagColor(slot)).toBe(NEUTRAL_COLOR);
  });
  it("never returns a raw color", () => {
    for (let i = 0; i < 20; i++) expect(tagColor(i)).toMatch(/^var\(--[a-z0-9-]+\)$/);
  });
});

describe("tagSoftColors", () => {
  it("returns the background and ink tokens of the slot", () => {
    expect(tagSoftColors(3)).toEqual({ bg: "var(--tag-3-bg)", ink: "var(--tag-3-ink)" });
  });
  it("falls back to neutral surface tokens", () => {
    expect(tagSoftColors(null)).toEqual({ bg: "var(--surface-sunken)", ink: "var(--ink-muted)" });
  });
});

describe("seriesColors", () => {
  it("gives one slot per series in order", () => {
    expect(seriesColors(3)).toEqual(["var(--tag-1)", "var(--tag-2)", "var(--tag-3)"]);
    expect(seriesColors(0)).toEqual([]);
  });
});

describe("sequential scale", () => {
  it("clamps steps to 1..7", () => {
    expect(sequentialStep(0)).toBe("var(--seq-1)");
    expect(sequentialStep(4)).toBe("var(--seq-4)");
    expect(sequentialStep(99)).toBe("var(--seq-7)");
  });
  it("maps a value on 0..max to a step", () => {
    expect(sequentialColor(0, 100)).toBe("var(--seq-1)");
    expect(sequentialColor(100, 100)).toBe("var(--seq-7)");
    expect(sequentialColor(50, 100)).toBe("var(--seq-4)");
    expect(sequentialColor(500, 100)).toBe("var(--seq-7)");
  });
  it("is the lightest step with no range", () => {
    expect(sequentialColor(10, 0)).toBe("var(--seq-1)");
    expect(sequentialColor(-10, 100)).toBe("var(--seq-1)");
  });
});

describe("diverging scale", () => {
  it("is orange below zero and blue above", () => {
    expect(divergingColor(-100, 100)).toBe("var(--div-neg-3)");
    expect(divergingColor(-50, 100)).toBe("var(--div-neg-2)");
    expect(divergingColor(-34, 100)).toBe("var(--div-neg-1)");
    expect(divergingColor(34, 100)).toBe("var(--div-pos-1)");
    expect(divergingColor(100, 100)).toBe("var(--div-pos-3)");
  });
  it("is the neutral middle around zero", () => {
    expect(divergingColor(0, 100)).toBe("var(--div-mid)");
    expect(divergingColor(10, 100)).toBe("var(--div-mid)");
    expect(divergingColor(5, 0)).toBe("var(--div-mid)");
  });
  it("clamps beyond the range", () => {
    expect(divergingColor(1000, 100)).toBe("var(--div-pos-3)");
    expect(divergingColor(-1000, 100)).toBe("var(--div-neg-3)");
  });
});
