// Where a scheduled date lands when it falls on a weekend, like internal/schedule/businessday: the
// mock bindings use this, the real app gets the dates from the Go core. Holidays are not considered.
// Dates are YYYY-MM-DD.

export type Adjust = "none" | "previous" | "next";

const pad = (n: number) => String(n).padStart(2, "0");

function shift(date: string, days: number): string {
  const [y, mo, d] = date.split("-").map(Number);
  const out = new Date(Date.UTC(y, mo - 1, d + days));
  return `${out.getUTCFullYear()}-${pad(out.getUTCMonth() + 1)}-${pad(out.getUTCDate())}`;
}

/** True for a date that is not a Saturday or a Sunday. */
export function isBusinessDay(date: string): boolean {
  const [y, mo, d] = date.split("-").map(Number);
  const weekday = new Date(Date.UTC(y, mo - 1, d)).getUTCDay();
  return weekday !== 0 && weekday !== 6;
}

/** The date a nominal date lands on: itself, or the nearest business day before or after it. */
export function adjustDate(nominal: string, mode: Adjust): string {
  if (mode === "none") return nominal;
  const step = mode === "next" ? 1 : -1;
  let date = nominal;
  while (!isBusinessDay(date)) date = shift(date, step);
  return date;
}
