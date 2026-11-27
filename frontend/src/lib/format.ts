// Locale-aware formatters. The Go core stores money as int64 centavos and never returns text;
// the frontend turns it into what the user reads. Amounts must stay below 2^53 centavos.

import { currencyDecimals, currencySymbol, getActiveCurrency } from "./currency";
import { parseLocale, type AppLocale } from "./locale";
import { getLocale } from "./paraglide/runtime";

const MINUS = "−"; // U+2212, never a hyphen
const NBSP = " ";

const integer = {
  "pt-BR": new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 0 }),
  en: new Intl.NumberFormat("en", { maximumFractionDigits: 0 }),
} satisfies Record<AppLocale, Intl.NumberFormat>;

const dateFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { timeZone: "UTC", day: "2-digit", month: "2-digit", year: "numeric" }),
  en: new Intl.DateTimeFormat("en", { timeZone: "UTC", day: "2-digit", month: "2-digit", year: "numeric" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const monthShortFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { timeZone: "UTC", month: "short" }),
  en: new Intl.DateTimeFormat("en", { timeZone: "UTC", month: "short" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const monthLongFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { timeZone: "UTC", month: "long", year: "numeric" }),
  en: new Intl.DateTimeFormat("en", { timeZone: "UTC", month: "long", year: "numeric" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const localDateFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { day: "2-digit", month: "2-digit", year: "numeric" }),
  en: new Intl.DateTimeFormat("en", { day: "2-digit", month: "2-digit", year: "numeric" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const localDateTimeFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }),
  en: new Intl.DateTimeFormat("en", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const countFormat = {
  "pt-BR": new Intl.NumberFormat("pt-BR"),
  en: new Intl.NumberFormat("en"),
} satisfies Record<AppLocale, Intl.NumberFormat>;

const activeLocale = (): AppLocale => parseLocale(getLocale());

export interface AmountOptions {
  /** Show "+" on positive amounts (negative amounts always show the minus sign). */
  sign?: boolean;
  /** Include the currency symbol prefix. Tables omit it. Defaults to true. */
  symbol?: boolean;
  /** Override the active ledger currency (e.g. "USD"). */
  currency?: string;
}

/** Formats integer minor units in `currency` using the active locale's separators. */
export function formatMoney(
  minor: number,
  currency: string = getActiveCurrency(),
  { sign = false, symbol = true }: AmountOptions = {},
): string {
  const loc = activeLocale();
  const decimals = currencyDecimals(currency);
  const abs = Math.abs(minor);
  let body: string;
  if (decimals === 0) {
    body = integer[loc].format(abs);
  } else {
    const scale = 10 ** decimals;
    const dec = loc === "en" ? "." : ",";
    body = `${integer[loc].format(Math.floor(abs / scale))}${dec}${String(abs % scale).padStart(decimals, "0")}`;
  }
  const sig = minor < 0 ? MINUS : sign && minor > 0 ? "+" : "";
  const prefix = symbol ? `${currencySymbol(currency)}${NBSP}` : "";
  return `${sig}${prefix}${body}`;
}

/** Formats integer minor units in the active ledger's currency (or `opts.currency`). */
export function formatBRL(centavos: number, opts: AmountOptions = {}): string {
  return formatMoney(centavos, opts.currency ?? getActiveCurrency(), opts);
}

/** An instant (RFC 3339, as Go sends it) -> the user's local calendar day. */
export function formatTimestampDate(timestamp: string): string {
  const d = new Date(timestamp);
  if (Number.isNaN(d.getTime())) throw new RangeError(`invalid timestamp: ${timestamp}`);
  return localDateFmt[activeLocale()].format(d);
}

/** A file size for humans: "812 B", "180 KB", "1,2 MB" / "1.2 MB". */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${Math.round(kb)} KB`;
  return `${(kb / 1024).toLocaleString(activeLocale(), { maximumFractionDigits: 1, minimumFractionDigits: 1 })} MB`;
}

/** An instant (RFC 3339, as Go sends it) -> the user's local day and time. */
export function formatTimestampDateTime(timestamp: string): string {
  const d = new Date(timestamp);
  if (Number.isNaN(d.getTime())) throw new RangeError(`invalid timestamp: ${timestamp}`);
  return localDateTimeFmt[activeLocale()].format(d).replace(",", "");
}

function parseISODate(iso: string): Date {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  if (!match) throw new RangeError(`invalid ISO date: ${iso}`);
  const [, y, m, d] = match.map(Number);
  return new Date(Date.UTC(y, m - 1, d));
}

/** "2026-10-20" -> "20/10/2026" (pt-BR) or "10/20/2026" (en). Dates are calendar days, so no time zone shifts. */
export function formatDate(iso: string): string {
  return dateFmt[activeLocale()].format(parseISODate(iso));
}

/** "2026-10-20" -> "out/2026" (pt-BR) or "Oct 2026" (en). */
export function formatMonthShort(iso: string): string {
  const loc = activeLocale();
  const d = parseISODate(iso);
  const mon = monthShortFmt[loc].format(d).replace(".", "");
  return `${mon}${loc === "en" ? " " : "/"}${d.getUTCFullYear()}`;
}

/** "2026-10-20" -> "20/10" (pt-BR) or "10/20" (en): day and month, for short lists and axes. */
export function formatDayMonth(iso: string): string {
  const dd = iso.slice(8, 10);
  const mm = iso.slice(5, 7);
  return activeLocale() === "en" ? `${mm}/${dd}` : `${dd}/${mm}`;
}

/** "2026-10-20" -> "out" (pt-BR) or "Oct" (en): the month alone, for chart axes. */
export function formatMonthAbbrev(iso: string): string {
  return monthShortFmt[activeLocale()].format(parseISODate(iso)).replace(".", "");
}

/** "2026-10-20" -> "outubro de 2026" (pt-BR) or "October 2026" (en). */
export function formatMonthLong(iso: string): string {
  return monthLongFmt[activeLocale()].format(parseISODate(iso));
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

export const minorFromDigits = centavosFromDigits;

/** A whole number for display, with thousands separators: 10001 -> "10.001" (pt-BR) or "10,001" (en). */
export function formatCount(n: number): string {
  return countFormat[activeLocale()].format(n);
}
