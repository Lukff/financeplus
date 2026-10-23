// pt-BR formatters. The Go core stores money as int64 centavos and never returns text;
// the frontend turns it into what the user reads. Amounts must stay below 2^53 centavos.

const MINUS = "−"; // U+2212, never a hyphen
const NBSP = " ";

const integer = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 0 });
const date = new Intl.DateTimeFormat("pt-BR", {
  timeZone: "UTC",
  day: "2-digit",
  month: "2-digit",
  year: "numeric",
});
const monthShort = new Intl.DateTimeFormat("pt-BR", { timeZone: "UTC", month: "short" });
const monthLong = new Intl.DateTimeFormat("pt-BR", {
  timeZone: "UTC",
  month: "long",
  year: "numeric",
});

export interface AmountOptions {
  /** Show "+" on positive amounts (negative amounts always show the minus sign). */
  sign?: boolean;
  /** Include the "R$" prefix. Tables omit it. Defaults to true. */
  symbol?: boolean;
}

/** Formats integer centavos as BRL: 123456 -> "R$ 1.234,56"; -28743 -> "−R$ 287,43". */
export function formatBRL(centavos: number, { sign = false, symbol = true }: AmountOptions = {}): string {
  const abs = Math.abs(centavos);
  const body = `${integer.format(Math.floor(abs / 100))},${String(abs % 100).padStart(2, "0")}`;
  const sig = centavos < 0 ? MINUS : sign && centavos > 0 ? "+" : "";
  return `${sig}${symbol ? `R$${NBSP}` : ""}${body}`;
}

const localDate = new Intl.DateTimeFormat("pt-BR", { day: "2-digit", month: "2-digit", year: "numeric" });

/** An instant (RFC 3339, as Go sends it) -> the user's local calendar day, "20/10/2026". */
export function formatTimestampDate(timestamp: string): string {
  const d = new Date(timestamp);
  if (Number.isNaN(d.getTime())) throw new RangeError(`invalid timestamp: ${timestamp}`);
  return localDate.format(d);
}

function parseISODate(iso: string): Date {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  if (!match) throw new RangeError(`invalid ISO date: ${iso}`);
  const [, y, m, d] = match.map(Number);
  return new Date(Date.UTC(y, m - 1, d));
}

/** "2026-10-20" -> "20/10/2026". Dates are calendar days, so no time zone shifts. */
export function formatDate(iso: string): string {
  return date.format(parseISODate(iso));
}

/** "2026-10-20" -> "out/2026". */
export function formatMonthShort(iso: string): string {
  const d = parseISODate(iso);
  return `${monthShort.format(d).replace(".", "")}/${d.getUTCFullYear()}`;
}

/** "2026-10-20" -> "outubro de 2026". */
export function formatMonthLong(iso: string): string {
  return monthLong.format(parseISODate(iso));
}

/** Largest amount the money field accepts, in centavos (matches the Go core's limit). */
export const MAX_CENTAVOS = 1_000_000_000_000_000;

/**
 * Reads what the user typed or pasted into a money field as centavos, the way the field works: only
 * the digits count and they fill from the right, so "1234" is 12,34 and "R$ 1.234,56" is 1234,56.
 * Returns null when there are no digits, and clamps to the Go core's limit.
 */
export function centavosFromDigits(text: string): number | null {
  const digits = text.replace(/\D/g, "").replace(/^0+(?=\d)/, "");
  if (!digits) return null;
  return Math.min(Number(digits.slice(0, 16)), MAX_CENTAVOS);
}

const countFormat = new Intl.NumberFormat("pt-BR");

/** A whole number for display, with thousands separators: 10001 -> "10.001". */
export function formatCount(n: number): string {
  return countFormat.format(n);
}

/** A money field's content: the amount in centavos (null while empty) and whether it is negative. */
export interface SignedMoney {
  value: number | null;
  negative: boolean;
}

/**
 * Like {@link centavosFromDigits} for the fields that accept a negative amount (the opening
 * balance): every minus typed or pasted ("-" or "−") flips the sign, so the key toggles it. A sign
 * with no digits yet reads as 0, negative (the field then shows "−0,00" and keeps the sign).
 */
export function parseSignedMoney(text: string): SignedMoney {
  const negative = (text.match(/[-−]/g)?.length ?? 0) % 2 === 1;
  const magnitude = centavosFromDigits(text);
  if (magnitude === null) return { value: negative ? 0 : null, negative };
  return { value: negative && magnitude !== 0 ? -magnitude : magnitude, negative };
}

/** The text a signed money field shows: "" when empty, "−1.250,00" when negative (also for zero). */
export function formatSignedField(value: number | null, negative: boolean): string {
  if (value === null) return "";
  const body = formatBRL(Math.abs(value), { symbol: false });
  return negative ? `${MINUS}${body}` : body;
}
