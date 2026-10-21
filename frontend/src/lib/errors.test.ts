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

  it("falls back for unknown codes and non-payload errors", () => {
    const fallback = errorMessage({ code: "never_heard_of_it" });
    expect(fallback).toBe(errorMessage(new Error("boom")));
    expect(fallback).toContain("continuam salvos");
  });
});
