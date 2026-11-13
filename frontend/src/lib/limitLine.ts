// The limit line of "Mês a mês" (UX3-S3): when one tag is shown, each month carries the limit in
// force that month (BudgetService.LimitsByMonth), and the months whose spending passed their own
// limit are counted. Money is int64 centavos.

import type { ChartCategory, ChartTable } from "./charts/chartData";
import { formatBRL } from "./format";
import { UNTAGGED_KEY } from "./reportSpending";

export interface MonthLimit {
  month: string;
  planned: number;
  budgeted: boolean;
}

/** The tag whose limit the chart draws: the node opened, else the only tree or tag filtered; null when several. */
export function limitTagOf(node: number, onlyRoots: readonly number[], filterTags: readonly number[]): number | null {
  if (node > 0) return node;
  if (onlyRoots.length === 1) return onlyRoots[0];
  if (onlyRoots.length === 0 && filterTags.length === 1) return filterTags[0];
  return null;
}

/** The limit of each category ("YYYY-MM" keys), null in a month without one. */
export function limitsFor(categories: readonly ChartCategory[], limits: readonly MonthLimit[]): (number | null)[] {
  const byMonth = new Map(limits.filter((l) => l.budgeted).map((l) => [l.month, l.planned]));
  return categories.map((c) => byMonth.get(c.key) ?? null);
}

/** What the tag spent in a category: every series but "Sem tags". */
export const categoryTotal = (c: ChartCategory) => Object.entries(c.values).reduce((acc, [k, v]) => (k === UNTAGGED_KEY ? acc : acc + v), 0);

/** Which categories passed their own limit; `months` counts the categories that had a limit. */
export function overMonths(categories: readonly ChartCategory[], limits: readonly (number | null)[]): { over: boolean[]; months: number; count: number } {
  const over = categories.map((c, i) => limits[i] != null && categoryTotal(c) > (limits[i] as number));
  return { over, months: limits.filter((l) => l != null).length, count: over.filter(Boolean).length };
}

/** Adds the "Limite" column (empty where there was none) to a chart table. */
export function withLimitColumn(table: ChartTable, limits: readonly (number | null)[], header: string): ChartTable {
  return {
    columns: [...table.columns, header],
    rows: table.rows.map((r, i) => ({ ...r, cells: [...r.cells, limits[i] == null ? "" : formatBRL(limits[i] as number)] })),
  };
}

/** The SVG path of the step line: one level per month with a limit, a vertical step between neighbours, a gap where there is none. */
export function stepPath(points: readonly ({ x0: number; x1: number; y: number } | null)[]): string {
  let d = "";
  let prev: { x1: number; y: number } | null = null;
  for (const p of points) {
    if (!p) {
      prev = null;
      continue;
    }
    d += prev ? ` L${p.x0},${prev.y} L${p.x0},${p.y}` : `${d ? " " : ""}M${p.x0},${p.y}`;
    d += ` L${p.x1},${p.y}`;
    prev = p;
  }
  return d;
}
