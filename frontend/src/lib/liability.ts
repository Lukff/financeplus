// How a register amount reads to the person (UX1-S1). The Go core hands the register amounts in
// "natural" sign: an asset grows with money in, a liability grows with debt. For a liability that
// makes a card purchase a positive number, which on screen looked like income. Presentation only:
// this helper turns the natural figure into what the reader should see. Pure, no Svelte.

import { isTransferLine, type AccountRef } from "./register";

/** Credit cards and loans: accounts whose balance is what the person owes. A receivable is an asset. */
export function isLiability(account: { type: string } | undefined): boolean {
  return account?.type === "liability";
}

/** The wording of the balance: "owe" for a liability ("Devo agora", "Devo depois"), "balance" for the rest ("Saldo"). */
export function balanceKind(account: { type: string } | undefined): "owe" | "balance" {
  return isLiability(account) ? "owe" : "balance";
}

/** How the amount is painted: `income` green, `transfer` the neutral transfer style, `plain` ink. */
export type AmountTone = "income" | "transfer" | "plain";

export interface AmountView {
  /** The signed value to format (negative reads "−R$ …"). */
  value: number;
  tone: AmountTone;
}

/**
 * What the reader sees for a register line of `account`. `amount` is the natural amount from the
 * register and `counterpart` the account on the other side (undefined for a multi-part line).
 *
 * Assets: unchanged (money in is green, money out is ink, own-account transfers are neutral).
 * Liabilities: debt up (purchase, withdrawal) reads "−" in ink; debt down by a payment from an own
 * account is neutral; debt down by anything else (a refund) is positive but never green.
 */
export function amountView(amount: number, account: { type: string } | undefined, counterpart: AccountRef | undefined): AmountView {
  const transfer = isTransferLine(counterpart);
  if (!isLiability(account)) {
    return { value: amount, tone: transfer ? "transfer" : amount > 0 ? "income" : "plain" };
  }
  return { value: -amount, tone: transfer ? "transfer" : "plain" };
}

/** The CSS class of a tone (empty for ink). */
export function amountToneClass(tone: AmountTone): string {
  return tone === "income" ? "fp-amount--income" : tone === "transfer" ? "fp-amount--transfer" : "";
}
