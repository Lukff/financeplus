// The arithmetic mirrors internal/bookkeeping (SplitTotal) and internal/cards
// (InstallmentDates); the mock bindings use them, the real app gets everything from the Go core.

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

/** An installment marker at the end of a statement line ("Parcela 3/10", "PARC 03/10"), like internal/installment. */
export function parseInstallmentMarker(description: string): { no: number; count: number; base: string } | null {
  const m = /(?:\s*-\s*|\s+)(?:parcela|parc\.?)\s*(\d{1,2})\s*(?:\/|\s+de\s+)\s*(\d{1,2})\s*$/i.exec(description);
  if (!m) return null;
  const no = Number(m[1]);
  const count = Number(m[2]);
  if (no < 1 || count < 2 || no > count || count > MAX_INSTALLMENTS) return null;
  return { no, count, base: description.slice(0, m.index).trim() };
}

const fold = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/\s+/g, " ").trim();

/** The merchant of a "Desconto Antecipação <loja>" line, or null when the text is not one. */
export function discountMerchant(description: string): string | null {
  const m = /^desconto\s+antecipacao\s*[-:]?\s*(.*)$/.exec(fold(description));
  return m ? m[1] : null;
}

/** Merchant names as statements cut them: equal, or one starting with the other (from 4 letters on). */
export function sameMerchant(a: string, b: string): boolean {
  const x = fold(a);
  const y = fold(b);
  if (!x || !y) return false;
  if (x === y) return true;
  const [short, long] = x.length > y.length ? [y, x] : [x, y];
  return short.length >= 4 && long.startsWith(short);
}

/** "3 de 10" for an installment badge; empty when the line is not an installment. */
export function installmentLabel(no: number, count: number): string {
  return no > 0 && count > 0 ? `${no} de ${count}` : "";
}

/** The closing date of a month, re-exported for the mock's plan view. */
export { closing };

/** The description a plan gives each installment it writes. */
export function installmentDescription(base: string, no: number, count: number): string {
  return `${base} - Parcela ${no}/${count}`;
}

/**
 * The description an installment gets after its plan is renumbered or resized: the generated form with
 * the new numbers while it still has that form (any old numbers), otherwise unchanged (edited or bank text).
 */
export function refreshedDescription(description: string, base: string, no: number, count: number): string {
  const prefix = `${base} - Parcela `;
  if (!description.startsWith(prefix)) return description;
  return /^\d+\/\d+$/.test(description.slice(prefix.length)) ? installmentDescription(base, no, count) : description;
}
