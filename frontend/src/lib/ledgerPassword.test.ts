import { describe, expect, it } from "vitest";
import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH, passwordProblem } from "./ledgerPassword";

describe("passwordProblem", () => {
  it.each([
    ["", "", "too_short"],
    ["1234567", "1234567", "too_short"],
    ["ãéíõüçàâ".slice(0, 7), "ãéíõüçàâ".slice(0, 7), "too_short"],
    ["12345678", "12345678", null],
    ["12345678", "12345679", "mismatch"],
    ["12345678", "", "mismatch"],
    ["😀".repeat(8), "😀".repeat(8), null],
    ["a".repeat(MAX_PASSWORD_LENGTH), "a".repeat(MAX_PASSWORD_LENGTH), null],
    ["a".repeat(MAX_PASSWORD_LENGTH + 1), "a".repeat(MAX_PASSWORD_LENGTH + 1), "too_long"],
  ])("(%j, %j) -> %s", (password, repeat, expected) => {
    expect(passwordProblem(password, repeat)).toBe(expected);
  });

  it("matches the backend minimum", () => {
    expect(MIN_PASSWORD_LENGTH).toBe(8);
  });
});
