import { describe, expect, it } from "vitest";
import { parseTextSize } from "./textSize";

describe("parseTextSize", () => {
  it("keeps a known size and falls back to medium", () => {
    expect(parseTextSize("large")).toBe("large");
    expect(parseTextSize("")).toBe("medium");
    expect(parseTextSize(null)).toBe("medium");
  });
});
