// Pure helpers of the opening balance adjustment (M2-S14). The dialog is OpeningBalanceDialog.svelte.

import type { AccountView } from "$bindings";

/** What the dialog knows about the current opening balance (AccountService.OpeningBalance). */
export interface OpeningState {
  exists: boolean;
  /** Centavos, natural terms. */
  amount: number;
  /** YYYY-MM-DD, "" when there is none. */
  date: string;
  /** The earliest other posted entry of the account, "" when none. */
  earliestDate: string;
}

/** Today as YYYY-MM-DD in local time. */
export function todayISO(now: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/** The calendar day before a YYYY-MM-DD date. */
export function dayBefore(iso: string): string {
  const [y, mo, d] = iso.split("-").map(Number);
  return todayISO(new Date(y, mo - 1, d - 1));
}

/**
 * The date the dialog proposes: the existing opening entry's, else the day before the account's
 * earliest entry (so the opening balance comes first in the register), else today.
 */
export function defaultOpeningDate(state: OpeningState, today: string): string {
  if (state.exists && state.date) return state.date;
  if (state.earliestDate) return dayBefore(state.earliestDate);
  return today;
}

/** The account's current balance once the opening balance goes from `current` to `next`. */
export function balanceAfter(balance: number, current: OpeningState, next: number): number {
  return balance - (current.exists ? current.amount : 0) + next;
}

/** What saving would do: create, update or remove the entry, or nothing. */
export type OpeningChange = "create" | "update" | "remove" | "none";

export function openingChange(current: OpeningState, amount: number, date: string): OpeningChange {
  if (!current.exists) return amount === 0 ? "none" : "create";
  if (amount === 0) return "remove";
  return amount === current.amount && date === current.date ? "none" : "update";
}

/** Only open, non-group real accounts have an opening balance to adjust. */
export function canAdjustOpening(account: Pick<AccountView, "type" | "root" | "placeholder" | "closed"> | null | undefined): boolean {
  if (!account) return false;
  return (account.type === "asset" || account.type === "liability") && !account.root && !account.placeholder && !account.closed;
}
