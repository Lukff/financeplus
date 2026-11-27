import { describe, expect, it } from "vitest";
import { isMDY, parseLocale } from "./locale";

describe("parseLocale", () => {
  it("keeps the two known locales", () => {
    expect(parseLocale("pt-BR")).toBe("pt-BR");
    expect(parseLocale("en")).toBe("en");
  });

  it("falls back to pt-BR for anything else", () => {
    expect(parseLocale(null)).toBe("pt-BR");
    expect(parseLocale(undefined)).toBe("pt-BR");
    expect(parseLocale("")).toBe("pt-BR");
    expect(parseLocale("fr")).toBe("pt-BR");
  });
});

describe("isMDY", () => {
  it("uses month-first dates only for English", () => {
    expect(isMDY("en")).toBe(true);
    expect(isMDY("pt-BR")).toBe(false);
  });
});
