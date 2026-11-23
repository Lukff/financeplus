import { describe, expect, it } from "vitest";
import {
  cleanPayeeName,
  exactPayee,
  filterPayees,
  foldName,
  matchesPayee,
  offersCreate,
  payeeFields,
  selectionFromDetail,
  selectionFromLine,
} from "./payees";

const list = [
  { id: 1, name: "Açaí da Praça" },
  { id: 2, name: "Pão Quente" },
  { id: 3, name: "ALMOÇO Express" },
];

describe("name matching", () => {
  it("folds case, accents and whitespace", () => {
    expect(foldName("  ALMOÇO   de  Domingo ")).toBe("almoco de domingo");
    expect(matchesPayee("ALMOÇO Express", "almoco")).toBe(true);
    expect(matchesPayee("almoço", "ÇO")).toBe(true);
    expect(matchesPayee("almoço", "jantar")).toBe(false);
  });

  it("filters keeping the order and returns everything for an empty query", () => {
    expect(filterPayees(list, "ACAI").map((p) => p.id)).toEqual([1]);
    expect(filterPayees(list, "a").map((p) => p.id)).toEqual([1, 2, 3]);
    expect(filterPayees(list, "").length).toBe(3);
    expect(filterPayees(list, "zzz")).toEqual([]);
  });

  it("finds an exact payee ignoring case and accents", () => {
    expect(exactPayee(list, "pao quente")?.id).toBe(2);
    expect(exactPayee(list, "pão")).toBeUndefined();
    expect(exactPayee(list, "  ")).toBeUndefined();
  });

  it("offers to create only for new, non-empty text", () => {
    expect(offersCreate(list, "Padaria Nova")).toBe(true);
    expect(offersCreate(list, "pao quente")).toBe(false);
    expect(offersCreate(list, "   ")).toBe(false);
  });
});

describe("service fields", () => {
  it("sends an existing payee by id", () => {
    expect(payeeFields({ id: 7, name: "Mercado" }, false)).toEqual({ payeeId: 7, payeeName: "" });
    expect(payeeFields({ id: 7, name: "Mercado" }, true)).toEqual({ payeeId: 7, payeeName: "" });
  });

  it("sends a new payee by cleaned name", () => {
    expect(payeeFields({ id: 0, name: "  Padaria   Nova " }, false)).toEqual({
      payeeId: null,
      payeeName: "Padaria Nova",
    });
    expect(cleanPayeeName(" a   b ")).toBe("a b");
  });

  it("clears on edit and omits on create when nothing is selected", () => {
    expect(payeeFields(null, true)).toEqual({ payeeId: 0, payeeName: "" });
    expect(payeeFields(null, false)).toEqual({ payeeId: null, payeeName: "" });
  });

  it("reads selections back from details and register lines", () => {
    expect(selectionFromDetail({ payeeId: 4, payeeName: "Feira" })).toEqual({ id: 4, name: "Feira" });
    expect(selectionFromDetail({ payeeId: 0, payeeName: "" })).toBeNull();
    expect(selectionFromLine({ payee: { id: 2, name: "X" } })).toEqual({ id: 2, name: "X" });
    expect(selectionFromLine({ payee: null })).toBeNull();
    expect(selectionFromLine({})).toBeNull();
  });
});
