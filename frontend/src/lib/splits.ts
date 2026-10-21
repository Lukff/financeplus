// Pure helpers of the transaction details editor: the drafts the user edits, the "remaining to
// balance" arithmetic and the input sent to TransactionService. No Svelte here so they are cheap
// to unit test. Amounts in drafts are absolute centavos with a side; the service wants the raw
// signed amount (debit positive, credit negative).

import type { SplitDetail, TransactionDetail, TransactionInput } from "$bindings";
import { payeeFields, type PayeeSelection } from "./payees";

export type Side = "debit" | "credit";

/** One split as the editor holds it. */
export interface SplitDraft {
  /** Stable key for the list while editing (new drafts have no id yet). */
  key: number;
  /** The split id, 0 for a split that does not exist yet. */
  id: number;
  accountId: number;
  /** Absolute centavos; null while empty. */
  amount: number | null;
  side: Side;
  memo: string;
  /** The Category tag (at most one id) and the tags of the other groups. */
  categoryIds: number[];
  otherTagIds: number[];
  reconcileState: string;
}

/** The header fields of the editor. */
export interface HeaderDraft {
  date: string;
  time: string;
  description: string;
  notes: string;
}

/** Accounts that take tags: Income and Expenses (the counterpart accounts). */
export const isTaggableType = (type: string | undefined) => type === "income" || type === "expense";

let keySeq = 1;
export const nextKey = () => keySeq++;

/** The draft for a split read from the service. */
export function draftFromSplit(s: SplitDetail): SplitDraft {
  const raw = s.amount ?? 0;
  return {
    key: nextKey(),
    id: s.id,
    accountId: s.accountId,
    amount: s.amount === null ? null : Math.abs(raw),
    side: raw < 0 ? "credit" : "debit",
    memo: s.memo,
    categoryIds: s.categoryTag ? [s.categoryTag.id] : [],
    otherTagIds: (s.otherTags ?? []).map((t) => t.id),
    reconcileState: s.reconcileState,
  };
}

export function draftsFromDetail(detail: TransactionDetail): SplitDraft[] {
  return (detail.splits ?? []).map(draftFromSplit);
}

/** An empty new split on `accountId` (0 = not chosen yet). */
export function blankDraft(accountId = 0, side: Side = "debit"): SplitDraft {
  return { key: nextKey(), id: 0, accountId, amount: null, side, memo: "", categoryIds: [], otherTagIds: [], reconcileState: "none" };
}

/** The raw amount of a draft: debit positive, credit negative, 0 while empty. */
export function signedAmount(d: Pick<SplitDraft, "amount" | "side">): number {
  const amount = d.amount ?? 0;
  return d.side === "credit" ? -amount : amount;
}

/** Sum of the raw amounts; a transaction is balanced when it is 0. */
export function draftsSum(drafts: readonly SplitDraft[]): number {
  return drafts.reduce((sum, d) => sum + signedAmount(d), 0);
}

export interface Remaining {
  /** What is missing to balance, in absolute centavos (0 when balanced). */
  amount: number;
  /** The side a new split would need to take: debit when credits exceed debits. */
  side: Side;
  balanced: boolean;
}

/** The "remaining to balance" indicator: how much, and on which side, is missing to close. */
export function remaining(drafts: readonly SplitDraft[]): Remaining {
  const sum = draftsSum(drafts);
  return { amount: Math.abs(sum), side: sum < 0 ? "debit" : "credit", balanced: sum === 0 };
}

/**
 * The amount and side that would make `key` close the transaction, given all the other splits.
 * Null when the others already balance (nothing to fill) or when the result would be zero.
 */
export function amountToClose(drafts: readonly SplitDraft[], key: number): { amount: number; side: Side } | null {
  const others = draftsSum(drafts.filter((d) => d.key !== key));
  if (others === 0) return null;
  return { amount: Math.abs(others), side: others > 0 ? "credit" : "debit" };
}

/** Why a draft list cannot be saved yet, or null when it can. Mirrors the core's validation. */
export type SaveBlock = "too_few" | "no_account" | "no_amount" | "unbalanced";

export function saveBlock(drafts: readonly SplitDraft[]): SaveBlock | null {
  if (drafts.length < 2) return "too_few";
  if (drafts.some((d) => d.accountId === 0)) return "no_account";
  if (drafts.some((d) => !d.amount || d.amount <= 0)) return "no_amount";
  if (draftsSum(drafts) !== 0) return "unbalanced";
  return null;
}

/**
 * The input for TransactionService.Update/Create. Tags are sent only for splits on
 * Income/Expenses accounts (`taggable` says which accounts are); the core refuses them elsewhere.
 * The editor always sends the payee as it is: an existing one by id, a new one by name, and none
 * as id 0, which clears it.
 */
export function buildInput(
  header: HeaderDraft,
  drafts: readonly SplitDraft[],
  taggable: (accountId: number) => boolean,
  confirmReconciled = false,
  payee: PayeeSelection = null,
): TransactionInput {
  return {
    ...payeeFields(payee, true),
    date: header.date,
    time: header.time,
    description: header.description.trim(),
    notes: header.notes.trim(),
    confirmReconciled,
    splits: drafts.map((d) => {
      const tags = taggable(d.accountId);
      return {
        id: d.id,
        accountId: d.accountId,
        amount: signedAmount(d),
        memo: d.memo.trim(),
        categoryTagId: tags ? (d.categoryIds[0] ?? null) : null,
        otherTagIds: tags ? [...d.otherTagIds] : [],
      };
    }),
  };
}

/**
 * Whether a transaction is a plain expense that "Dividir este gasto" can start from: two splits,
 * one debiting an Expenses account and one crediting a real (asset or liability) account.
 */
export function isSplittableExpense(detail: TransactionDetail): boolean {
  const splits = detail.splits ?? [];
  if (detail.status !== "posted" || splits.length !== 2) return false;
  const expense = splits.find((s) => s.accountType === "expense" && (s.amount ?? 0) > 0);
  const source = splits.find((s) => (s.accountType === "asset" || s.accountType === "liability") && (s.amount ?? 0) < 0);
  return !!expense && !!source;
}

/**
 * Drafts for dividing a simple expense: the original splits plus an empty extra part on the same
 * expense account, so the user lowers the first amount and fills the rest.
 */
export function draftsForDivide(detail: TransactionDetail): SplitDraft[] {
  const drafts = draftsFromDetail(detail);
  const at = drafts.findIndex((d) => d.side === "debit" && (detail.splits ?? []).find((s) => s.id === d.id)?.accountType === "expense");
  if (at < 0) return drafts;
  drafts.splice(at + 1, 0, blankDraft(drafts[at].accountId, "debit"));
  return drafts;
}

/** Whether the drafts differ from a baseline (to ask before discarding). */
export function sameDrafts(a: readonly SplitDraft[], b: readonly SplitDraft[]): boolean {
  if (a.length !== b.length) return false;
  return a.every((d, i) => {
    const o = b[i];
    return (
      d.id === o.id &&
      d.accountId === o.accountId &&
      d.amount === o.amount &&
      d.side === o.side &&
      d.memo === o.memo &&
      d.categoryIds.join() === o.categoryIds.join() &&
      d.otherTagIds.join() === o.otherTagIds.join()
    );
  });
}
