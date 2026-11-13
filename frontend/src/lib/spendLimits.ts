// Which limit goes on which spending row (UX3-S2 and S4). Limits are monthly, so rows only show one
// when the period is a single calendar month; the numbers come from BudgetService.Progress.

import type { TagNode } from "$bindings";
import type { BudgetItem } from "./budgets";
import { findTag } from "./tags";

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

/** One limit per tag: the budget over every account wins over one narrowed to some accounts. */
export function limitsByTag(items: readonly BudgetItem[]): Map<number, TagLimit> {
  const out = new Map<number, TagLimit>();
  for (const item of items) {
    const known = out.get(item.tagId);
    if (known && (known.item.accountIds.length === 0 || item.accountIds.length > 0)) continue;
    out.set(item.tagId, { tagId: item.tagId, planned: item.planned, realized: item.realized, item });
  }
  return out;
}

/** The tags under `parentId` (any depth) that have their own limit, in tree order. */
export function subLimits(parentId: number, tree: readonly TagNode[], limits: ReadonlyMap<number, TagLimit>): { tag: TagNode; limit: TagLimit }[] {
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
