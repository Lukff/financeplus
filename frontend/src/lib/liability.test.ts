import { describe, expect, it } from "vitest";
import { amountToneClass, amountView, balanceKind, isLiability } from "./liability";
import type { AccountRef } from "./register";

const acct = (type: string) => ({ type });
const own: AccountRef = { id: 1, type: "asset", root: false };
const spending: AccountRef = { id: 40, type: "expense", root: false };
const salary: AccountRef = { id: 3, type: "income", root: true };

describe("balanceKind", () => {
  it.each([
    ["card", "liability", true],
    ["loan", "liability", true],
    ["bank", "asset", false],
    ["wallet", "asset", false],
    ["receivable", "asset", false],
  ])("%s", (_name, type, liability) => {
    expect(isLiability(acct(type))).toBe(liability);
    expect(balanceKind(acct(type))).toBe(liability ? "owe" : "balance");
  });
  it("treats an unknown account as an asset", () => {
    expect(balanceKind(undefined)).toBe("balance");
  });
});

describe("amountView on a liability (card, loan)", () => {
  const card = acct("liability");
  it("reads a purchase as money out, in ink", () => {
    expect(amountView(52000, card, spending)).toEqual({ value: -52000, tone: "plain" });
  });
  it("reads a payment from an own account as neutral, never green", () => {
    const v = amountView(-52000, card, own);
    expect(v).toEqual({ value: 52000, tone: "transfer" });
    expect(amountToneClass(v.tone)).toBe("fp-amount--transfer");
  });
  it("reads a refund as positive but not green", () => {
    const v = amountView(-1500, card, spending);
    expect(v.value).toBe(1500);
    expect(amountToneClass(v.tone)).toBe("");
  });
  it("reads a loan withdrawal from an own account as neutral money out", () => {
    expect(amountView(100000, card, own)).toEqual({ value: -100000, tone: "transfer" });
  });
  it("keeps a multi-part line in ink", () => {
    expect(amountView(3000, card, undefined)).toEqual({ value: -3000, tone: "plain" });
  });
});

describe("amountView on an asset (bank, wallet, receivable)", () => {
  it("is unchanged: money in is green, money out is ink, own-account moves are neutral", () => {
    const bank = acct("asset");
    expect(amountView(10000, bank, salary)).toEqual({ value: 10000, tone: "income" });
    expect(amountView(-2500, bank, spending)).toEqual({ value: -2500, tone: "plain" });
    expect(amountView(-2500, bank, own)).toEqual({ value: -2500, tone: "transfer" });
  });
});
