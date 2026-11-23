import { describe, expect, it } from "vitest";
import type { ReviewEntry } from "$bindings";
import {
  assignmentsFor,
  emptyFilters,
  filtersFromPath,
  isFiltered,
  queryFor,
  reviewPath,
  selectedTotal,
} from "./review";

const entry = (id: number, amount: number, tagId = 0) =>
  ({ transactionId: id, amount, suggestion: tagId ? { tag: { id: tagId } } : null }) as unknown as ReviewEntry;

describe("review path", () => {
  it("round-trips the filters", () => {
    const f = { accountId: 3, batchId: 2, from: "2026-10-01", to: "2026-10-31" };
    expect(reviewPath(f)).toBe("/importar?aba=revisar&conta=3&importacao=2&de=2026-10-01&ate=2026-10-31");
    expect(filtersFromPath(reviewPath(f))).toEqual(f);
  });

  it("is only the tab without filters", () => {
    expect(reviewPath()).toBe("/importar?aba=revisar");
    expect(filtersFromPath("/importar?aba=revisar")).toEqual(emptyFilters);
  });

  it("ignores malformed values", () => {
    expect(filtersFromPath("/importar?aba=revisar&conta=abc&importacao=-1&de=ontem&ate=2026-13")).toEqual({
      accountId: 0,
      batchId: 0,
      from: "",
      to: "",
    });
  });
});

describe("review filters", () => {
  it("says whether anything narrows the list", () => {
    expect(isFiltered(emptyFilters)).toBe(false);
    expect(isFiltered({ ...emptyFilters, batchId: 4 })).toBe(true);
    expect(isFiltered({ ...emptyFilters, to: "2026-10-31" })).toBe(true);
  });

  it("builds the request with null for unset ids", () => {
    expect(queryFor(emptyFilters, 100, 0)).toEqual({
      accountId: null,
      importBatchId: null,
      dateFrom: "",
      dateTo: "",
      limit: 100,
      offset: 0,
    });
    expect(queryFor({ accountId: 3, batchId: 2, from: "a", to: "b" }, 50, 100)).toEqual({
      accountId: 3,
      importBatchId: 2,
      dateFrom: "a",
      dateTo: "b",
      limit: 50,
      offset: 100,
    });
  });
});

describe("review selection", () => {
  const entries = [entry(1, -1000, 7), entry(2, 500), entry(3, -250, 8)];

  it("takes only the selected rows that have a suggestion", () => {
    expect(assignmentsFor(entries, new Set([1, 2, 3]))).toEqual([
      { transactionId: 1, tagIds: [7] },
      { transactionId: 3, tagIds: [8] },
    ]);
    expect(assignmentsFor(entries, new Set([2]))).toEqual([]);
  });

  it("sums the selected amounts", () => {
    expect(selectedTotal(entries, new Set([1, 2]))).toBe(-500);
    expect(selectedTotal(entries, new Set())).toBe(0);
  });
});
