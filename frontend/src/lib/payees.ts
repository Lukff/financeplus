// Pure helpers of the payee UI: name matching, the selection a form holds and the fields sent to
// the services. No Svelte and no bindings at runtime, so they are cheap to unit test.

import { fold } from "./tags";

/** The longest payee name the core accepts (characters). */
export const MAX_PAYEE_NAME = 120;

/** A payee as the lists and pickers show it. */
export interface PayeeLike {
  id: number;
  name: string;
}

/**
 * What a payee field holds: an existing payee (id > 0) or a name to be created when the entry is
 * saved (id 0). Null means no payee.
 */
export type PayeeSelection = PayeeLike | null;

/** Lowercase, accent-free text with whitespace collapsed, for comparing and matching names. */
export function foldName(text: string): string {
  return fold(text).replace(/\s+/g, " ").trim();
}

/** Whether `name` matches the typed `query` (substring, ignoring case and accents). */
export function matchesPayee(name: string, query: string): boolean {
  return foldName(name).includes(foldName(query));
}

/** The payees whose names match the query, keeping their order; an empty query keeps all. */
export function filterPayees<T extends PayeeLike>(list: readonly T[], query: string): T[] {
  return list.filter((p) => matchesPayee(p.name, query));
}

/** The payee whose name equals the typed text ignoring case and accents, if any. */
export function exactPayee<T extends PayeeLike>(list: readonly T[], query: string): T | undefined {
  const key = foldName(query);
  return key ? list.find((p) => foldName(p.name) === key) : undefined;
}

/** Whether the picker should offer "Criar «x»": something typed that no listed payee equals. */
export function offersCreate(list: readonly PayeeLike[], query: string): boolean {
  return foldName(query) !== "" && !exactPayee(list, query);
}

/** The name to store for typed text: trimmed with inner whitespace collapsed. */
export function cleanPayeeName(text: string): string {
  return text.trim().replace(/\s+/g, " ");
}

/**
 * The payee fields of EntryInput and TransactionInput. An existing payee is sent by id, a new one
 * by name. With nothing selected an edit sends id 0, which clears the payee, while a new entry
 * omits both (no payee).
 */
export function payeeFields(selection: PayeeSelection, editing: boolean): { payeeId: number | null; payeeName: string } {
  if (!selection) return { payeeId: editing ? 0 : null, payeeName: "" };
  if (selection.id > 0) return { payeeId: selection.id, payeeName: "" };
  return { payeeId: null, payeeName: cleanPayeeName(selection.name) };
}

/** The selection for a transaction read from the services (payeeId 0 means none). */
export function selectionFromDetail(detail: { payeeId: number; payeeName: string }): PayeeSelection {
  return detail.payeeId > 0 ? { id: detail.payeeId, name: detail.payeeName } : null;
}

/** The selection for a register line (its `payee` is null when there is none). */
export function selectionFromLine(line: { payee?: PayeeLike | null }): PayeeSelection {
  return line.payee ? { id: line.payee.id, name: line.payee.name } : null;
}
