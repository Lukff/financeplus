import { describe, expect, it } from "vitest";
import { errorMessage, payloadOf } from "./errors";

describe("errorMessage", () => {
  it("translates a payload with parameters", () => {
    const msg = errorMessage({ code: "schema_too_new", params: { found: 3, supported: 1 } });
    expect(msg).toContain("formato 3");
    expect(msg).toContain("até o 1");
  });

  it("reads the payload from a Wails RuntimeError cause", () => {
    const error = Object.assign(new Error("call failed"), { cause: { code: "not_a_ledger" } });
    expect(payloadOf(error)).toEqual({ code: "not_a_ledger" });
    expect(errorMessage(error)).toBe("Este arquivo não é um livro do FinancePlus.");
  });

  it("formats money parameters in BRL", () => {
    const msg = errorMessage({ code: "unbalanced_transaction", params: { sum: -5000 } });
    expect(msg).toContain("R$ 50,00");
  });

  it("translates the split editing errors", () => {
    for (const code of ["transaction_not_posted", "duplicate_split", "zero_amount_split", "split_tags_not_allowed", "reconciled_split"]) {
      expect(errorMessage({ code })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
  });

  it("translates the payee errors", () => {
    for (const code of ["payee_not_found", "payee_name_empty", "payee_name_too_long", "payee_name_taken", "payee_in_use", "payee_merge_same"]) {
      expect(errorMessage({ code, params: { max: 120, uses: 3 } })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
    expect(errorMessage({ code: "payee_in_use", params: { uses: 3 } })).toContain("3 lançamentos");
  });

  it("translates the batch errors and says how many rows are affected", () => {
    const codes = ["batch_empty", "batch_too_large", "batch_no_changes", "batch_tag_conflict", "description_empty", "batch_not_found", "batch_not_posted", "batch_not_simple", "batch_counterpart_type", "batch_tags_not_applicable", "batch_tag_exclusive", "batch_reconciled"];
    for (const code of codes) {
      expect(errorMessage({ code, params: { max: 50000, count: 7 } })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
    expect(errorMessage({ code: "batch_tags_not_applicable", params: { count: 7 } })).toContain("7");
  });

  it("falls back for unknown codes and non-payload errors", () => {
    const fallback = errorMessage({ code: "never_heard_of_it" });
    expect(fallback).toBe(errorMessage(new Error("boom")));
    expect(fallback).toContain("continuam salvos");
  });
});

describe("reconcile errors", () => {
  it("translates them and shows the difference in BRL", () => {
    for (const code of ["reconcile_difference", "reconcile_account_type", "reconcile_invalid_split", "invalid_reconcile_state"]) {
      expect(errorMessage({ code, params: { difference: -1250 } })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
    expect(errorMessage({ code: "reconcile_difference", params: { difference: -1250 } })).toMatch(/R\$\s12,50/);
  });
});
