import { describe, expect, it } from "vitest";
import { defaultFilter, withCustomRange, withPeriod } from "./reportFilter";
import {
  applySet,
  defaultSet,
  matchesSet,
  periodWillNotBeSaved,
  toSetInput,
  urlHasFilters,
  type SavedReportSet,
} from "./reportSets";

const today = "2026-10-28";
const set = (over: Partial<SavedReportSet> = {}): SavedReportSet => ({
  id: 1,
  tab: "gastos",
  name: "Mercado",
  period: "3-meses",
  tagIds: [2, 3],
  accountIds: [10],
  isDefault: false,
  ...over,
});

describe("toSetInput", () => {
  it("sends the period, tags and accounts, and drops tags on a tab without them", () => {
    const filter = { ...defaultFilter(today), tagIds: [2], accountIds: [10, 11], includeUntagged: true };
    expect(toSetInput(filter)).toEqual({ period: "12-meses", tagIds: [2], accountIds: [10, 11] });
    expect(toSetInput(filter, { tags: false })).toEqual({ period: "12-meses", tagIds: [], accountIds: [10, 11] });
  });

  it("sends a custom range as such, and says the period will not be saved", () => {
    const custom = withCustomRange(defaultFilter(today), "2026-01-01", "2026-02-01")!;
    expect(toSetInput(custom).period).toBe("personalizado");
    expect(periodWillNotBeSaved(custom)).toBe(true);
    expect(periodWillNotBeSaved(defaultFilter(today))).toBe(false);
  });
});

describe("applySet", () => {
  it("puts the set on the bar: period shortcut, tags, accounts, no 'Sem tags'", () => {
    const filter = { ...defaultFilter(today), tagIds: [9], includeUntagged: true };
    const next = applySet(filter, set(), today);
    expect(next).toEqual({
      ...withPeriod(defaultFilter(today), "3-meses", today),
      tagIds: [2, 3],
      accountIds: [10],
      includeUntagged: false,
    });
  });

  it("leaves the period alone when the set stores none", () => {
    const custom = withCustomRange(defaultFilter(today), "2026-01-01", "2026-02-01")!;
    const next = applySet(custom, set({ period: "" }), today);
    expect(next.period).toBe("personalizado");
    expect(next.from).toBe("2026-01-01");
    expect(next.tagIds).toEqual([2, 3]);
  });

  it("copies the ids, so editing the bar never changes the saved set", () => {
    const s = set();
    const next = applySet(defaultFilter(today), s, today);
    next.tagIds.push(99);
    expect(s.tagIds).toEqual([2, 3]);
  });
});

describe("matchesSet", () => {
  it("is true right after applying and false once a filter is changed by hand", () => {
    const s = set();
    const applied = applySet(defaultFilter(today), s, today);
    expect(matchesSet(applied, s, today)).toBe(true);
    expect(matchesSet({ ...applied, tagIds: [3, 2] }, s, today)).toBe(true); // order does not matter
    expect(matchesSet({ ...applied, tagIds: [2] }, s, today)).toBe(false);
    expect(matchesSet({ ...applied, accountIds: [] }, s, today)).toBe(false);
    expect(matchesSet({ ...applied, includeUntagged: true }, s, today)).toBe(false);
    expect(matchesSet(withPeriod(applied, "este-mes", today), s, today)).toBe(false);
  });

  it("ignores the period for a set that stores none", () => {
    const s = set({ period: "" });
    const filter = { ...applySet(defaultFilter(today), s, today), period: "este-ano" as const };
    expect(matchesSet(filter, s, today)).toBe(true);
  });
});

describe("defaultSet and urlHasFilters", () => {
  it("finds the default of a tab", () => {
    expect(defaultSet([set({ id: 1 }), set({ id: 2, isDefault: true })])?.id).toBe(2);
    expect(defaultSet([set()])).toBeUndefined();
  });

  it("tells whether the address carries filters (the tab alone is not one)", () => {
    expect(urlHasFilters("/relatorios")).toBe(false);
    expect(urlHasFilters("/relatorios?aba=comparar")).toBe(false);
    for (const q of ["periodo=este-mes", "de=2026-01-01&ate=2026-02-01", "tags=1", "contas=2", "sem-tags=1"]) {
      expect(urlHasFilters(`/relatorios?aba=caixa&${q}`)).toBe(true);
    }
  });
});
