// Pure helpers for purchases in installments. The arithmetic mirrors internal/bookkeeping
// (SplitTotal) and internal/cards (InstallmentDates); the mock bindings use them, the real app gets
// everything from the Go core.

import { addMonths, closing, period, statementOf, type CardCalendar } from "./cards";

export const MIN_INSTALLMENTS = 2;
export const MAX_INSTALLMENTS = 48;

export type AmountMode = "total" | "each";

/** The purchase total from what the user typed: the total itself, or the installment times the count. */
export function totalFor(mode: AmountMode, amount: number | null, count: number): number {
  if (!amount || amount <= 0) return 0;
  return mode === "each" ? amount * count : amount;
}

/** Divides a total among n installments in centavos; the remainder goes to the first one. */
export function splitTotal(total: number, n: number): number[] {
  const base = Math.floor(total / n);
  const out = Array<number>(n).fill(base);
  out[0] += total - base * n;
  return out;
}

const pad = (n: number) => String(n).padStart(2, "0");

function clampDate(year: number, month: number, day: number): string {
  const last = new Date(Date.UTC(year, month, 0)).getUTCDate();
  return `${year}-${pad(month)}-${pad(Math.min(day, last))}`;
}

/** The dates of the n installments of a purchase, one per fatura (see internal/cards InstallmentDates). */
export function installmentDates(cal: CardCalendar, purchase: string, n: number): string[] {
  const first = statementOf(cal, purchase);
  const [y, m, d] = purchase.split("-").map(Number);
  const out: string[] = [];
  for (let k = 0; k < n; k++) {
    const target = addMonths(first, k);
    const shifted = new Date(Date.UTC(y, m - 1 + k, 1));
    let cand = k === 0 ? purchase : clampDate(shifted.getUTCFullYear(), shifted.getUTCMonth() + 1, d);
    if (statementOf(cal, cand) !== target) {
      const { start, end } = period(cal, target);
      cand = cand > end ? end : start;
    }
    out.push(cand);
  }
  return out;
}

/** "3 de 10" for an installment badge; empty when the line is not an installment. */
export function installmentLabel(no: number, count: number): string {
  return no > 0 && count > 0 ? `${no} de ${count}` : "";
}

/** The closing date of a month, re-exported for the mock's plan view. */
export { closing };
