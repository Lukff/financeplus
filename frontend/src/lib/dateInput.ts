// Dates are ISO calendar days ("2026-10-19"); no time zones.

import { isMDY, parseLocale, type AppLocale } from "./locale";
import { getLocale } from "./paraglide/runtime";

const pad = (n: number) => String(n).padStart(2, "0");
const activeLocale = (): AppLocale => parseLocale(getLocale());

function parts(iso: string): [number, number, number] {
  const [y, m, d] = iso.split("-").map(Number);
  return [y, m, d];
}

function daysIn(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

export function isoOf(year: number, month: number, day: number): string {
  return `${String(year).padStart(4, "0")}-${pad(month)}-${pad(day)}`;
}

export function todayISO(now = new Date()): string {
  return isoOf(now.getFullYear(), now.getMonth() + 1, now.getDate());
}

export function displayDate(iso: string, loc: AppLocale = activeLocale()): string {
  if (!iso) return "";
  const [y, m, d] = parts(iso);
  return isMDY(loc) ? `${pad(m)}/${pad(d)}/${y}` : `${pad(d)}/${pad(m)}/${y}`;
}

/**
 * What the user typed, as an ISO day. "" when the text is empty, null when it is not a date. Accepts
 * a single day ("19"), two parts (DD/MM or MM/DD by locale), and full dates with 2- or 4-digit
 * years; separators can be "/", "-", "." or spaces. A pasted ISO day ("2026-10-19") always works.
 */
export function parseDateText(text: string, today: string, loc: AppLocale = activeLocale()): string | null {
  const t = text.trim();
  if (!t) return "";
  const isoForm = /^(\d{4})-(\d{2})-(\d{2})$/.exec(t);
  if (isoForm) {
    const [y, mo, d] = isoForm.slice(1).map(Number);
    return mo >= 1 && mo <= 12 && d >= 1 && d <= daysIn(y, mo) ? isoOf(y, mo, d) : null;
  }
  const bits = t.split(/[\s/.-]+/).filter(Boolean);
  if (bits.length > 3 || bits.some((b) => !/^\d+$/.test(b))) return null;
  const [ty, tm] = parts(today);
  const mdy = isMDY(loc);
  const day = bits.length > 1 && mdy ? Number(bits[1]) : Number(bits[0]);
  const month = bits.length === 1 ? tm : Number(mdy ? bits[0] : bits[1]);
  let year = bits.length > 2 ? Number(bits[2]) : ty;
  if (bits.length > 2 && bits[2].length <= 2) year += 2000;
  if (bits.length > 2 && bits[2].length === 3) return null;
  if (month < 1 || month > 12 || day < 1 || year < 1 || day > daysIn(year, month)) return null;
  return isoOf(year, month, day);
}

export function shiftDays(iso: string, n: number): string {
  const [y, m, d] = parts(iso);
  const t = new Date(Date.UTC(y, m - 1, d + n));
  return isoOf(t.getUTCFullYear(), t.getUTCMonth() + 1, t.getUTCDate());
}

/** The same day `n` months later (or earlier), kept inside the month (31/01 + 1 month = 28 or 29/02). */
export function shiftMonths(iso: string, n: number): string {
  const [y, m, d] = parts(iso);
  const index = y * 12 + (m - 1) + n;
  const year = Math.floor(index / 12);
  const month = (index % 12) + 1;
  return isoOf(year, month, Math.min(d, daysIn(year, month)));
}

/** ISO days compare as strings. */
export function clampISO(iso: string, min?: string, max?: string): string {
  if (min && iso < min) return min;
  if (max && iso > max) return max;
  return iso;
}

export interface CalendarDay {
  iso: string;
  day: number;
  /** Belongs to a neighbour month. */
  out: boolean;
}

/** Whole weeks, Sunday first. */
export function monthGrid(iso: string): CalendarDay[] {
  const [y, m] = parts(iso);
  const first = isoOf(y, m, 1);
  const lead = new Date(Date.UTC(y, m - 1, 1)).getUTCDay();
  const total = Math.ceil((lead + daysIn(y, m)) / 7) * 7;
  return Array.from({ length: total }, (_, i) => {
    const day = shiftDays(first, i - lead);
    const [, dm, dd] = parts(day);
    return { iso: day, day: dd, out: dm !== m };
  });
}

/** A complete date as typed (dd/mm/aaaa or ISO): the field commits it while typing, like the native input did. */
export function isCompleteDateText(text: string): boolean {
  return /^\s*(\d{1,2}[\s/.-]\d{1,2}[\s/.-]\d{4}|\d{4}-\d{2}-\d{2})\s*$/.test(text);
}
