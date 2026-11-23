import { describe, expect, it } from "vitest";
import { batchInput, emptyBatchForm, hasBatchChanges, offendersOf } from "./batch";

describe("hasBatchChanges", () => {
  it("is false for an untouched form and a whitespace description", () => {
    expect(hasBatchChanges(emptyBatchForm())).toBe(false);
    expect(hasBatchChanges({ ...emptyBatchForm(), description: "   " })).toBe(false);
  });
  it.each([
    { addTagIds: [1] },
    { removeTagIds: [1] },
    { counterpartId: 9 },
    { date: "2026-10-01" },
    { description: "x" },
    { payee: { id: 0, name: "Padaria" } },
    { clearPayee: true },
  ])("is true when %o is set", (over) => {
    expect(hasBatchChanges({ ...emptyBatchForm(), ...over })).toBe(true);
  });
});

describe("batchInput", () => {
  it("sends nothing for an untouched form", () => {
    expect(batchInput(emptyBatchForm(), 7)).toEqual({
      addTagIds: [],
      removeTagIds: [],
      counterpart: null,
      date: "",
      description: "",
      payeeId: null,
      payeeName: "",
      confirmReconciled: false,
    });
  });
  it("sets tags, counterpart (relative to the register), trimmed text and an existing payee", () => {
    const input = batchInput(
      {
        ...emptyBatchForm(),
        counterpartId: 12,
        date: "2026-10-02",
        description: "  Feira ",
        payee: { id: 4, name: "X" },
        addTagIds: [8],
      },
      7,
      true,
    );
    expect(input.counterpart).toEqual({ registerAccountId: 7, accountId: 12 });
    expect(input.description).toBe("Feira");
    expect(input).toMatchObject({ payeeId: 4, payeeName: "", addTagIds: [8], confirmReconciled: true });
  });
  it("creates a payee by name and clears with id 0; clearing wins", () => {
    expect(batchInput({ ...emptyBatchForm(), payee: { id: 0, name: "  Casa  da Maria " } }, 1)).toMatchObject({
      payeeId: null,
      payeeName: "Casa da Maria",
    });
    expect(batchInput({ ...emptyBatchForm(), clearPayee: true, payee: { id: 4, name: "X" } }, 1)).toMatchObject({
      payeeId: 0,
      payeeName: "",
    });
  });
});

describe("offendersOf", () => {
  it("reads the ids and the total count", () => {
    expect(offendersOf({ transaction_ids: [3, 4], count: 60 })).toEqual({ ids: [3, 4], count: 60 });
  });
  it("falls back to the number of ids and ignores other params", () => {
    expect(offendersOf({ transaction_ids: [3] })).toEqual({ ids: [3], count: 1 });
    expect(offendersOf({ transaction_id: 3 })).toBeNull();
    expect(offendersOf(undefined)).toBeNull();
    expect(offendersOf({ transaction_ids: [] })).toBeNull();
  });
});
