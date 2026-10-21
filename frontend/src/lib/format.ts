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
