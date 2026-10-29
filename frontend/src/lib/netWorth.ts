// Pure helpers of the net worth tab of Relatórios (M5-S7): the tab-local range selector kept in the
// URL (`meses=6|12|24|todos`), the filter it produces for ReportService.NetWorth and the variation
// shown under the title. No Svelte here so they are cheap to unit test. Money is int64 centavos.

import { reportsPath, type ReportFilterState, type ServiceReportFilter } from "./reportFilter";

/** The "últimos N meses" options of the tab; "todos" runs from the first movement of the ledger. */
export type NetWorthMonths = 6 | 12 | 24 | "todos";
export const netWorthMonthsOptions: readonly NetWorthMonths[] = [6, 12, 24, "todos"];
export const defaultNetWorthMonths: NetWorthMonths = 12;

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

const pad = (n: number) => String(n).padStart(2, "0");

/** First day of the month that is `back` months before the one of `date` (YYYY-MM-DD). */
function monthStartBack(date: string, back: number): string {
  const index = Number(date.slice(0, 4)) * 12 + (Number(date.slice(5, 7)) - 1) - back;
  return `${String(Math.floor(index / 12)).padStart(4, "0")}-${pad((index % 12) + 1)}-01`;
}

/** Reads `meses` from a hash path (or its query); null when absent or not one of the options. */
export function parseMonths(path: string): NetWorthMonths | null {
  const query = path.includes("?") ? path.slice(path.indexOf("?") + 1) : "";
  const value = new URLSearchParams(query).get("meses");
  if (value === "todos") return "todos";
  return value === "6" ? 6 : value === "12" ? 12 : value === "24" ? 24 : null;
}

/**
 * The option that is selected on screen: the one in the URL, else the one the period shortcut of
 * the filter bar amounts to (6 or 12 months), else none (a custom range or another shortcut).
 */
export function activeMonths(filter: ReportFilterState, meses: NetWorthMonths | null): NetWorthMonths | null {
  if (meses) return meses;
  if (filter.period === "6-meses") return 6;
  if (filter.period === "12-meses") return 12;
  return null;
}

/**
 * The range the tab asks for. A `meses` choice overrides the start of the filter: N whole months
 * ending in the month of the filter's end; "todos" has no start (empty `from`: since the first
 * movement). Without it the filter's own range is used.
 */
export function netWorthRange(filter: ReportFilterState, meses: NetWorthMonths | null): { from: string; to: string } {
  if (meses === "todos") return { from: "", to: filter.to };
  if (meses) return { from: monthStartBack(filter.to, meses - 1), to: filter.to };
  return { from: filter.from, to: filter.to };
}

/** The ReportService filter of the tab: tags never apply, the account filter does. */
export function netWorthServiceFilter(filter: ReportFilterState, meses: NetWorthMonths | null): ServiceReportFilter {
  const { from, to } = netWorthRange(filter, meses);
  return { from, to, tagIds: [], accountIds: [...filter.accountIds], includeUntagged: false };
}

/** Sets (or, with null, removes) `meses` on a hash path, leaving the rest of the query alone. */
export function withMeses(path: string, meses: NetWorthMonths | null): string {
  const at = path.indexOf("?");
  const base = at < 0 ? path : path.slice(0, at);
  const params = new URLSearchParams(at < 0 ? "" : path.slice(at + 1));
  params.delete("meses");
  if (meses) params.set("meses", String(meses));
  const query = params.toString();
  return query ? `${base}?${query}` : base;
}

/** The path of the net worth tab for a filter and a range choice. */
export function netWorthPath(filter: ReportFilterState, meses: NetWorthMonths | null): string {
  return withMeses(reportsPath("patrimonio", filter), meses);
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

/** Whether the series says nothing: no points, or every figure is zero. */
export function isEmptySeries(points: readonly NetWorthPoint[]): boolean {
  return points.every((p) => p.assets === 0 && p.liabilities === 0);
}
