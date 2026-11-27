import { describe, expect, it } from "vitest";
import type { HomeAccountView } from "$bindings";
import { hasNoAccounts, resultTone } from "./home";

const acc = (id: number, name: string): HomeAccountView => ({
  id,
  name,
  group: "",
  subtype: "",
  currency: "BRL",
  balance: 0,
  mainBalance: null,
  statement: null,
});

describe("hasNoAccounts", () => {
  it("is true only when both lists are empty", () => {
    expect(hasNoAccounts({ assets: [], liabilities: [] })).toBe(true);
    expect(hasNoAccounts({ assets: [acc(1, "A")], liabilities: [] })).toBe(false);
    expect(hasNoAccounts({ assets: [], liabilities: [acc(2, "B")] })).toBe(false);
  });
});

describe("resultTone", () => {
  it.each([
    [1, "positive"],
    [-1, "negative"],
    [0, "flat"],
  ])("%i is %s", (value, tone) => {
    expect(resultTone(value)).toBe(tone);
  });
});
