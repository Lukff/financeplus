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

/**
 * Which way an opening balance goes. Amounts are typed as positive digits and the direction is an
 * explicit choice: "usual" is the account holding a balance (or a card/loan being owed), "unusual"
 * is an account that started below zero (or a card/loan with a credit in the user's favor).
 */
export type OpeningDirection = "usual" | "unusual";

/** The signed natural amount the Go service takes, from the typed magnitude and the direction. */
export function toNatural(magnitude: number | null, direction: OpeningDirection): number {
  if (!magnitude) return 0; // empty or zero: no direction, nothing to store
  return direction === "unusual" ? -magnitude : magnitude;
}

/** The inverse of {@link toNatural}: the typed magnitude and the direction of a stored amount. */
export function fromNatural(natural: number): { magnitude: number; direction: OpeningDirection } {
  return natural < 0 ? { magnitude: -natural, direction: "unusual" } : { magnitude: natural, direction: "usual" };
}

/**
 * Splits a translated message that carries marker strings into plain text and amounts, so the
 * caller can style each amount (a negative one in the negative color) without translating pieces.
 */
export function previewParts(message: string, amounts: Record<string, number>): Array<string | number> {
  const marks = Object.keys(amounts);
  if (marks.length === 0) return [message];
  const escaped = marks.map((mark) => mark.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|");
  return message
    .split(new RegExp(`(${escaped})`))
    .filter((part) => part !== "")
    .map((part) => (part in amounts ? amounts[part] : part));
}
