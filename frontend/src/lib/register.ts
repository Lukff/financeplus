// Pure helpers of the account register: routes, the edit form derived from an entry, and the
// arithmetic of the windowed list. No Svelte here so they are cheap to unit test.

import type { EntryKind } from "./quickEntry.svelte";

export const REGISTER_PREFIX = "/contas/";

/** The hash path of an account's register. */
export function registerPath(accountId: number): string {
  return `${REGISTER_PREFIX}${accountId}`;
}

/** The account id of a register path, or null when the path is not one. */
export function accountIdFromPath(path: string): number | null {
  if (!path.startsWith(REGISTER_PREFIX)) return null;
  const rest = path.slice(REGISTER_PREFIX.length);
  if (!/^\d+$/.test(rest)) return null;
  const id = Number(rest);
  return id > 0 ? id : null;
}

/** The fields of the quick entry form (the same shape EntryService/RegisterService take). */
export interface EntryForm {
  kind: EntryKind;
  amount: number;
  fromId: number;
  toId: number;
  date: string;
  time: string;
  description: string;
  notes: string;
}

/** What the register needs to know about an account to build the form. */
export interface AccountRef {
  id: number;
  type: string;
  root: boolean;
}

/** The register line fields used to rebuild the form (a subset of RegisterEntry). */
export interface EntryLine {
  splitCount: number;
  multiple: boolean;
  rawAmount: number;
  date: string;
  time: string;
  description: string;
  notes: string;
}

const isReal = (a: AccountRef) => a.type === "asset" || a.type === "liability";

/**
 * Derives the simple edit form from a register line of `account` whose other side is `counterpart`.
 * A positive raw amount means this account was debited (it is the "foi para" side). Returns null
 * when the line cannot be edited with the simple form: more than two splits, or accounts that do
 * not fit Gastei/Recebi/Transferi (for example an opening balance against Equity).
 * The Expenses and Income roots stand in as account 0, like the form's defaults.
 */
export function entryToForm(line: EntryLine, account: AccountRef, counterpart: AccountRef | undefined): EntryForm | null {
  if (line.splitCount !== 2 || line.multiple || !counterpart || line.rawAmount === 0) return null;
  const debited = line.rawAmount > 0;
  const from = debited ? counterpart : account;
  const to = debited ? account : counterpart;

  let kind: EntryKind;
  if (isReal(from) && to.type === "expense") kind = "expense";
  else if (from.type === "income" && isReal(to)) kind = "income";
  else if (isReal(from) && isReal(to)) kind = "transfer";
  else return null;

  return {
    kind,
    amount: Math.abs(line.rawAmount),
    fromId: from.root ? 0 : from.id,
    toId: to.root ? 0 : to.id,
    date: line.date,
    time: line.time,
    description: line.description,
    notes: line.notes,
  };
}

/** Whether a line is an incoming or outgoing transfer between own accounts (shown muted). */
export function isTransferLine(counterpart: AccountRef | undefined): boolean {
  return !!counterpart && isReal(counterpart);
}

/** The rows to render for a scroll position, with some overscan, clamped to the list. */
export function visibleRange(scrollTop: number, viewport: number, rowHeight: number, total: number, overscan = 6) {
  if (total <= 0 || rowHeight <= 0) return { start: 0, end: 0 };
  const first = Math.floor(scrollTop / rowHeight);
  const last = Math.ceil((scrollTop + viewport) / rowHeight);
  const end = Math.min(total, last + overscan);
  return { start: Math.min(end, Math.max(0, first - overscan)), end };
}

/** Indexes of the pages that cover rows [start, end). */
export function pagesFor(start: number, end: number, pageSize: number): number[] {
  if (end <= start) return [];
  const out: number[] = [];
  for (let p = Math.floor(start / pageSize); p <= Math.floor((end - 1) / pageSize); p++) out.push(p);
  return out;
}
