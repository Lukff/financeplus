import { describe, expect, it } from "vitest";
import { adjustDate, isBusinessDay } from "./businessday";

describe("adjustDate", () => {
  // 2026-04-03 is a Friday, 04-04 a Saturday, 04-05 a Sunday, 04-06 a Monday.
  it.each([
    ["2026-04-03", "next", "2026-04-03"],
    ["2026-04-03", "previous", "2026-04-03"],
    ["2026-04-04", "next", "2026-04-06"],
    ["2026-04-05", "next", "2026-04-06"],
    ["2026-04-04", "previous", "2026-04-03"],
    ["2026-04-05", "previous", "2026-04-03"],
    ["2026-04-05", "none", "2026-04-05"],
    ["2026-05-01", "next", "2026-05-01"], // a national holiday on a Friday: holidays do not count
    ["2026-11-01", "previous", "2026-10-30"],
    ["2026-02-28", "next", "2026-03-02"],
  ] as const)("%s %s lands on %s", (nominal, mode, want) => {
    expect(adjustDate(nominal, mode)).toBe(want);
  });

  it("knows the weekend", () => {
    expect(isBusinessDay("2026-04-04")).toBe(false);
    expect(isBusinessDay("2026-04-06")).toBe(true);
  });
});
