import { describe, expect, it } from "vitest";
import { amountParts, badgeClasses } from "./atoms";

describe("amountParts", () => {
  it("formats centavos with the real minus", () => {
    expect(amountParts({ value: -12345 }).text).toBe("−R$ 123,45");
    expect(amountParts({ value: 5 }).text).toBe("R$ 0,05");
  });

  it("adds the size and muted classes only when asked", () => {
    expect(amountParts({ value: 1 }).classes).toEqual(["fp-amount"]);
    expect(amountParts({ value: 1, size: "lg", muted: true }).classes).toEqual([
      "fp-amount",
      "fp-amount--lg",
      "fp-muted",
    ]);
  });

  it("takes a fixed tone without an account", () => {
    expect(amountParts({ value: 1, tone: "income" }).classes).toContain("fp-amount--income");
    expect(amountParts({ value: 1, tone: "transfer" }).classes).toContain("fp-amount--transfer");
    expect(amountParts({ value: 1, tone: "forecast" }).classes).toContain("fp-amount--forecast");
  });

  it("reads a liability register amount as debt", () => {
    const card = { type: "liability" };
    expect(amountParts({ value: 5000, account: card }).text).toBe("−R$ 50,00");
    expect(amountParts({ value: 5000, account: { type: "asset" } }).classes).toContain("fp-amount--income");
  });
});

describe("badgeClasses", () => {
  it("is neutral without a tone", () => {
    expect(badgeClasses()).toEqual(["fp-badge"]);
    expect(badgeClasses("warning")).toEqual(["fp-badge", "fp-badge--warning"]);
  });
});
