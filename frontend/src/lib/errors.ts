import { m } from "$lib/paraglide/messages";
import { formatBRL } from "./format";

/** What a failed service call carries: a stable code and parameters (see services/errors.go). */
export interface ErrorPayload {
  code: string;
  params?: Record<string, unknown>;
}

type Translator = (params: Record<string, unknown>) => string;

// One entry per domain error code. Codes are stable; the text lives in messages/pt-BR.json.
const translators: Record<string, Translator> = {
  internal_error: () => m.error_internal_error(),
  schema_too_new: (p) => m.error_schema_too_new({ found: String(p.found), supported: String(p.supported) }),
  not_a_ledger: () => m.error_not_a_ledger(),
  ledger_file_exists: () => m.error_ledger_file_exists(),
  unbalanced_transaction: (p) => m.error_unbalanced_transaction({ amount: formatBRL(Math.abs(Number(p.sum))) }),
  too_few_splits: () => m.error_too_few_splits(),
  missing_amount: () => m.error_missing_amount(),
  amount_out_of_range: () => m.error_amount_out_of_range(),
  invalid_date: () => m.error_invalid_date(),
  invalid_time: () => m.error_invalid_time(),
  invalid_status: () => m.error_invalid_status(),
  account_not_found: () => m.error_account_not_found(),
  placeholder_account: () => m.error_placeholder_account(),
  ledger_not_found: () => m.error_ledger_not_found(),
  ledger_name_empty: () => m.error_ledger_name_empty(),
  ledger_name_taken: () => m.error_ledger_name_taken(),
  ledger_name_too_long: (p) => m.error_ledger_name_too_long({ max: String(p.max) }),
  confirmation_mismatch: () => m.error_confirmation_mismatch(),
  ledger_in_use: () => m.error_ledger_in_use(),
  no_ledger_open: () => m.error_no_ledger_open(),
  ledger_password_invalid: () => m.error_ledger_password_invalid(),
  ledger_password_too_short: (p) => m.error_ledger_password_too_short({ min: String(p.min) }),
  ledger_password_too_long: (p) => m.error_ledger_password_too_long({ max: String(p.max) }),
  ledger_password_already_set: () => m.error_ledger_password_already_set(),
  ledger_password_not_set: () => m.error_ledger_password_not_set(),
  account_name_empty: () => m.error_account_name_empty(),
  account_name_too_long: (p) => m.error_account_name_too_long({ max: String(p.max) }),
  account_name_taken: () => m.error_account_name_taken(),
  root_account_fixed: () => m.error_root_account_fixed(),
  account_type_mismatch: () => m.error_account_type_mismatch(),
  account_cycle: () => m.error_account_cycle(),
  account_has_splits: () => m.error_account_has_splits(),
  account_has_children: () => m.error_account_has_children(),
  account_balance_not_zero: () => m.error_account_balance_not_zero(),
  account_has_open_children: () => m.error_account_has_open_children(),
  opening_balance_not_allowed: () => m.error_opening_balance_not_allowed(),
  unknown_account_kind: () => m.error_unknown_account_kind(),
  unknown_entry_kind: () => m.error_unknown_entry_kind(),
  amount_not_positive: () => m.error_amount_not_positive(),
  entry_account_type: () => m.error_entry_account_type(),
  entry_same_account: () => m.error_entry_same_account(),
  account_closed: () => m.error_account_closed(),
  transaction_not_found: () => m.error_transaction_not_found(),
  transaction_not_simple: () => m.error_transaction_not_simple(),
  invalid_register_page: () => m.error_invalid_register_page(),
  tag_group_not_found: () => m.error_tag_group_not_found(),
  tag_group_name_empty: () => m.error_tag_group_name_empty(),
  tag_group_name_taken: () => m.error_tag_group_name_taken(),
  tag_group_is_category: () => m.error_tag_group_is_category(),
  tag_group_conflicts: (p) => m.error_tag_group_conflicts({ splits: String(p.splits) }),
  tag_group_not_empty: () => m.error_tag_group_not_empty(),
  tag_not_found: () => m.error_tag_not_found(),
  tag_name_empty: () => m.error_tag_name_empty(),
  tag_name_taken: () => m.error_tag_name_taken(),
  tag_wrong_group: () => m.error_tag_wrong_group(),
  tag_cycle: () => m.error_tag_cycle(),
  tag_in_use: (p) => m.error_tag_in_use({ splits: String(p.splits) }),
  tag_has_children: () => m.error_tag_has_children(),
  tag_invalid_color_slot: () => m.error_tag_invalid_color_slot(),
  tag_color_on_child: () => m.error_tag_color_on_child(),
  tag_exclusive_violation: () => m.error_tag_exclusive_violation(),
  tag_not_category: () => m.error_tag_not_category(),
  tag_is_category: () => m.error_tag_is_category(),
  entry_tags_not_allowed: () => m.error_entry_tags_not_allowed(),
  split_not_found: () => m.error_split_not_found(),
  transaction_not_posted: () => m.error_transaction_not_posted(),
  duplicate_split: () => m.error_duplicate_split(),
  zero_amount_split: () => m.error_zero_amount_split(),
  split_tags_not_allowed: () => m.error_split_tags_not_allowed(),
  reconciled_split: () => m.error_reconciled_split(),
  payee_not_found: () => m.error_payee_not_found(),
  payee_name_empty: () => m.error_payee_name_empty(),
  payee_name_too_long: (p) => m.error_payee_name_too_long({ max: String(p.max) }),
  payee_name_taken: () => m.error_payee_name_taken(),
  payee_in_use: (p) => m.error_payee_in_use({ uses: String(p.uses) }),
  payee_merge_same: () => m.error_payee_merge_same(),
  batch_empty: () => m.error_batch_empty(),
  batch_too_large: (p) => m.error_batch_too_large({ max: String(p.max) }),
  batch_no_changes: () => m.error_batch_no_changes(),
  batch_tag_conflict: () => m.error_batch_tag_conflict(),
  description_empty: () => m.error_description_empty(),
  batch_not_found: (p) => m.error_batch_not_found({ count: String(p.count) }),
  batch_not_posted: (p) => m.error_batch_not_posted({ count: String(p.count) }),
  batch_not_simple: (p) => m.error_batch_not_simple({ count: String(p.count) }),
  batch_counterpart_type: (p) => m.error_batch_counterpart_type({ count: String(p.count) }),
  batch_tags_not_applicable: (p) => m.error_batch_tags_not_applicable({ count: String(p.count) }),
  batch_tag_exclusive: (p) => m.error_batch_tag_exclusive({ count: String(p.count) }),
  batch_reconciled: (p) => m.error_batch_reconciled({ count: String(p.count) }),
  reconcile_difference: (p) => m.error_reconcile_difference({ amount: formatBRL(Math.abs(Number(p.difference))) }),
  reconcile_account_type: () => m.error_reconcile_account_type(),
  reconcile_invalid_split: () => m.error_reconcile_invalid_split(),
  invalid_reconcile_state: () => m.error_invalid_reconcile_state(),
};

function isPayload(value: unknown): value is ErrorPayload {
  return typeof value === "object" && value !== null && typeof (value as ErrorPayload).code === "string";
}

/**
 * The payload of a rejected service call. Wails puts what the Go marshaler returned in `cause`
 * (a RuntimeError); a payload passed directly is accepted too.
 */
export function payloadOf(error: unknown): ErrorPayload | undefined {
  if (isPayload(error)) return error;
  const cause = (error as { cause?: unknown } | null)?.cause;
  return isPayload(cause) ? cause : undefined;
}

/** The PT-BR message for any error a service call can reject with. */
export function errorMessage(error: unknown): string {
  const payload = payloadOf(error);
  if (!payload) return m.error_unknown();
  return translators[payload.code]?.(payload.params ?? {}) ?? m.error_unknown();
}
