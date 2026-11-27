// Limits are monthly, so rows only show one when the period is a single calendar month (BudgetService.Progress).

import type { TagNode } from "$bindings";
import type { BudgetItem } from "./budgets";
import { getLocale } from "./paraglide/runtime";
import { findTag } from "./tags";
import { spendStatus } from "./spendRow";

/** "YYYY-MM" when `from`..`to` is one calendar month (from its first day, up to any day of it), else null. */
export function singleMonth(from: string, to: string): string | null {
  if (!/^\d{4}-\d{2}-01$/.test(from) || from.slice(0, 7) !== to.slice(0, 7)) return null;
  return from.slice(0, 7);
}

export interface TagLimit {
  tagId: number;
  /** The limit (centavos). */
  planned: number;
  /** Spending counted by the budget (Go), used for subtag rows. */
  realized: number;
  /** The budget row, to edit it. */
  item: BudgetItem;
}

export const sameAccounts = (a: readonly number[], b: readonly number[]) => {
  const x = [...new Set(a)].sort((p, q) => p - q);
  const y = [...new Set(b)].sort((p, q) => p - q);
  return x.length === y.length && x.every((v, i) => v === y[i]);
};

/**
 * One limit per tag: the budget over exactly the accounts the report shows (no account filter = a
 * budget over every account). A budget over other accounts limits other spending, so it is left out
 * here and announced by `otherLimits`.
 */
export function limitsByTag(items: readonly BudgetItem[], accountIds: readonly number[] = []): Map<number, TagLimit> {
  const out = new Map<number, TagLimit>();
  for (const item of items) {
    if (out.has(item.tagId) || !sameAccounts(item.accountIds, accountIds)) continue;
    out.set(item.tagId, { tagId: item.tagId, planned: item.planned, realized: item.realized, item });
  }
  return out;
}

/** The tag's budgets over another account set than the one shown (for "Limite só em …"); first one only. */
export function otherLimit<B extends { tagId: number; accountIds: number[]; amount: number }>(
  budgets: readonly B[],
  tagId: number,
  accountIds: readonly number[],
): B | null {
  if (budgets.some((b) => b.tagId === tagId && sameAccounts(b.accountIds, accountIds))) return null;
  return budgets.find((b) => b.tagId === tagId) ?? null;
}

/** The tags under `parentId` (any depth) that have their own limit, in tree order. */
export function subLimits(
  parentId: number,
  tree: readonly TagNode[],
  limits: ReadonlyMap<number, TagLimit>,
): { tag: TagNode; limit: TagLimit }[] {
  const out: { tag: TagNode; limit: TagLimit }[] = [];
  const walk = (nodes: readonly TagNode[] | null | undefined) => {
    for (const n of nodes ?? []) {
      const limit = limits.get(n.id);
      if (limit) out.push({ tag: n, limit });
      walk(n.children);
    }
  };
  walk(findTag(tree, parentId)?.children);
  return out;
}

export interface HomeSpendRow {
  key: string;
  label: string;
  value: number;
  limit: number | null;
  color?: string;
}

/**
 * The rows of the Início card: every tag with a limit (over, near, within, using the budget's own
 * realized amount), then the largest top-level tags without a limit (`top` at most), minus the
 * `hidden` roots.
 * `bars` are the top-level rows of SpendingByTag (keys `tag:<id>`); other keys are left out.
 */
export function homeSpending(
  bars: readonly { key: string; label: string; value: number; color?: string }[],
  limits: ReadonlyMap<number, TagLimit>,
  nameOf: (tagId: number) => string,
  colorOf: (tagId: number) => string | undefined,
  top = 4,
  hidden: ReadonlySet<number> = new Set(),
): { limited: HomeSpendRow[]; plain: HomeSpendRow[] } {
  const rank = (r: HomeSpendRow) => {
    const s = spendStatus(r.value, r.limit, 0).state;
    return s === "over" ? 0 : s === "near" ? 1 : 2;
  };
  const limited = [...limits.values()]
    .map((l) => ({
      key: `tag:${l.tagId}`,
      label: nameOf(l.tagId),
      value: l.realized,
      limit: l.planned,
      color: colorOf(l.tagId),
    }))
    .sort(
      (a, b) =>
        rank(a) - rank(b) || b.value / b.limit - a.value / a.limit || a.label.localeCompare(b.label, getLocale()),
    );
  const plain = bars
    .filter(
      (b) =>
        b.key.startsWith("tag:") &&
        !limits.has(Number(b.key.slice(4))) &&
        !hidden.has(Number(b.key.slice(4))) &&
        b.value > 0,
    )
    .sort((a, b) => b.value - a.value)
    .slice(0, top)
    .map((b) => ({ key: b.key, label: b.label, value: b.value, limit: null, color: b.color }));
  return { limited, plain };
}

/** The tree roots without a limit of their own, in tree order: the ones the user may hide on the Início card. */
export function treesWithoutBudget(
  tree: readonly TagNode[],
  limits: ReadonlyMap<number, TagLimit>,
): { id: number; name: string }[] {
  return tree.filter((root) => !limits.has(root.id)).map((root) => ({ id: root.id, name: root.name }));
}

/** The stored hidden ids that are still roots of the tree; deleted or moved tags are ignored. */
export function hiddenRoots(tree: readonly TagNode[], ids: readonly number[]): Set<number> {
  const roots = new Set(tree.map((root) => root.id));
  return new Set(ids.filter((id) => roots.has(id)));
}
