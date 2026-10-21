// Pure helpers of the batch edit: the form the dialog holds, the input sent to BatchService and
// how a refusal names the transactions it is about. No Svelte, so they are cheap to unit test.

import type { BatchChangesInput } from "$bindings";
import { payeeFields, type PayeeSelection } from "./payees";

/** What the batch edit dialog holds. Every field starts as "leave it alone". */
export interface BatchForm {
  /** The Category tag to set (0 for none picked). */
  categoryTagId: number;
  /** Takes the category off instead. Wins over categoryTagId. */
  clearCategory: boolean;
  addTagIds: number[];
  removeTagIds: number[];
  /** The account to move the other side to (0 for none picked). */
  counterpartId: number;
  /** YYYY-MM-DD, empty to keep the dates. */
  date: string;
  description: string;
  payee: PayeeSelection;
  /** Takes the payee off instead. Wins over payee. */
  clearPayee: boolean;
}

export function emptyBatchForm(): BatchForm {
  return {
    categoryTagId: 0,
    clearCategory: false,
    addTagIds: [],
    removeTagIds: [],
    counterpartId: 0,
    date: "",
    description: "",
    payee: null,
    clearPayee: false,
  };
}

/** Whether the form changes anything at all. */
export function hasBatchChanges(form: BatchForm): boolean {
  return (
    form.categoryTagId > 0 ||
    form.clearCategory ||
    form.addTagIds.length > 0 ||
    form.removeTagIds.length > 0 ||
    form.counterpartId > 0 ||
    form.date !== "" ||
    form.description.trim() !== "" ||
    form.payee !== null ||
    form.clearPayee
  );
}

/** The BatchService.Update input for the form, as seen from the register of `registerAccountId`. */
export function batchInput(form: BatchForm, registerAccountId: number, confirmReconciled = false): BatchChangesInput {
  const payee = form.clearPayee ? { payeeId: 0, payeeName: "" } : form.payee ? payeeFields(form.payee, false) : { payeeId: null, payeeName: "" };
  return {
    category: form.clearCategory ? { tagId: 0 } : form.categoryTagId > 0 ? { tagId: form.categoryTagId } : null,
    addTagIds: form.addTagIds,
    removeTagIds: form.removeTagIds,
    counterpart: form.counterpartId > 0 ? { registerAccountId, accountId: form.counterpartId } : null,
    date: form.date,
    description: form.description.trim(),
    payeeId: payee.payeeId,
    payeeName: payee.payeeName,
    confirmReconciled,
  };
}

/** The transactions a refusal is about: the listed ids (at most 50) and how many there are in all. */
export interface Offenders {
  ids: number[];
  count: number;
}

/** Reads the `transaction_ids` and `count` params of a batch refusal; null when it names none. */
export function offendersOf(params: Record<string, unknown> | undefined): Offenders | null {
  const raw = params?.transaction_ids;
  if (!Array.isArray(raw) || raw.length === 0) return null;
  const ids = raw.filter((v): v is number => typeof v === "number");
  const count = typeof params?.count === "number" ? params.count : ids.length;
  return { ids, count };
}

/** Codes where the user can go ahead after confirming that reconciled lines are touched. */
export const RECONCILED_CODE = "batch_reconciled";

/** How many offending rows a message names before saying "e mais N". */
export const NAMED_OFFENDERS = 5;
