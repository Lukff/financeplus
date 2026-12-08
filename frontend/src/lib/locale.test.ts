import { describe, expect, it } from "vitest";
import { isMDY, parseLocale, profileLocale } from "./locale";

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

describe("profileLocale", () => {
  it.each([
    ["no choice and nothing saved follows the computer", undefined, undefined, null],
    ["an earlier language equal to the computer's follows it", undefined, "pt-BR", null],
    ["an earlier language that differs stays", undefined, "en", "en"],
    ["off follows the computer, whatever was saved before", "off", "en", null],
    ["a chosen language wins, even the computer's own", "pt-BR", "en", "pt-BR"],
  ] as const)("%s", (_name, override, earlier, want) => {
    expect(profileLocale("pt-BR", override, earlier)).toBe(want);
  });
});
