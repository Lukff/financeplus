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
    expect(errorMessage(error)).toBe("Este arquivo não é um perfil do FinancePlus.");
  });

  it("formats money parameters in BRL", () => {
    const msg = errorMessage({ code: "unbalanced_transaction", params: { sum: -5000 } });
    expect(msg).toContain("R$ 50,00");
  });

  it("translates the opening balance refusals", () => {
    expect(
      errorMessage({ code: "opening_balance_reconciled", params: { account_id: 1, transaction_id: 2 } }),
    ).toContain("conciliado");
    for (const code of [
      "opening_balance_not_allowed",
      "account_closed",
      "placeholder_account",
      "root_account_fixed",
      "amount_out_of_range",
    ]) {
      expect(errorMessage({ code })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
  });

  it("translates the split editing errors", () => {
    for (const code of [
      "transaction_not_posted",
      "duplicate_split",
      "zero_amount_split",
      "split_tags_not_allowed",
      "reconciled_split",
    ]) {
      expect(errorMessage({ code })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
  });

  it("translates the tag errors, including the one-tag-per-tree rule", () => {
    const codes = [
      "tag_not_found",
      "tag_name_empty",
      "tag_name_taken",
      "tag_cycle",
      "tag_in_use",
      "tag_has_children",
      "tag_invalid_color_slot",
      "tag_color_on_child",
      "tag_same_tree",
      "tag_move_conflicts",
      "review_no_tags",
      "entry_tags_not_allowed",
    ];
    for (const code of codes) {
      expect(errorMessage({ code, params: { splits: 3 } })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
    expect(errorMessage({ code: "tag_same_tree", params: { tag_id: 2, other_tag_id: 1, root_tag_id: 1 } })).toContain(
      "árvore",
    );
    expect(errorMessage({ code: "tag_move_conflicts", params: { splits: 3 } })).toContain("3");
    for (const gone of ["tag_group_not_found", "tag_exclusive_violation", "tag_not_category"]) {
      expect(errorMessage({ code: gone })).toBe(errorMessage({ code: "never_heard_of_it" }));
    }
  });

  it("translates the payee errors", () => {
    for (const code of [
      "payee_not_found",
      "payee_name_empty",
      "payee_name_too_long",
      "payee_name_taken",
      "payee_in_use",
      "payee_merge_same",
      "payee_alias_not_found",
      "payee_alias_pattern_empty",
      "payee_alias_pattern_too_long",
      "payee_alias_match_invalid",
      "payee_alias_exists",
    ]) {
      expect(errorMessage({ code, params: { max: 120, uses: 3 } })).not.toBe(
        errorMessage({ code: "never_heard_of_it" }),
      );
    }
    expect(errorMessage({ code: "payee_in_use", params: { uses: 3 } })).toContain("3 lançamentos");
  });

  it("translates the batch errors and says how many rows are affected", () => {
    const codes = [
      "batch_empty",
      "batch_too_large",
      "batch_no_changes",
      "batch_tag_conflict",
      "description_empty",
      "batch_not_found",
      "batch_not_posted",
      "batch_not_simple",
      "batch_counterpart_type",
      "batch_tags_not_applicable",
      "batch_tag_same_tree",
      "batch_reconciled",
    ];
    for (const code of codes) {
      expect(errorMessage({ code, params: { max: 50000, count: 7 } })).not.toBe(
        errorMessage({ code: "never_heard_of_it" }),
      );
    }
    expect(errorMessage({ code: "batch_tags_not_applicable", params: { count: 7 } })).toContain("7");
  });

  it("translates the rule errors", () => {
    const codes = [
      "rule_not_found",
      "rule_name_empty",
      "rule_name_too_long",
      "rule_no_conditions",
      "rule_no_actions",
      "rule_description_op_invalid",
      "rule_description_empty",
      "rule_description_too_long",
      "rule_amount_range_invalid",
      "rule_direction_invalid",
      "rule_account_invalid",
      "rule_tag_invalid",
      "rule_tag_same_tree",
      "rule_payee_invalid",
      "rule_continue_not_allowed",
      "rule_move_invalid",
    ];
    for (const code of codes) {
      expect(errorMessage({ code, params: { max: 80 } })).not.toBe(errorMessage({ code: "never_heard_of_it" }));
    }
    expect(errorMessage({ code: "rule_name_too_long", params: { max: 80 } })).toContain("80");
  });

  it("falls back for unknown codes and non-payload errors", () => {
    const fallback = errorMessage({ code: "never_heard_of_it" });
    expect(fallback).toBe(errorMessage(new Error("boom")));
    expect(fallback).toContain("continuam salvos");
  });
});

describe("reconcile errors", () => {
  it("translates them and shows the difference in BRL", () => {
    for (const code of [
      "reconcile_difference",
      "reconcile_account_type",
      "reconcile_invalid_split",
      "invalid_reconcile_state",
    ]) {
      expect(errorMessage({ code, params: { difference: -1250 } })).not.toBe(
        errorMessage({ code: "never_heard_of_it" }),
      );
    }
    expect(errorMessage({ code: "reconcile_difference", params: { difference: -1250 } })).toMatch(/R\$\s12,50/);
  });
});

describe("import errors", () => {
  const fallback = errorMessage({ code: "never_heard_of_it" });

  it("translates every import and file code", () => {
    const codes = [
      "import_unknown_format",
      "import_account_not_found",
      "import_account_not_real",
      "import_account_placeholder",
      "import_account_closed",
      "import_account_kind_mismatch",
      "import_unsupported_currency",
      "import_no_lines",
      "import_invalid_line",
      "import_invalid_decision",
      "import_plan_stale",
      "import_transfer_not_eligible",
      "importer_unknown",
      "ofx_not_ofx",
      "ofx_unsupported_encoding",
      "ofx_no_statement",
      "ofx_multiple_statements",
      "ofx_invalid_date",
      "ofx_invalid_amount",
      "mercadopago_invalid_header",
      "mercadopago_invalid_line",
      "mercadopago_invalid_date",
      "mercadopago_invalid_amount",
      "mercadopago_integrity",
      "file_too_large",
      "file_unreadable",
      "import_batch_not_found",
      "import_batch_already_undone",
      "import_undo_reconciled",
      "import_undo_linked_later",
      "import_undo_needs_confirmation",
      "import_undo_integrity",
      "import_counterpart_same_account",
      "import_counterpart_not_found",
      "import_counterpart_not_real",
      "import_counterpart_placeholder",
      "import_counterpart_closed",
      "import_counterpart_with_payee_or_tags",
    ];
    for (const code of codes) {
      const params = {
        currency: "USD",
        expected: "BRL",
        line: 4,
        field: "amount",
        tag: "TRNAMT",
        value: "x",
        encoding: "UTF-16",
        max: 20 << 20,
      };
      expect(errorMessage({ code, params })).not.toBe(fallback);
    }
  });

  it("names the line and the check of a Mercado Pago integrity failure", () => {
    const chain = errorMessage({
      code: "mercadopago_integrity",
      params: { check: "balance_chain", line: 9, expected: 150045, found: 150046 },
    });
    expect(chain).toContain("linha 9");
    expect(chain).toMatch(/1\.500,45/);
    const total = errorMessage({
      code: "mercadopago_integrity",
      params: { check: "initial_final", line: 2, expected: 100, found: 200 },
    });
    expect(total).toContain("saldo final");
    const sums = errorMessage({
      code: "mercadopago_integrity",
      params: { check: "credits_debits", line: 2, expected: 100, found: 200 },
    });
    expect(sums).toContain("entradas");
  });

  it("translates the Mercado Pago card invoice codes with their parameters", () => {
    for (const reason of ["not_pdf", "encrypted", "corrupt"]) {
      expect(errorMessage({ code: "mercadopago_card_unreadable", params: { reason } })).not.toBe(fallback);
    }
    expect(errorMessage({ code: "mercadopago_card_unreadable", params: { reason: "encrypted" } })).toContain("senha");
    expect(errorMessage({ code: "mercadopago_card_no_text" })).toContain("texto");
    for (const missing of ["markers", "closing_date", "total"]) {
      expect(errorMessage({ code: "mercadopago_card_layout", params: { missing } })).not.toBe(fallback);
    }
    expect(errorMessage({ code: "mercadopago_card_layout", params: { missing: "total" } })).toContain(
      "total da fatura",
    );
    const row = errorMessage({ code: "mercadopago_card_invalid_date", params: { page: 2, row: 5, value: "31/02" } });
    expect(row).toContain("linha 5");
    expect(row).toContain("página 2");
    expect(row).toContain("31/02");
    expect(
      errorMessage({ code: "mercadopago_card_invalid_date", params: { field: "due_date", value: "99/99/2026" } }),
    ).toContain("99/99/2026");
    expect(
      errorMessage({ code: "mercadopago_card_invalid_amount", params: { page: 1, row: 3, value: "12,x" } }),
    ).toContain("12,x");
  });

  it("names the check and the amounts of a Mercado Pago card invoice integrity failure", () => {
    const card = errorMessage({
      code: "mercadopago_card_integrity",
      params: { check: "card_total", card: "4821", expected: 52050, found: 52060 },
    });
    expect(card).toContain("final 4821");
    expect(card).toMatch(/520,50/);
    expect(card).toMatch(/520,60/);
    expect(
      errorMessage({ code: "mercadopago_card_integrity", params: { check: "credits", expected: 73400, found: 73500 } }),
    ).toContain("créditos");
    expect(
      errorMessage({
        code: "mercadopago_card_integrity",
        params: { check: "debits", expected: 190685, found: 190000 },
      }),
    ).toContain("compras");
    const summary = errorMessage({
      code: "mercadopago_card_integrity",
      params: { check: "summary", expected: 182760, found: 182750 },
    });
    expect(summary).toContain("resumo da fatura");
    expect(summary).toMatch(/1\.827,60/);
  });

  it("names the line of a refused transfer between the user's accounts", () => {
    expect(errorMessage({ code: "import_counterpart_closed", params: { line: 7, account_id: 3 } })).toContain("7");
  });

  it("shows the offending tag, line and value of a parse error", () => {
    const msg = errorMessage({ code: "ofx_invalid_amount", params: { tag: "TRNAMT", line: 17, value: "12,x" } });
    expect(msg).toContain("TRNAMT");
    expect(msg).toContain("17");
    expect(msg).toContain("12,x");
  });

  it("names the field of an invalid line and the size limit", () => {
    expect(errorMessage({ code: "import_invalid_line", params: { line: 3, field: "date" } })).toContain("data");
    expect(errorMessage({ code: "file_too_large", params: { size: 30 << 20, max: 20 << 20 } })).toContain("20 MB");
  });

  it("counts the reconciled entries that block an undo", () => {
    expect(errorMessage({ code: "import_undo_reconciled", params: { count: 3 } })).toContain("3");
  });

  it("translates sync and local replace failures distinctly", () => {
    const remote = errorMessage({ code: "sync_replace_failed" });
    const local = errorMessage({ code: "ledger_replace_failed" });
    expect(remote).not.toBe(fallback);
    expect(local).not.toBe(fallback);
    expect(local).not.toBe(remote);
  });
});
