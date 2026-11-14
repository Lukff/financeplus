import { describe, expect, it } from "vitest";
import { allEntriesLinkFromPath, allEntriesPath, singleAccount } from "./allEntries";

describe("all entries links", () => {
  it("round-trips every filter", () => {
    const link = { tagId: 4, payeeId: 2, accountId: 9, from: "2026-11-01", to: "2026-11-30" };
    expect(allEntriesPath(link)).toBe("/lancamentos?tag=4&favorecido=2&conta=9&de=2026-11-01&ate=2026-11-30");
    expect(allEntriesLinkFromPath(allEntriesPath(link))).toEqual(link);
  });

  it("carries the search text", () => {
    expect(allEntriesPath({ text: "45,90 pão" })).toBe("/lancamentos?texto=45%2C90+p%C3%A3o");
    expect(allEntriesLinkFromPath(allEntriesPath({ text: "45,90 pão" }))).toEqual({ text: "45,90 pão" });
    expect(allEntriesLinkFromPath("/lancamentos?texto=%20")).toEqual({});
  });

  it("prefers untagged over a tag and drops bad values", () => {
    expect(allEntriesPath({ untagged: true, tagId: 3 })).toBe("/lancamentos?sem-tags=1");
    expect(allEntriesLinkFromPath("/lancamentos?tag=x&de=2026-1-1&conta=0")).toEqual({});
    expect(allEntriesPath()).toBe("/lancamentos");
  });

  it("narrows to an account only when one is picked", () => {
    expect(singleAccount([])).toBeUndefined();
    expect(singleAccount([5])).toBe(5);
    expect(singleAccount([5, 6])).toBeUndefined();
  });
});
