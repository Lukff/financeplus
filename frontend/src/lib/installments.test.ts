import { describe, expect, it } from "vitest";
import { installmentDates, installmentLabel, splitTotal, totalFor } from "./installments";

const cal = (closingDay: number, dueDay: number) => ({ closingDay, dueDay });

describe("installments", () => {
  it("splits a total with the remainder on the first", () => {
    expect(splitTotal(10000, 3)).toEqual([3334, 3333, 3333]);
    expect(splitTotal(99999, 7).reduce((a, b) => a + b, 0)).toBe(99999);
  });

  it("reads the typed amount as total or per installment", () => {
    expect(totalFor("total", 10000, 4)).toBe(10000);
    expect(totalFor("each", 2500, 4)).toBe(10000);
    expect(totalFor("each", null, 4)).toBe(0);
  });

  it("puts one installment in each fatura", () => {
    expect(installmentDates(cal(10, 17), "2026-03-05", 4)).toEqual(["2026-03-05", "2026-04-05", "2026-05-05", "2026-06-05"]);
    expect(installmentDates(cal(31, 10), "2026-01-31", 4)).toEqual(["2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30"]);
    expect(installmentDates(cal(30, 10), "2026-03-31", 3)).toEqual(["2026-03-31", "2026-05-01", "2026-05-31"]);
  });

  it("labels the badge", () => {
    expect(installmentLabel(3, 10)).toBe("3 de 10");
    expect(installmentLabel(0, 10)).toBe("");
  });
});
