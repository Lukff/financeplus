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
  update_unavailable: () => m.error_update_unavailable(),
  pre_release_ledger: () => m.error_pre_release_ledger(),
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
  ledger_look_invalid: () => m.error_ledger_look_invalid(),
  ledger_name_too_long: (p) => m.error_ledger_name_too_long({ max: String(p.max) }),
  confirmation_mismatch: () => m.error_confirmation_mismatch(),
  ledger_in_use: () => m.error_ledger_in_use(),
  no_ledger_open: () => m.error_no_ledger_open(),
  ledger_password_invalid: () => m.error_ledger_password_invalid(),
  ledger_password_too_short: (p) => m.error_ledger_password_too_short({ min: String(p.min) }),
  ledger_password_too_long: (p) => m.error_ledger_password_too_long({ max: String(p.max) }),
  ledger_password_already_set: () => m.error_ledger_password_already_set(),
  ledger_password_not_set: () => m.error_ledger_password_not_set(),
  ledger_password_lost: () => m.error_ledger_password_lost(),
  ledger_password_synced: () => m.error_ledger_password_synced(),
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
  opening_balance_reconciled: () => m.error_opening_balance_reconciled(),
  unknown_account_kind: () => m.error_unknown_account_kind(),
  card_settings_invalid: () => m.error_card_settings_invalid(),
  card_cycle_missing: () => m.error_card_cycle_missing(),
  card_not_a_card: () => m.error_card_not_a_card(),
  statement_not_found: () => m.error_statement_not_found(),
  import_forecast_not_a_match: () => m.error_import_forecast_not_a_match(),
  import_plan_not_offered: () => m.error_import_plan_not_offered(),
  import_discount_not_a_match: () => m.error_import_discount_not_a_match(),
  import_forecast_mismatch: () => m.error_import_forecast_mismatch(),
  suggestion_not_dismissed: () => m.error_suggestion_not_dismissed(),
  schedule_not_found: () => m.error_schedule_not_found(),
  schedule_name_invalid: (p) => m.error_schedule_name_invalid({ max: String(p.max) }),
  schedule_amount_invalid: () => m.error_schedule_amount_invalid(),
  forecast_not_found: () => m.error_forecast_not_found(),
  rule_invalid: () => m.error_rule_invalid(),
  rule_unsupported_combination: () => m.error_rule_unsupported_combination(),
  installment_count_invalid: (p) => m.error_installment_count_invalid({ min: String(p.min), max: String(p.max) }),
  installment_amount_invalid: () => m.error_installment_amount_invalid(),
  installment_plan_not_found: () => m.error_installment_plan_not_found(),
  installment_plan_has_posted: () => m.error_installment_plan_has_posted(),
  installment_plan_invalid_selection: () => m.error_installment_plan_invalid_selection(),
  installment_discount_invalid: () => m.error_installment_discount_invalid(),
  statement_payment_account_invalid: () => m.error_statement_payment_account_invalid(),
  statement_payment_not_a_payment: () => m.error_statement_payment_not_a_payment(),
  statement_payment_linked_already: () => m.error_statement_payment_linked_already(),
  statement_payment_not_linked: () => m.error_statement_payment_not_linked(),
  unknown_entry_kind: () => m.error_unknown_entry_kind(),
  amount_not_positive: () => m.error_amount_not_positive(),
  forecast_amount_state: () => m.error_forecast_amount_state(),
  entry_account_type: () => m.error_entry_account_type(),
  entry_same_account: () => m.error_entry_same_account(),
  account_closed: () => m.error_account_closed(),
  transaction_not_found: () => m.error_transaction_not_found(),
  transaction_not_simple: () => m.error_transaction_not_simple(),
  invalid_register_page: () => m.error_invalid_register_page(),
  tag_not_found: () => m.error_tag_not_found(),
  report_range_invalid: () => m.error_report_range_invalid(),
  report_filter_unknown_tag: () => m.error_report_filter_unknown_tag(),
  report_filter_unknown_account: () => m.error_report_filter_unknown_account(),
  report_kind_unknown: () => m.error_report_kind_unknown(),
  report_today_invalid: () => m.error_report_today_invalid(),
  report_compare_tags_count: (p) => m.reports_compare_error_count({ min: String(p.min), max: String(p.max) }),
  report_horizon_invalid: () => m.error_report_horizon_invalid(),
  tag_name_empty: () => m.error_tag_name_empty(),
  tag_name_taken: () => m.error_tag_name_taken(),
  tag_cycle: () => m.error_tag_cycle(),
  tag_in_use: (p) => m.error_tag_in_use({ splits: String(p.splits) }),
  tag_in_filter_set: (p) => m.error_tag_in_filter_set({ count: String(p.count) }),
  account_in_filter_set: (p) => m.error_account_in_filter_set({ count: String(p.count) }),
  tag_in_budget: (p) => m.error_tag_in_budget({ count: String(p.count) }),
  account_in_budget: (p) => m.error_account_in_budget({ count: String(p.count) }),
  budget_amount_invalid: () => m.error_budget_amount_invalid(),
  budget_tag_invalid: () => m.error_budget_tag_invalid(),
  budget_account_invalid: () => m.error_budget_account_invalid(),
  budget_duplicate: () => m.error_budget_duplicate(),
  budget_month_invalid: () => m.error_budget_month_invalid(),
  budget_not_found: () => m.error_budget_not_found(),
  budget_not_default: () => m.error_budget_not_default(),
  budget_exception_exists: () => m.error_budget_exception_exists(),
  budget_history_months_invalid: () => m.budget_progress_error_months(),
  preference_unknown: () => m.error_preference_save(),
  preference_invalid: () => m.error_preference_save(),
  home_layout_invalid: () => m.home_dash_error_layout_invalid(),
  home_hidden_trees_invalid: () => m.home_dash_error_layout_invalid(),
  filter_set_name_invalid: (p) => m.error_filter_set_name_invalid({ max: String(p.max) }),
  filter_set_name_duplicate: () => m.error_filter_set_name_duplicate(),
  filter_set_not_found: () => m.error_filter_set_not_found(),
  filter_set_empty: () => m.error_filter_set_empty(),
  filter_set_tab_unknown: () => m.error_filter_set_tab_unknown(),
  filter_set_period_unknown: () => m.error_filter_set_period_unknown(),
  tag_has_children: () => m.error_tag_has_children(),
  tag_invalid_color_slot: () => m.error_tag_invalid_color_slot(),
  tag_color_on_child: () => m.error_tag_color_on_child(),
  tag_same_tree: () => m.error_tag_same_tree(),
  tag_move_conflicts: (p) => m.error_tag_move_conflicts({ splits: String(p.splits) }),
  review_no_tags: () => m.error_review_no_tags(),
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
  payee_alias_not_found: () => m.error_payee_alias_not_found(),
  payee_alias_pattern_empty: () => m.error_payee_alias_pattern_empty(),
  payee_alias_pattern_too_long: (p) => m.error_payee_alias_pattern_too_long({ max: String(p.max) }),
  payee_alias_match_invalid: () => m.error_payee_alias_match_invalid(),
  payee_alias_exists: () => m.error_payee_alias_exists(),
  batch_empty: () => m.error_batch_empty(),
  batch_too_large: (p) => m.error_batch_too_large({ max: String(p.max) }),
  batch_no_changes: () => m.error_batch_no_changes(),
  batch_tag_conflict: () => m.error_batch_tag_conflict(),
  description_empty: () => m.error_description_empty(),
  batch_not_found: (p) => m.error_batch_not_found({ count: String(p.count) }),
  batch_not_posted: (p) => m.error_batch_not_posted({ count: String(p.count) }),
  batch_not_simple: (p) => m.error_batch_not_simple({ count: String(p.count) }),
  batch_counterpart_type: (p) => m.error_batch_counterpart_type({ count: String(p.count) }),
  batch_tag_same_tree: (p) => m.error_batch_tag_same_tree({ count: String(p.count) }),
  batch_tags_not_applicable: (p) => m.error_batch_tags_not_applicable({ count: String(p.count) }),
  batch_reconciled: (p) => m.error_batch_reconciled({ count: String(p.count) }),
  reconcile_difference: (p) => m.error_reconcile_difference({ amount: formatBRL(Math.abs(Number(p.difference))) }),
  reconcile_account_type: () => m.error_reconcile_account_type(),
  reconcile_invalid_split: () => m.error_reconcile_invalid_split(),
  invalid_reconcile_state: () => m.error_invalid_reconcile_state(),
  import_unknown_format: () => m.error_import_unknown_format(),
  csv_needs_mapping: () => m.error_csv_needs_mapping(),
  csv_invalid_settings: () => m.error_csv_invalid_settings(),
  csv_invalid_line: (p) => m.error_csv_invalid_line({ line: String(p.line) }),
  csv_invalid_date: (p) => m.error_csv_invalid_date({ line: String(p.line), value: String(p.value) }),
  csv_invalid_time: (p) => m.error_csv_invalid_time({ line: String(p.line), value: String(p.value) }),
  csv_invalid_amount: (p) => m.error_csv_invalid_amount({ line: String(p.line), value: String(p.value) }),
  csv_invalid_balance: (p) => m.error_csv_invalid_balance({ line: String(p.line), value: String(p.value) }),
  import_profile_not_found: () => m.error_import_profile_not_found(),
  import_profile_name_empty: () => m.error_import_profile_name_empty(),
  import_profile_name_taken: () => m.error_import_profile_name_taken(),
  import_account_not_found: () => m.error_import_account_not_found(),
  import_account_not_real: () => m.error_import_account_not_real(),
  import_account_placeholder: () => m.error_import_account_placeholder(),
  import_account_closed: () => m.error_import_account_closed(),
  import_account_kind_mismatch: () => m.error_import_account_kind_mismatch(),
  import_unsupported_currency: (p) =>
    m.error_import_unsupported_currency({ currency: String(p.currency), expected: String(p.expected) }),
  import_missing_main_amount: (p) => m.error_import_missing_main_amount({ line: String(p.line) }),
  import_missing_counterpart_amount: (p) => m.error_import_missing_counterpart_amount({ line: String(p.line) }),
  import_no_lines: () => m.error_import_no_lines(),
  import_invalid_line: (p) => m.error_import_invalid_line({ line: String(p.line), field: importField(p.field) }),
  import_invalid_decision: (p) => m.error_import_invalid_decision({ line: String(p.line) }),
  import_plan_stale: () => m.error_import_plan_stale(),
  import_transfer_not_eligible: () => m.error_import_transfer_not_eligible(),
  import_counterpart_same_account: (p) => m.error_import_counterpart_same_account({ line: String(p.line) }),
  import_counterpart_not_found: (p) => m.error_import_counterpart_not_found({ line: String(p.line) }),
  import_counterpart_not_real: (p) => m.error_import_counterpart_not_real({ line: String(p.line) }),
  import_counterpart_placeholder: (p) => m.error_import_counterpart_placeholder({ line: String(p.line) }),
  import_counterpart_with_payee_or_tags: (p) => m.error_import_counterpart_with_payee_or_tags({ line: String(p.line) }),
  import_counterpart_closed: (p) => m.error_import_counterpart_closed({ line: String(p.line) }),
  import_batch_not_found: () => m.error_import_batch_not_found(),
  import_batch_already_undone: () => m.error_import_batch_already_undone(),
  import_undo_reconciled: (p) => m.error_import_undo_reconciled({ count: String(p.count) }),
  import_undo_linked_later: () => m.error_import_undo_linked_later(),
  import_undo_needs_confirmation: () => m.error_import_undo_needs_confirmation(),
  import_undo_integrity: () => m.error_import_undo_integrity(),
  importer_unknown: () => m.error_importer_unknown(),
  importer_invalid: () => m.error_internal_error(),
  importer_duplicate_id: () => m.error_internal_error(),
  ofx_not_ofx: () => m.error_ofx_not_ofx(),
  ofx_unsupported_encoding: (p) =>
    m.error_ofx_unsupported_encoding({ encoding: String(p.charset ?? p.encoding ?? "") }),
  ofx_no_statement: () => m.error_ofx_no_statement(),
  ofx_multiple_statements: (p) => m.error_ofx_multiple_statements({ line: String(p.line) }),
  ofx_invalid_date: (p) =>
    m.error_ofx_invalid_date({ tag: String(p.tag), line: String(p.line), value: String(p.value) }),
  ofx_invalid_amount: (p) =>
    m.error_ofx_invalid_amount({ tag: String(p.tag), line: String(p.line), value: String(p.value) }),
  mercadopago_invalid_header: (p) => m.error_mercadopago_invalid_header({ line: String(p.line) }),
  mercadopago_invalid_line: (p) => m.error_mercadopago_invalid_line({ line: String(p.line) }),
  mercadopago_invalid_date: (p) => m.error_mercadopago_invalid_date({ line: String(p.line), value: String(p.value) }),
  mercadopago_invalid_amount: (p) =>
    m.error_mercadopago_invalid_amount({ line: String(p.line), field: String(p.field), value: String(p.value) }),
  mercadopago_integrity: (p) => {
    const args = { line: String(p.line), expected: formatBRL(Number(p.expected)), found: formatBRL(Number(p.found)) };
    if (p.check === "initial_final") return m.error_mercadopago_integrity_initial_final(args);
    if (p.check === "credits_debits") return m.error_mercadopago_integrity_credits_debits(args);
    return m.error_mercadopago_integrity_balance_chain(args);
  },
  mercadopago_card_unreadable: (p) => {
    if (p.reason === "encrypted") return m.error_mercadopago_card_unreadable_encrypted();
    if (p.reason === "corrupt") return m.error_mercadopago_card_unreadable_corrupt();
    return m.error_mercadopago_card_unreadable_not_pdf();
  },
  mercadopago_card_no_text: () => m.error_mercadopago_card_no_text(),
  mercadopago_card_layout: (p) => {
    if (p.missing === "closing_date") return m.error_mercadopago_card_layout_closing_date();
    if (p.missing === "total") return m.error_mercadopago_card_layout_total();
    return m.error_mercadopago_card_layout_markers();
  },
  mercadopago_card_invalid_date: (p) =>
    p.field !== undefined
      ? m.error_mercadopago_card_invalid_date_field({ value: String(p.value) })
      : m.error_mercadopago_card_invalid_date_row({ page: String(p.page), row: String(p.row), value: String(p.value) }),
  mercadopago_card_invalid_amount: (p) =>
    m.error_mercadopago_card_invalid_amount({ page: String(p.page), row: String(p.row), value: String(p.value) }),
  mercadopago_card_integrity: (p) => {
    const args = {
      card: String(p.card ?? ""),
      expected: formatBRL(Number(p.expected)),
      found: formatBRL(Number(p.found)),
    };
    if (p.check === "card_total") return m.error_mercadopago_card_integrity_card_total(args);
    if (p.check === "credits") return m.error_mercadopago_card_integrity_credits(args);
    if (p.check === "debits") return m.error_mercadopago_card_integrity_debits(args);
    return m.error_mercadopago_card_integrity_summary(args);
  },
  rule_not_found: () => m.error_rule_not_found(),
  rule_name_empty: () => m.error_rule_name_empty(),
  rule_name_too_long: (p) => m.error_rule_name_too_long({ max: String(p.max) }),
  rule_no_conditions: () => m.error_rule_no_conditions(),
  rule_no_actions: () => m.error_rule_no_actions(),
  rule_description_op_invalid: () => m.error_rule_description_op_invalid(),
  rule_description_empty: () => m.error_rule_description_empty(),
  rule_description_too_long: (p) => m.error_rule_description_too_long({ max: String(p.max) }),
  rule_amount_range_invalid: () => m.error_rule_amount_range_invalid(),
  rule_direction_invalid: () => m.error_rule_direction_invalid(),
  rule_account_invalid: () => m.error_rule_account_invalid(),
  rule_tag_invalid: () => m.error_rule_tag_invalid(),
  rule_tag_same_tree: () => m.error_rule_tag_same_tree(),
  rule_payee_invalid: () => m.error_rule_payee_invalid(),
  rule_continue_not_allowed: () => m.error_rule_continue_not_allowed(),
  rule_counterpart_invalid: () => m.error_rule_counterpart_invalid(),
  rule_counterpart_with_payee_or_tags: () => m.error_rule_counterpart_with_payee_or_tags(),
  rule_counterpart_same_account: () => m.error_rule_counterpart_same_account(),
  rule_move_invalid: () => m.error_rule_move_invalid(),
  file_too_large: (p) => m.error_file_too_large({ max: String(Math.round(Number(p.max) / (1 << 20))) }),
  file_unreadable: () => m.error_file_unreadable(),
  sync_not_configured: () => m.error_sync_not_configured(),
  sync_folder_unavailable: () => m.error_sync_folder_unavailable(),
  sync_folder_not_writable: () => m.error_sync_folder_not_writable(),
  sync_folder_inside_data: () => m.error_sync_folder_inside_data(),
  sync_folder_used_by_ledger: (p) => m.error_sync_folder_used_by_ledger({ ledger_name: String(p.ledger_name) }),
  sync_folder_other_ledger: () => m.error_sync_folder_other_ledger(),
  sync_folder_several_ledgers: () => m.error_sync_folder_several_ledgers(),
  sync_folder_both_forms: () => m.error_sync_folder_both_forms(),
  sync_password_removed: () => m.error_sync_password_removed(),
  sync_remote_changed: () => m.error_sync_remote_changed(),
  sync_both_changed: () => m.error_sync_both_changed(),
  sync_remote_missing: () => m.error_sync_remote_missing(),
  sync_passphrase_wrong: () => m.error_sync_passphrase_wrong(),
  sync_passphrase_too_short: (p) => m.error_sync_passphrase_too_short({ min: String(p.min) }),
  sync_passphrase_too_long: (p) => m.error_sync_passphrase_too_long({ max: String(p.max) }),
  sync_remote_corrupt: () => m.error_sync_remote_corrupt(),
  sync_replace_failed: () => m.error_sync_replace_failed(),
  ledger_replace_failed: () => m.error_ledger_replace_failed(),
  ledger_file_missing: () => m.error_ledger_file_missing(),
  sync_remote_incomplete: () => m.error_sync_remote_incomplete(),
  sync_local_changes: () => m.error_sync_local_changes(),
  sync_schema_too_new: () => m.error_sync_schema_too_new(),
  sync_ledger_mismatch: () => m.error_sync_ledger_mismatch(),
  sync_remote_changed_again: () => m.error_sync_remote_changed_again(),
  sync_passphrase_required: () => m.error_sync_passphrase_required(),
  sync_ledger_already_here: (p) => m.error_sync_ledger_already_here({ ledger_name: String(p.ledger_name) }),
  keyring_unavailable: () => m.error_keyring_unavailable(),
  backup_other_ledger: () => m.error_backup_other_ledger(),
  backup_unreadable: () => m.error_backup_unreadable(),
  backup_not_found: () => m.error_backup_not_found(),
  unknown_currency: (p) => m.error_unknown_currency({ currency: String(p.currency ?? "") }),
  invalid_rate: () => m.error_invalid_rate(),
  currency_not_allowed: () => m.error_currency_not_allowed(),
  account_currency_immutable: () => m.error_account_currency_immutable(),
  invalid_split_quantity: () => m.error_invalid_split_quantity(),
  batch_counterpart_currency: () => m.error_batch_counterpart_currency(),
  missing_main_amount: () => m.error_missing_main_amount(),
  rate_not_found: () => m.error_rate_not_found(),
  rate_same_currency: () => m.error_rate_same_currency(),
};

function importField(field: unknown): string {
  if (field === "date") return m.error_import_field_date();
  if (field === "time") return m.error_import_field_time();
  return m.error_import_field_amount();
}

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
