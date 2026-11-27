import { describe, expect, test } from "vitest";
import { convertByRate, formatImpliedRate } from "./currency";
import { overwriteGetLocale } from "./paraglide/runtime";

describe("convertByRate", () => {
  test("converts with half-away-from-zero rounding", () => {
    expect(convertByRate(1000, 11, 2)).toBe(5500);
    expect(convertByRate(1, 3, 2)).toBe(2);
    expect(convertByRate(-1, 3, 2)).toBe(-2);
    expect(convertByRate(1000, 0, 1)).toBe(0);
    expect(convertByRate(1000, 5, 0)).toBe(0);
    expect(convertByRate(0, 5, 1)).toBe(0);
  });
});

describe("formatImpliedRate", () => {
  test("formats implied rate in pt-BR and en", () => {
    overwriteGetLocale(() => "pt-BR");
    expect(formatImpliedRate(55000, 10000, "BRL", "USD")).toBe("1 USD = R$ 5,50");
    expect(formatImpliedRate(550, 100, "BRL", "JPY")).toBe("1 JPY = R$ 0,055");

    overwriteGetLocale(() => "en");
    expect(formatImpliedRate(55000, 10000, "BRL", "USD")).toBe("1 USD = R$ 5.50");
    expect(formatImpliedRate(0, 10000, "BRL", "USD")).toBe("");
  });
});
