// Shapes mirror internal/budget; Go owns the numbers.

import type { TagNode } from "$bindings";
import { formatMonthLong } from "./format";
import { getLocale } from "./paraglide/runtime";
import { findTag, flattenTags } from "./tags";
import { reportsPath, type ReportFilterState } from "./reportFilter";
import { withSpendingState } from "./reportSpending";

/** A budget in force in a month, as BudgetService.ListMonth returns it. month "" is the default. */
export interface BudgetRow {
  id: number;
  month: string;
  tagId: number;
  amount: number;
  accountIds: number[];
  fromDefault: boolean;
}

/** What a create sends (budget.Input). */
export interface BudgetInput {
  month: string;
  tagId: number;
  amount: number;
  accountIds: number[];
}

const MONTH = /^(\d{4})-(0[1-9]|1[0-2])$/;

export const isMonth = (value: string | null | undefined): value is string => !!value && MONTH.test(value);

/** "2026-10-28" -> "2026-10". */
export const monthOf = (isoDate: string) => isoDate.slice(0, 7);

/** Moves a "YYYY-MM" month by whole months (negative goes back). */
export function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split("-").map(Number);
  const index = y * 12 + (m - 1) + delta;
  return `${String(Math.floor(index / 12)).padStart(4, "0")}-${String((index % 12) + 1).padStart(2, "0")}`;
}

/** "2026-10" -> "outubro de 2026". */
export const monthLabel = (month: string) => formatMonthLong(`${month}-01`);

/** The month asked by the URL (`?mes=YYYY-MM`), or the current one when absent or invalid. */
export function parseMonthParam(path: string, today: string): string {
  const query = path.split("?")[1] ?? "";
  const asked = new URLSearchParams(query).get("mes");
  return isMonth(asked) ? asked : monthOf(today);
}

export const budgetsPath = (month: string) => `/planejar?aba=orcamento&mes=${month}`;

/**
 * The tags above a budget's tag that also have a budget in the same list: the child's spending
 * counts in them too ("também conta em <pai>"). Nearest first.
 */
export function alsoCountsIn(row: BudgetRow, rows: readonly BudgetRow[], tree: readonly TagNode[]): TagNode[] {
  const withBudget = new Set(rows.map((r) => r.tagId));
  const out: TagNode[] = [];
  let tag = findTag(tree, row.tagId);
  while (tag && tag.parentId) {
    tag = findTag(tree, tag.parentId);
    if (tag && withBudget.has(tag.id)) out.push(tag);
  }
  return out;
}

/** Rows ordered by tag path (accent and case aside), then by amount, so the list is stable. */
export function sortRows(rows: readonly BudgetRow[], tree: readonly TagNode[]): BudgetRow[] {
  const loc = getLocale();
  const path = new Map(flattenTags(tree).map((f) => [f.tag.id, f.tag.path.toLocaleLowerCase(loc)]));
  return [...rows].sort(
    (a, b) =>
      (path.get(a.tagId) ?? "").localeCompare(path.get(b.tagId) ?? "", loc) || b.amount - a.amount || a.id - b.id,
  );
}

/** Whether a row is a default (changing it changes every month without an exception). */
export const isDefault = (row: Pick<BudgetRow, "month">) => row.month === "";

/** The ids of accounts that can be picked: real ones (asset or liability), not roots or groups. */
export function budgetAccountOptions<A extends { type: string; root: boolean; placeholder: boolean }>(
  accounts: readonly A[],
): A[] {
  return accounts.filter((a) => (a.type === "asset" || a.type === "liability") && !a.root && !a.placeholder);
}

/** "Itaú, Nubank" for the narrowed accounts of a row; "" when the budget counts every account. */
export function accountNames(ids: readonly number[], accounts: readonly { id: number; name: string }[]): string {
  return ids
    .map((id) => accounts.find((a) => a.id === id)?.name ?? "")
    .filter(Boolean)
    .join(", ");
}

/** The state of a budget in the month: within < 80%, near 80% to 100% inclusive, over > 100%. */
export type BudgetState = "within" | "near" | "over";

/** A budget in force in a month with its progress (BudgetService.Progress). */
export interface BudgetItem extends BudgetRow {
  planned: number;
  realized: number;
  /** Negative when the ceiling was exceeded. */
  remaining: number;
  /** Realized over planned, rounded down, never below 0. */
  percent: number;
  state: BudgetState;
  /** Forecast entries still ahead in the current month (centavos); null in any other month. */
  forecastAhead: number | null;
}

export interface BudgetProgress {
  month: string;
  current: boolean;
  items: BudgetItem[];
}

export interface HistoryPoint {
  month: string;
  planned: number;
  realized: number;
  /** False when no budget with the same tag and accounts was in force that month. */
  budgeted: boolean;
}

export interface BudgetHistory {
  tagId: number;
  accountIds: number[];
  points: HistoryPoint[];
}

/** Lengths the history panel offers; 12 is the default. */
export const HISTORY_OPTIONS = [6, 12, 24] as const;
export const DEFAULT_HISTORY = 12;

/** Width (0 to 100) of the filled part of the progress bar: capped at the full track. */
export const barWidth = (item: Pick<BudgetItem, "realized" | "planned">) =>
  item.planned > 0 ? Math.min(100, Math.max(0, (item.realized / item.planned) * 100)) : 0;

/** The amount past the ceiling (positive), or 0 when the budget is not exceeded. */
export const exceededBy = (item: Pick<BudgetItem, "remaining">) => (item.remaining < 0 ? -item.remaining : 0);

/** Items that need attention first: over, then near, then within; inside a state, by tag path. */
const RANK: Record<BudgetState, number> = { over: 0, near: 1, within: 2 };
export function sortItems(items: readonly BudgetItem[], tree: readonly TagNode[]): BudgetItem[] {
  const order = new Map(sortRows(items, tree).map((r, i) => [r.id, i]));
  return [...items].sort((a, b) => RANK[a.state] - RANK[b.state] || (order.get(a.id) ?? 0) - (order.get(b.id) ?? 0));
}

/** How many items are over their ceiling. */
export const overCount = (items: readonly Pick<BudgetItem, "state">[]) =>
  items.filter((i) => i.state === "over").length;

/** The account whose register a budget row opens: the first narrowed one, else the first open real one. */
export function registerAccountFor(
  row: Pick<BudgetRow, "accountIds">,
  accounts: readonly { id: number; type: string; root: boolean; placeholder: boolean; closed: boolean }[],
): number | null {
  if (row.accountIds.length) return row.accountIds[0];
  return (
    accounts.find((a) => (a.type === "asset" || a.type === "liability") && !a.root && !a.placeholder && !a.closed)
      ?.id ?? null
  );
}

/** First and last day of a month, for the `de` and `ate` of the register link. */
export function monthRange(month: string): { from: string; to: string } {
  const [y, m] = month.split("-").map(Number);
  const last = new Date(Date.UTC(y, m, 0)).getUTCDate();
  return { from: `${month}-01`, to: `${month}-${String(last).padStart(2, "0")}` };
}

const sameAccounts = (a: readonly number[], b: readonly number[]) =>
  a.length === b.length && [...a].sort().every((v, i) => v === [...b].sort()[i]);

export interface ConfigRow {
  row: BudgetRow;
  /** The "todo mês" amount of the same tag and accounts, or null when there is none. */
  monthly: number | null;
  /** This month's own amount when the row is an exception ("R$ 500 só em dez"), else null. */
  exception: number | null;
}

/** The rows in force in a month, each with its monthly default and its one-month exception. */
export function configRows(inForce: readonly BudgetRow[], defaults: readonly BudgetRow[]): ConfigRow[] {
  return inForce.map((row) => {
    if (row.month === "") return { row, monthly: row.amount, exception: null };
    const def = defaults.find((d) => d.tagId === row.tagId && sameAccounts(d.accountIds, row.accountIds));
    return { row, monthly: def?.amount ?? null, exception: row.amount };
  });
}

/** What the month's limits add up to: rows whose tag has no budgeted ancestor (a child counts in its parent). */
export function limitsTotal(rows: readonly BudgetRow[], tree: readonly TagNode[]): number {
  return rows.filter((r) => alsoCountsIn(r, rows, tree).length === 0).reduce((acc, r) => acc + r.amount, 0);
}

/**
 * The Gastos report for one budget month: that month as a custom range, opened at `tagId` (0 for
 * every tree) and narrowed to the limit's accounts, where the spending is drawn against the limit.
 */
export function spendingPathFor(month: string, tagId = 0, accountIds: number[] = []): string {
  const [y, mo] = month.split("-").map(Number);
  const last = new Date(Date.UTC(y, mo, 0)).getUTCDate();
  const filter: ReportFilterState = {
    period: "personalizado",
    from: `${month}-01`,
    to: `${month}-${String(last).padStart(2, "0")}`,
    tagIds: [],
    accountIds: [...accountIds],
    includeUntagged: false,
  };
  return withSpendingState(reportsPath("gastos", filter), { node: tagId, trees: [], months: 0, limits: true });
}
