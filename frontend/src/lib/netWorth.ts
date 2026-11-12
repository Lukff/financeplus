// Pure helpers of the net worth tab of Relatórios (M5-S7): the filter it sends to
// ReportService.NetWorth (the period is the shared one, UX1-S12) and the variation shown under the
// title. No Svelte here so they are cheap to unit test. Money is int64 centavos.

import { formatDate } from "./format";
import { m } from "$lib/paraglide/messages";
import { reportsPath, type ReportFilterState, type ServiceReportFilter } from "./reportFilter";

/** One month of ReportService.NetWorth (reports.NetWorthPoint). */
export interface NetWorthPoint {
  month: string; // YYYY-MM
  date: string; // YYYY-MM-DD the figures are as of (the month end, or today)
  assets: number;
  liabilities: number; // natural: positive when owed
  net: number;
}

export interface NetWorthSeries {
  points: NetWorthPoint[];
}

/** The ReportService filter of the tab: tags never apply, the account filter does. */
export function netWorthServiceFilter(filter: ReportFilterState): ServiceReportFilter {
  return { from: filter.from, to: filter.to, tagIds: [], accountIds: [...filter.accountIds], includeUntagged: false };
}

/** The path of the net worth tab for a filter. The period is the shared one (the old `meses` is gone). */
export function netWorthPath(filter: ReportFilterState): string {
  return reportsPath("patrimonio", filter);
}

export type Direction = "up" | "down" | "flat";

/** A change in centavos with the direction to show next to it (a sign and an arrow, not only color). */
export interface Variation {
  amount: number;
  direction: Direction;
}

export function variationOf(from: number, to: number): Variation {
  const amount = to - from;
  return { amount, direction: amount > 0 ? "up" : amount < 0 ? "down" : "flat" };
}

/**
 * The variation of the last point against the previous month and against the start of the period.
 * Each is null when there is nothing to compare with (a single point).
 */
export function netWorthVariations(points: readonly NetWorthPoint[]): { month: Variation | null; period: Variation | null } {
  if (points.length < 2) return { month: null, period: null };
  const last = points[points.length - 1];
  return { month: variationOf(points[points.length - 2].net, last.net), period: variationOf(points[0].net, last.net) };
}

/** The label of the headline value: "Hoje" when the figures are as of today, otherwise "Em dd/mm/aaaa". */
export function currentValueLabel(date: string, today: string): string {
  return date === today ? m.reports_networth_now() : m.reports_networth_on({ date: formatDate(date) });
}

/** Whether the series says nothing: no points, or every figure is zero. */
export function isEmptySeries(points: readonly NetWorthPoint[]): boolean {
  return points.every((p) => p.assets === 0 && p.liabilities === 0);
}
