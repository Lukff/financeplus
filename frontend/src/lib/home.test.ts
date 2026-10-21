import { describe, expect, it } from "vitest";
import type { HomeAccountView } from "$bindings";
import { hasNoAccounts, resultTone, uncategorizedAccount, uncategorizedLink } from "./home";

const acc = (id: number, name: string): HomeAccountView => ({ id, name, group: "", subtype: "", balance: 0 });

describe("uncategorizedLink", () => {
  it("opens the register of the account with the most entries, filtered", () => {
    expect(uncategorizedLink({ uncategorizedCount: 5, uncategorizedAccountId: 7 })).toBe("/contas/7?sem-categoria=1");
  });

  it("has no link when nothing is uncategorized or no account is known", () => {
    expect(uncategorizedLink({ uncategorizedCount: 0, uncategorizedAccountId: 0 })).toBeNull();
    expect(uncategorizedLink({ uncategorizedCount: 3, uncategorizedAccountId: 0 })).toBeNull();
  });
});

describe("uncategorizedAccount", () => {
  it("finds the account among assets and liabilities", () => {
    const summary = { assets: [acc(1, "Nubank")], liabilities: [acc(2, "Visa")], uncategorizedAccountId: 2 };
    expect(uncategorizedAccount(summary)?.name).toBe("Visa");
    expect(uncategorizedAccount({ ...summary, uncategorizedAccountId: 9 })).toBeUndefined();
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
