import { describe, expect, it } from "vitest";
import { mergeLastAccounts, normalizePreference, parseLastAccounts, payFromKey, planMigration } from "./preferences";

describe("normalizePreference", () => {
  it.each([
    ["theme", "dark", { value: "dark" }],
    ["theme", "blue", { code: "preference_invalid" }],
    ["content_width", "full", { value: "full" }],
    ["content_width", "wide", { code: "preference_invalid" }],
    ["pay_from.12", "007", { value: "7" }],
    ["pay_from.12", "0", { code: "preference_invalid" }],
    ["pay_from.12", "x", { code: "preference_invalid" }],
    ["pay_from.x", "7", { code: "preference_unknown" }],
    ["sidebar", "collapsed", { code: "preference_unknown" }],
    ["quick_entry.last_accounts", '{"transfer":{"to":3,"from":2}}', { value: '{"transfer":{"from":2,"to":3}}' }],
    ["quick_entry.last_accounts", '{"card":{"from":1}}', { code: "preference_invalid" }],
    ["quick_entry.last_accounts", '{"expense":{"from":-1}}', { code: "preference_invalid" }],
    ["quick_entry.last_accounts", "nope", { code: "preference_invalid" }],
  ])("%s = %s", (key, value, expected) => {
    expect(normalizePreference(key, value)).toEqual(expected);
  });
});

describe("last accounts", () => {
  it("reads nothing from missing or broken text", () => {
    expect(parseLastAccounts(undefined)).toEqual({});
    expect(parseLastAccounts("nope")).toEqual({});
    expect(parseLastAccounts("[1]")).toEqual({});
  });

  it("merges one kind and keeps the others", () => {
    const first = mergeLastAccounts(undefined, "expense", { from: 4 });
    const second = mergeLastAccounts(first, "transfer", { from: 4, to: 9 });
    expect(parseLastAccounts(second)).toEqual({ expense: { from: 4 }, transfer: { from: 4, to: 9 } });
    expect(parseLastAccounts(mergeLastAccounts(second, "expense", { from: 5 })).expense).toEqual({ from: 5 });
  });

  it("drops empty ids", () => {
    expect(parseLastAccounts(mergeLastAccounts(undefined, "income", { from: 0, to: 3 })).income).toEqual({ to: 3 });
  });
});

describe("planMigration", () => {
  it("copies only what the ledger lacks and what is valid", () => {
    const stored = { theme: "light" };
    const legacy = {
      theme: "dark", // the ledger has its own
      content_width: "full",
      [payFromKey(5)]: "8",
      [payFromKey(6)]: "abc", // unusable
      "quick_entry.last_accounts": '{"expense":{"from":2}}',
    };
    expect(planMigration(stored, legacy)).toEqual({
      content_width: "full",
      [payFromKey(5)]: "8",
      "quick_entry.last_accounts": '{"expense":{"from":2}}',
    });
  });

  it("plans nothing when there is nothing older", () => {
    expect(planMigration({}, {})).toEqual({});
  });
});
