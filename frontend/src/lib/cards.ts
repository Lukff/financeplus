// Cycle math mirrors internal/cards/cycle.go and is used by the mock bindings; the real app
// gets statements from the Go core. Dates are YYYY-MM-DD strings; statements are named "YYYY-MM".

import { REGISTER_PREFIX } from "./register";

export interface CardActual {
  closing?: string;
  due?: string;
}

export interface CardCalendar {
  closingDay: number;
  dueDay: number;
  /** Dates an imported invoice stated, by closing month. */
  actual?: Record<string, CardActual>;
}

const pad = (n: number) => String(n).padStart(2, "0");

function monthParts(month: string): [number, number] {
  const [y, m] = month.split("-").map(Number);
  return [y, m];
}

function dayIn(year: number, month: number, day: number): string {
  const last = new Date(Date.UTC(year, month, 0)).getUTCDate();
  return `${year}-${pad(month)}-${pad(Math.min(day, last))}`;
}

export function addMonths(month: string, n: number): string {
  const [y, m] = monthParts(month);
  const d = new Date(Date.UTC(y, m - 1 + n, 1));
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}`;
}

export function addDays(date: string, n: number): string {
  const [y, m, d] = date.split("-").map(Number);
  const out = new Date(Date.UTC(y, m - 1, d + n));
  return `${out.getUTCFullYear()}-${pad(out.getUTCMonth() + 1)}-${pad(out.getUTCDate())}`;
}

function computedClosing(c: CardCalendar, month: string): string {
  const [y, m] = monthParts(month);
  return dayIn(y, m, c.closingDay);
}

/** The closing date of the statement that closes in the month: the stated one, else the closing day. */
export function closing(c: CardCalendar, month: string): string {
  return c.actual?.[month]?.closing || computedClosing(c, month);
}

/** The due date: the stated one, else the first due day after the computed closing date. */
export function due(c: CardCalendar, month: string): string {
  const stated = c.actual?.[month]?.due;
  if (stated) return stated;
  const [y, m] = monthParts(month);
  const date = dayIn(y, m, c.dueDay);
  if (date > computedClosing(c, month)) return date;
  const [ny, nm] = monthParts(addMonths(month, 1));
  return dayIn(ny, nm, c.dueDay);
}

/** First and last date of a statement: the day after the previous closing up to its own closing. */
export function period(c: CardCalendar, month: string): { start: string; end: string } {
  return { start: addDays(closing(c, addMonths(month, -1)), 1), end: closing(c, month) };
}

/** The closing month of the statement a date belongs to (the closing day itself is still in it). */
export function statementOf(c: CardCalendar, date: string): string {
  const m = date.slice(0, 7);
  for (const k of [0, 1, -1]) {
    const key = addMonths(m, k);
    if (date <= closing(c, key) && date > closing(c, addMonths(key, -1))) return key;
  }
  return date <= computedClosing(c, m) ? m : addMonths(m, 1);
}

/** The hash path of a card's statements tab. */
export function statementsPath(accountId: number): string {
  return `${REGISTER_PREFIX}${accountId}?aba=faturas`;
}

/** Whether a register path asks for the statements tab. */
export function isStatementsPath(path: string): boolean {
  return new URLSearchParams(path.split("?")[1] ?? "").get("aba") === "faturas";
}

import { parseLocale, type AppLocale } from "./locale";
import { getLocale } from "./paraglide/runtime";

const monthFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { month: "long", year: "numeric" }),
  en: new Intl.DateTimeFormat("en", { month: "long", year: "numeric" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

/** "abril de 2026" (pt-BR) or "April 2026" (en) for a closing month "2026-04". */
export function monthLabel(month: string): string {
  const [y, mo] = month.split("-").map(Number);
  return monthFmt[parseLocale(getLocale())].format(new Date(y, mo - 1, 1));
}
