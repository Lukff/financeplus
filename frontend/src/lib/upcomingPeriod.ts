export const UPCOMING_PERIODS = ["1", "3", "6", "all"] as const;
export type UpcomingPeriod = (typeof UPCOMING_PERIODS)[number];

/**
 * Last date (inclusive, ISO) a period shows, counted from today; null means no limit.
 * A day the target month lacks falls back to that month's last day (31/01 + 1 month → 28/02).
 */
export function upcomingCutoff(today: string, period: UpcomingPeriod): string | null {
  if (period === "all") return null;
  const [y, mo, d] = today.split("-").map(Number);
  const idx = mo - 1 + Number(period);
  const year = y + Math.floor(idx / 12);
  const month = idx % 12;
  const last = new Date(Date.UTC(year, month + 1, 0)).getUTCDate();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${year}-${pad(month + 1)}-${pad(Math.min(d, last))}`;
}

/** Forecasts a period shows; overdue ones (before today) always pass, since they sort first and are dated earlier than any cutoff. */
export function upcomingInPeriod<T extends { date: string }>(
  rows: readonly T[],
  today: string,
  period: UpcomingPeriod,
): T[] {
  const cutoff = upcomingCutoff(today, period);
  return cutoff === null ? [...rows] : rows.filter((r) => r.date <= cutoff);
}
