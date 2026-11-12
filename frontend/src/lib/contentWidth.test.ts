import { describe, expect, it } from "vitest";
import { parseContentWidth, toggleContentWidth } from "./contentWidth";

describe("parseContentWidth", () => {
  it.each([
    ["full", "full"],
    ["centered", "centered"],
    [null, "centered"],
    ["wide", "centered"],
    [undefined, "centered"],
  ])("%s -> %s", (input, expected) => {
    expect(parseContentWidth(input)).toBe(expected);
  });
});

describe("toggleContentWidth", () => {
  it("flips between the two", () => {
    expect(toggleContentWidth("centered")).toBe("full");
    expect(toggleContentWidth("full")).toBe("centered");
  });
});
