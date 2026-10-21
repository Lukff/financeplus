import { describe, expect, it } from "vitest";
import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH, passwordProblem } from "./ledgerPassword";

describe("passwordProblem", () => {
  it.each([
    ["", "", "too_short"],
    ["12345", "12345", "too_short"],
    ["ãéíõü", "ãéíõü", "too_short"],
    ["123456", "123456", null],
    ["123456", "123457", "mismatch"],
    ["123456", "", "mismatch"],
    ["😀😀😀😀😀😀", "😀😀😀😀😀😀", null],
    ["a".repeat(MAX_PASSWORD_LENGTH), "a".repeat(MAX_PASSWORD_LENGTH), null],
    ["a".repeat(MAX_PASSWORD_LENGTH + 1), "a".repeat(MAX_PASSWORD_LENGTH + 1), "too_long"],
  ])("(%j, %j) -> %s", (password, repeat, expected) => {
    expect(passwordProblem(password, repeat)).toBe(expected);
  });

  it("matches the backend minimum", () => {
    expect(MIN_PASSWORD_LENGTH).toBe(6);
  });
});
