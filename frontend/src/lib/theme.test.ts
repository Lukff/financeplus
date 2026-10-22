import { describe, expect, it } from "vitest";
import { parsePreference, resolveTheme } from "./theme";

describe("parsePreference", () => {
  it("keeps the three known values", () => {
    expect(parsePreference("light")).toBe("light");
    expect(parsePreference("dark")).toBe("dark");
    expect(parsePreference("system")).toBe("system");
  });

  it("falls back to the system for anything else", () => {
    expect(parsePreference(null)).toBe("system");
    expect(parsePreference("")).toBe("system");
    expect(parsePreference("sepia")).toBe("system");
  });
});

describe("resolveTheme", () => {
  it("lets an explicit choice win over the OS", () => {
    expect(resolveTheme("light", true)).toBe("light");
    expect(resolveTheme("dark", false)).toBe("dark");
  });

  it("follows the OS when set to system", () => {
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("system", false)).toBe("light");
  });
});
