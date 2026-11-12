import { describe, expect, it } from "vitest";
import { slotColor } from "../tags";
import {
  NEUTRAL_COLOR,
  divergingColor,
  sequentialColor,
  sequentialStep,
  seriesColors,
  slotFor,
  tagColor,
  tagSlotColor,
  TAG_SLOTS,
  tagSoftColors,
  tagToneColor,
  TONE_STEPS,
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

// --- tag slot and tone colors (UX1-S2) ---------------------------------------------------------

// Slot values of both themes (tokens.css), to check lightness gaps of the tones.
const LIGHT = ["#2a78d6", "#e8612c", "#1b9a6c", "#d4558c", "#b07d00", "#0089a3", "#8a5a2b", "#a23c9b"];
const DARK = ["#2a78d6", "#e8612c", "#1b9a6c", "#d4558c", "#b07d00", "#0089a3", "#906031", "#a741a0"];

function oklabL(hex: string): number {
  const lin = (v: number) => {
    const c = v / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  const [r, g, b] = [1, 3, 5].map((i) => lin(parseInt(hex.slice(i, i + 2), 16)));
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
}

/** Lightness of a tone: parses the color-mix the helper returns and mixes in OKLab lightness. */
function toneLightness(tone: string, base: string): number {
  const baseL = oklabL(base);
  if (tone === "var(--tag-1)" || !tone.startsWith("color-mix")) return baseL;
  const match = /color-mix\(in oklab, var\(--tag-\d\) (\d+)%, (white|black)\)/.exec(tone)!;
  const keep = Number(match[1]) / 100;
  return keep * baseL + (1 - keep) * (match[2] === "white" ? 1 : 0);
}

describe("tagSlotColor", () => {
  it("is the slot token, neutral without a slot", () => {
    expect(tagSlotColor(3)).toBe("var(--tag-3)");
    expect(tagSlotColor(0)).toBe(NEUTRAL_COLOR);
    expect(tagSlotColor(null)).toBe(NEUTRAL_COLOR);
  });
});

describe("tagToneColor", () => {
  it("makes the first tone the slot color", () => {
    for (let slot = 1; slot <= 8; slot++) for (const count of [1, 2, 3, 4, 6]) expect(tagToneColor(slot, 0, count)).toBe(tagSlotColor(slot));
  });

  it.each([2, 3, 4])("gives %i children distinct tones with a lightness gap, in both themes", (count) => {
    for (const bases of [LIGHT, DARK]) {
      bases.forEach((base, k) => {
        const slot = k + 1;
        const tones = Array.from({ length: count }, (_, i) => tagToneColor(slot, i, count));
        expect(new Set(tones).size).toBe(count);
        const ls = tones.map((t) => toneLightness(t.replace(`--tag-${slot}`, "--tag-1"), base)).sort((a, b) => a - b);
        for (let i = 1; i < ls.length; i++) expect(ls[i] - ls[i - 1]).toBeGreaterThan(0.05);
      });
    }
  });

  it("keeps the last step for more children than steps, and is neutral without a slot", () => {
    const last = tagToneColor(2, TONE_STEPS.length - 1, 9);
    expect(tagToneColor(2, 7, 9)).toBe(last);
    expect(tagToneColor(0, 2, 3)).toBe(NEUTRAL_COLOR);
  });

  it("clamps the index to the count (a lone item is the slot color)", () => {
    expect(tagToneColor(5, 3, 1)).toBe(tagSlotColor(5));
  });
});

// From e2e/tag-colors.spec.ts: a tag has one color on every surface. The slot is the tag's, never its rank.
describe("one color per tag on every surface", () => {
  it("the chip swatch and the chart color of a slot are the same token", () => {
    for (let slot = 1; slot <= TAG_SLOTS; slot++) expect(tagSlotColor(slot)).toBe(slotColor(slot));
    expect(tagSlotColor(null)).toBe(slotColor(0));
  });

  it("inside a tree the first child has the slot color and the next ones differ from it", () => {
    const first = tagToneColor(1, 0, 2);
    expect(first).toBe(tagSlotColor(1));
    expect(tagToneColor(1, 1, 2)).not.toBe(first);
  });
});
