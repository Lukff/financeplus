import { describe, expect, it } from "vitest";
import {
  asState,
  canFinish,
  difference,
  differenceKind,
  initialMarked,
  markedTotal,
  nextCleared,
  signedBalance,
  toggleMark,
  toggleNeedsConfirmation,
  type Candidate,
} from "./reconcile";

const candidates: Candidate[] = [
  { splitId: 1, amount: 150000, cleared: false },
  { splitId: 2, amount: -1000, cleared: true },
  { splitId: 3, amount: -2000, cleared: false },
];

describe("cleared toggle", () => {
  it("marks a not reconciled line and unmarks the others", () => {
    expect(nextCleared("none")).toBe(true);
    expect(nextCleared("cleared")).toBe(false);
    expect(nextCleared("reconciled")).toBe(false);
  });
  it("asks for confirmation only on reconciled lines", () => {
    expect(toggleNeedsConfirmation("reconciled")).toBe(true);
    expect(toggleNeedsConfirmation("cleared")).toBe(false);
    expect(toggleNeedsConfirmation("none")).toBe(false);
  });
  it("reads unknown states as none", () => {
    expect(asState("cleared")).toBe("cleared");
    expect(asState("")).toBe("none");
    expect(asState("weird")).toBe("none");
  });
});

describe("session arithmetic", () => {
  it("pre-marks the cleared lines", () => {
    expect([...initialMarked(candidates)]).toEqual([2]);
  });
  it("adds up only the marked lines", () => {
    expect(markedTotal(candidates, new Set([1, 2]))).toBe(149000);
    expect(markedTotal(candidates, new Set())).toBe(0);
  });
  it("computes the live difference", () => {
    expect(difference(147000, 0, markedTotal(candidates, new Set([1, 2, 3])))).toBe(0);
    expect(difference(147000, 0, markedTotal(candidates, new Set([1, 2])))).toBe(-2000);
    expect(difference(147000, 100000, 47000)).toBe(0);
    // A card: the debt owed is positive, payments reduce it.
    expect(difference(27000, 0, 30000 + 7000 - 10000)).toBe(0);
  });
  it("classifies the difference and allows finishing only at zero", () => {
    expect(differenceKind(0)).toBe("zero");
    expect(differenceKind(500)).toBe("missing");
    expect(differenceKind(-500)).toBe("excess");
    expect(canFinish(0)).toBe(true);
    expect(canFinish(1)).toBe(false);
    expect(canFinish(-1)).toBe(false);
  });
  it("toggles a mark without mutating the set", () => {
    const base = new Set([1]);
    expect([...toggleMark(base, 2)].sort()).toEqual([1, 2]);
    expect([...toggleMark(base, 1)]).toEqual([]);
    expect([...base]).toEqual([1]);
  });
});

describe("signedBalance", () => {
  it("applies the negative checkbox", () => {
    expect(signedBalance(null, true)).toBeNull();
    expect(signedBalance(5000, false)).toBe(5000);
    expect(signedBalance(5000, true)).toBe(-5000);
    expect(signedBalance(0, true)).toBe(0);
  });
});
