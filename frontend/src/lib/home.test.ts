import { describe, expect, it } from "vitest";
import type { HomeAccountView } from "$bindings";
import { hasNoAccounts, resultTone, untaggedAccount, untaggedLink } from "./home";

const acc = (id: number, name: string): HomeAccountView => ({ id, name, group: "", subtype: "", balance: 0, statement: null });

describe("untaggedLink", () => {
  it("opens the register of the account with the most entries, filtered", () => {
    expect(untaggedLink({ untaggedCount: 5, untaggedAccountId: 7 })).toBe("/contas/7?sem-tags=1");
  });

  it("has no link when nothing is untagged or no account is known", () => {
    expect(untaggedLink({ untaggedCount: 0, untaggedAccountId: 0 })).toBeNull();
    expect(untaggedLink({ untaggedCount: 3, untaggedAccountId: 0 })).toBeNull();
  });
});

describe("untaggedAccount", () => {
  it("finds the account among assets and liabilities", () => {
    const summary = { assets: [acc(1, "Nubank")], liabilities: [acc(2, "Visa")], untaggedAccountId: 2 };
    expect(untaggedAccount(summary)?.name).toBe("Visa");
    expect(untaggedAccount({ ...summary, untaggedAccountId: 9 })).toBeUndefined();
  });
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
