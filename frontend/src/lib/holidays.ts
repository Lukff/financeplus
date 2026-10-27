// The Brazilian national holidays, computed like internal/schedule/holidays does; the mock bindings
// use this, the real app gets the list from the Go core. Dates are YYYY-MM-DD.

import { m } from "$lib/paraglide/messages";

/** Easter Sunday of a year (Gregorian calendar, the anonymous algorithm of Meeus, Jones and Butcher). */
export function easter(year: number): string {
  const a = year % 19;
  const b = Math.floor(year / 100);
  const c = year % 100;
  const d = Math.floor(b / 4);
  const e = b % 4;
  const f = Math.floor((b + 8) / 25);
  const g = Math.floor((b - f + 1) / 3);
  const h = (19 * a + b - d - g + 15) % 30;
  const i = Math.floor(c / 4);
  const k = c % 4;
  const l = (32 + 2 * e + 2 * i - h - k) % 7;
  const mm = Math.floor((a + 11 * h + 22 * l) / 451);
  const month = Math.floor((h + l - 7 * mm + 114) / 31);
  const day = ((h + l - 7 * mm + 114) % 31) + 1;
  return iso(year, month, day);
}

const pad = (n: number) => String(n).padStart(2, "0");

function iso(year: number, month: number, day: number): string {
  return `${year}-${pad(month)}-${pad(day)}`;
}

function shift(date: string, days: number): string {
  const [y, mo, d] = date.split("-").map(Number);
  const out = new Date(Date.UTC(y, mo - 1, d + days));
  return iso(out.getUTCFullYear(), out.getUTCMonth() + 1, out.getUTCDate());
}

export interface NationalHoliday {
  date: string;
  key: string;
  optional: boolean;
}

/** The national holidays of a year by date, with Carnival Monday and Tuesday marked optional. */
export function national(year: number): NationalHoliday[] {
  const e = easter(year);
  const list: NationalHoliday[] = [
    { date: iso(year, 1, 1), key: "new_year", optional: false },
    { date: shift(e, -2), key: "good_friday", optional: false },
    { date: iso(year, 4, 21), key: "tiradentes", optional: false },
    { date: iso(year, 5, 1), key: "labor_day", optional: false },
    { date: shift(e, 60), key: "corpus_christi", optional: false },
    { date: iso(year, 9, 7), key: "independence", optional: false },
    { date: iso(year, 10, 12), key: "our_lady", optional: false },
    { date: iso(year, 11, 2), key: "all_souls", optional: false },
    { date: iso(year, 11, 15), key: "republic", optional: false },
    { date: iso(year, 12, 25), key: "christmas", optional: false },
    { date: shift(e, -48), key: "carnival_monday", optional: true },
    { date: shift(e, -47), key: "carnival_tuesday", optional: true },
  ];
  if (year >= 2024) list.push({ date: iso(year, 11, 20), key: "black_awareness", optional: false });
  return list.sort((x, y) => x.date.localeCompare(y.date));
}

const names: Record<string, () => string> = {
  new_year: () => m.holiday_new_year(),
  good_friday: () => m.holiday_good_friday(),
  tiradentes: () => m.holiday_tiradentes(),
  labor_day: () => m.holiday_labor_day(),
  corpus_christi: () => m.holiday_corpus_christi(),
  independence: () => m.holiday_independence(),
  our_lady: () => m.holiday_our_lady(),
  all_souls: () => m.holiday_all_souls(),
  republic: () => m.holiday_republic(),
  christmas: () => m.holiday_christmas(),
  black_awareness: () => m.holiday_black_awareness(),
  carnival_monday: () => m.holiday_carnival_monday(),
  carnival_tuesday: () => m.holiday_carnival_tuesday(),
};

/** The PT-BR name of a national holiday by its key. */
export function holidayName(key: string): string {
  return names[key]?.() ?? key;
}

export interface HolidayCalendar {
  carnival: boolean;
  /** The holidays the user added: a yearly one counts on its month and day every year. */
  user: { date: string; yearly: boolean }[];
}

export function isHoliday(cal: HolidayCalendar, date: string): boolean {
  const year = Number(date.slice(0, 4));
  if (national(year).some((h) => h.date === date && (!h.optional || cal.carnival))) return true;
  return cal.user.some((u) => u.date === date || (u.yearly && u.date.slice(5) === date.slice(5)));
}

export function isBusinessDay(cal: HolidayCalendar, date: string): boolean {
  const [y, mo, d] = date.split("-").map(Number);
  const weekday = new Date(Date.UTC(y, mo - 1, d)).getUTCDay();
  return weekday !== 0 && weekday !== 6 && !isHoliday(cal, date);
}

/** The date a nominal date lands on: itself, or the nearest business day before or after it. */
export function adjustDate(cal: HolidayCalendar, nominal: string, mode: "none" | "previous" | "next"): string {
  if (mode === "none") return nominal;
  const step = mode === "next" ? 1 : -1;
  let date = nominal;
  for (let i = 0; i < 60 && !isBusinessDay(cal, date); i++) date = shift(date, step);
  return date;
}
