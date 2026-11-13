// An in-memory port of internal/budget (BudgetService), M5-S3: same JSON shapes and the same rules.
// A budget with month "" is the default for every month; one with a month ("YYYY-MM") is an
// exception, and for a month and a tag the exception rows replace the default rows of that tag as a
// whole. Amount > 0; the tag must exist; accounts must be real (asset or liability); two budgets of
// one tag and month value may not have overlapping account sets ("all accounts" = [] overlaps with
// everything); a parent and a child may both have one. A tag or an account used by a budget cannot
// be deleted (the tag and account mocks ask `budgetsUsingTag` / `budgetsUsingAccount`). "Mudar só
// neste mês" copies every default row of the tag to the month, so the rows not touched keep counting.
//
// Progress (M5-S4): realized comes from the report mock (posted Expenses splits of the tag subtree,
// natural sign, account narrowing); states are within < 80%, near 80% to 100% (inclusive), over >
// 100%; the current month (the month of today) also carries forecastAhead, the forecast entries of
// the subtree dated after today, which never enter realized. History zero-fills the months and
// matches the budget by tag and account set. Tests set the clock with window.__mockToday.

import type { MockAccount, MockTx } from "./accounts";
import type { MockTag } from "./tags";

interface Deps {
  ledgerId: () => string | null;
  /** The ids of every tag of the open ledger. */
  tagIds: () => Promise<number[]>;
  /** The ids of the real (asset or liability) accounts of the open ledger. */
  accountIds: () => Promise<number[]>;
  /** The report mock's SpendingByMonth (posted Expenses splits); absent means nothing was spent. */
  spendingByMonth?: (f: { from: string; to: string; tagIds: number[]; accountIds: number[] }) => Promise<{ months: { month: string; amount: number }[] }>;
  /** The forecast entries, the accounts and the tags, for the "previstos" line. */
  forecasts?: () => MockTx[];
  accounts?: () => MockAccount[];
  tags?: () => MockTag[];
  /** The machine's local date; defaults to window.__mockToday, then the real clock. */
  today?: () => string;
}

interface StoredBudget {
  id: number;
  month: string;
  tagId: number;
  amount: number;
  accountIds: number[];
}

interface BudgetInput {
  month?: string;
  tagId?: number;
  amount?: number;
  accountIds?: number[] | null;
}

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

const byLedger = new Map<string, StoredBudget[]>();
let nextId = 1;

function budgetsOf(ledger: string): StoredBudget[] {
  let list = byLedger.get(ledger);
  if (!list) byLedger.set(ledger, (list = []));
  return list;
}

/** How many budgets (default and exceptions) use the tag (the tag mock refuses to delete it). */
export function budgetsUsingTag(ledger: string | null, tagId: number): number {
  return ledger ? budgetsOf(ledger).filter((b) => b.tagId === tagId).length : 0;
}

/** How many budgets are narrowed to the account. */
export function budgetsUsingAccount(ledger: string | null, accountId: number): number {
  return ledger ? budgetsOf(ledger).filter((b) => b.accountIds.includes(accountId)).length : 0;
}

const uniqueSorted = (ids: readonly number[] | null | undefined) => [...new Set(ids ?? [])].sort((a, b) => a - b);

export function validMonth(s: string): boolean {
  const match = /^(\d{4})-(\d{2})$/.exec(s);
  if (!match) return false;
  const year = Number(match[1]);
  const month = Number(match[2]);
  return year >= 1900 && month >= 1 && month <= 12;
}

/** True when two account sets share an account; an empty set is every account. */
export function overlap(a: readonly number[], b: readonly number[]): boolean {
  return a.length === 0 || b.length === 0 || a.some((id) => b.includes(id));
}

/** The budgets in force in a month: exception rows replace the default rows of their tag. */
export function effective(all: readonly StoredBudget[], month: string) {
  const hasException = new Set(all.filter((b) => b.month === month).map((b) => b.tagId));
  return all
    .filter((b) => b.month === month || (b.month === "" && !hasException.has(b.tagId)))
    .map((b) => ({ ...b, fromDefault: b.month === "" }));
}

/** within < 80%, near from 80% up to and including 100%, over above 100%, on exact integers. */
export function stateOf(realized: number, planned: number): "within" | "near" | "over" {
  if (realized * 100 > planned * 100) return "over";
  return realized * 100 >= planned * 80 ? "near" : "within";
}

export const percentOf = (realized: number, planned: number) => (planned <= 0 || realized <= 0 ? 0 : Math.floor((realized * 100) / planned));

const sameSet = (a: readonly number[], b: readonly number[]) => {
  const x = uniqueSorted(a);
  const y = uniqueSorted(b);
  return x.length === y.length && x.every((id, i) => id === y[i]);
};

const lastDay = (month: string) => `${month}-${String(new Date(Date.UTC(+month.slice(0, 4), +month.slice(5, 7), 0)).getUTCDate()).padStart(2, "0")}`;

function addMonths(month: string, delta: number): string {
  const index = +month.slice(0, 4) * 12 + (+month.slice(5, 7) - 1) + delta;
  return `${String(Math.floor(index / 12)).padStart(4, "0")}-${String((index % 12) + 1).padStart(2, "0")}`;
}

/**
 * The forecast entries of the tag's subtree dated in [from, to], narrowed to the accounts (a
 * transaction must have a split on one of them or on a descendant). Expenses splits, natural sign.
 */
export function forecastSum(
  entries: readonly MockTx[],
  accounts: readonly MockAccount[],
  tags: readonly MockTag[],
  scope: { from: string; to: string; tagId: number; accountIds: readonly number[] },
): number {
  const grow = <T extends { id: number; parentId: number }>(items: readonly T[], seeds: readonly number[]) => {
    const out = new Set(seeds);
    for (let grown = true; grown; ) {
      grown = false;
      for (const i of items) if (out.has(i.parentId) && !out.has(i.id)) (out.add(i.id), (grown = true));
    }
    return out;
  };
  const tagSet = grow(tags, [scope.tagId]);
  const accountSet = scope.accountIds.length ? grow(accounts, scope.accountIds) : null;
  let total = 0;
  for (const tx of entries) {
    if (!tx.forecast || tx.date < scope.from || tx.date > scope.to) continue;
    if (accountSet && !tx.splits.some((s) => accountSet.has(s.accountId))) continue;
    for (const s of tx.splits) {
      if (accounts.find((a) => a.id === s.accountId)?.type === "expense" && s.tagIds.some((id) => tagSet.has(id))) total += s.raw;
    }
  }
  return total;
}

export function createBudgetBackend(deps: Deps) {
  const todayIso = () => {
    if (deps.today) return deps.today();
    const override = (globalThis as { __mockToday?: string }).__mockToday;
    if (override) return override;
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  };

  async function spentByMonth(from: string, to: string, tagId: number, accountIds: number[]): Promise<Map<string, number>> {
    const out = new Map<string, number>();
    if (!deps.spendingByMonth) return out;
    const res = await deps.spendingByMonth({ from, to, tagIds: [tagId], accountIds });
    for (const r of res.months) out.set(r.month, r.amount);
    return out;
  }

  function store(): StoredBudget[] {
    const id = deps.ledgerId();
    if (!id) fail("no_ledger_open");
    return budgetsOf(id);
  }

  function find(list: StoredBudget[], id: number): StoredBudget {
    const found = list.find((b) => b.id === id);
    if (!found) fail("budget_not_found", { budget_id: id });
    return found;
  }

  /** Validates the fields and returns the cleaned account ids; exceptId is the budget being updated. */
  async function validate(list: StoredBudget[], month: string, tagId: number, amount: number, accountIds: readonly number[] | null | undefined, exceptId: number) {
    if (month !== "" && !validMonth(month)) fail("budget_month_invalid", { month });
    if (!(amount > 0)) fail("budget_amount_invalid");
    if (!(await deps.tagIds()).includes(tagId)) fail("budget_tag_invalid", { tag_id: tagId });
    const accounts = uniqueSorted(accountIds);
    if (accounts.length) {
      const known = await deps.accountIds();
      for (const id of accounts) if (!known.includes(id)) fail("budget_account_invalid", { account_id: id });
    }
    const clash = list.find((o) => o.id !== exceptId && o.tagId === tagId && o.month === month && overlap(o.accountIds, accounts));
    if (clash) fail("budget_duplicate", { budget_id: clash.id });
    return accounts;
  }

  const service = {
    ListMonth: (month: string) => {
      const list = store();
      if (!validMonth(month)) fail("budget_month_invalid", { month });
      return ok(effective(list, month));
    },

    ListDefaults: () => ok(effective(store(), "")),

    Create: async (input: BudgetInput) => {
      const list = store();
      const month = input.month ?? "";
      const tagId = input.tagId ?? 0;
      const amount = input.amount ?? 0;
      const accountIds = await validate(list, month, tagId, amount, input.accountIds, 0);
      const row: StoredBudget = { id: nextId++, month, tagId, amount, accountIds };
      list.push(row);
      return row.id;
    },

    Update: async (id: number, change: BudgetInput) => {
      const list = store();
      const row = find(list, id);
      const tagId = change.tagId ?? 0;
      const amount = change.amount ?? 0;
      const accountIds = await validate(list, row.month, tagId, amount, change.accountIds, id);
      Object.assign(row, { tagId, amount, accountIds });
    },

    Delete: (id: number) => {
      const list = store();
      find(list, id);
      byLedger.set(deps.ledgerId()!, list.filter((b) => b.id !== id));
      return ok(undefined);
    },

    CreateException: (defaultId: number, month: string) => {
      const list = store();
      if (!validMonth(month)) fail("budget_month_invalid", { month });
      const d = find(list, defaultId);
      if (d.month !== "") fail("budget_not_default");
      if (list.some((b) => b.tagId === d.tagId && b.month === month)) fail("budget_exception_exists", { tag_id: d.tagId, month });
      const ids: number[] = [];
      let id = 0;
      for (const b of list.filter((x) => x.tagId === d.tagId && x.month === "")) {
        const copy: StoredBudget = { id: nextId++, month, tagId: b.tagId, amount: b.amount, accountIds: [...b.accountIds] };
        ids.push(copy.id);
        if (b.id === defaultId) id = copy.id;
        list.push(copy);
      }
      return ok({ id, ids });
    },

    Progress: async (month: string) => {
      const list = store();
      if (!validMonth(month)) fail("budget_month_invalid", { month });
      const today = todayIso();
      const current = today.slice(0, 7) === month;
      const items = [];
      for (const row of effective(list, month)) {
        const realized = (await spentByMonth(`${month}-01`, lastDay(month), row.tagId, row.accountIds)).get(month) ?? 0;
        let forecastAhead: number | null = null;
        if (current) {
          const after = new Date(Date.parse(`${today}T00:00:00Z`) + 86_400_000).toISOString().slice(0, 10);
          forecastAhead = forecastSum(deps.forecasts?.() ?? [], deps.accounts?.() ?? [], deps.tags?.() ?? [], {
            from: after, to: lastDay(month), tagId: row.tagId, accountIds: row.accountIds,
          });
        }
        items.push({
          ...row, planned: row.amount, realized, remaining: row.amount - realized,
          percent: percentOf(realized, row.amount), state: stateOf(realized, row.amount), forecastAhead,
        });
      }
      return ok({ month, current, items });
    },

    History: async (budgetId: number, months: number) => {
      const list = store();
      const b = find(list, budgetId);
      const n = !months ? 12 : months;
      if (!Number.isInteger(n) || n < 1 || n > 60) fail("budget_history_months_invalid", { months });
      const last = todayIso().slice(0, 7);
      const first = addMonths(last, -(n - 1));
      const spent = await spentByMonth(`${first}-01`, lastDay(last), b.tagId, b.accountIds);
      const points = [];
      for (let i = 0; i < n; i++) {
        const month = addMonths(first, i);
        const hit = effective(list, month).find((r) => r.tagId === b.tagId && sameSet(r.accountIds, b.accountIds));
        points.push({ month, planned: hit?.amount ?? 0, realized: spent.get(month) ?? 0, budgeted: !!hit });
      }
      return ok({ tagId: b.tagId, accountIds: uniqueSorted(b.accountIds), points });
    },

    LimitsByMonth: async (tagId: number, accountIds: number[] | null, first: string, last: string) => {
      const list = store();
      for (const m of [first, last]) if (!validMonth(m)) fail("budget_month_invalid", { month: m });
      const out = [];
      for (let m = first; m <= last; m = addMonths(m, 1)) {
        if (out.length >= 60) fail("budget_history_months_invalid", { months: out.length + 1 });
        const hit = effective(list, m).find((r) => r.tagId === tagId && sameSet(r.accountIds, accountIds ?? []));
        out.push({ month: m, planned: hit?.amount ?? 0, budgeted: !!hit });
      }
      return ok(out);
    },

    OverCount: async () => {
      const list = store();
      const month = todayIso().slice(0, 7);
      let count = 0;
      for (const row of effective(list, month)) {
        const realized = (await spentByMonth(`${month}-01`, lastDay(month), row.tagId, row.accountIds)).get(month) ?? 0;
        if (stateOf(realized, row.amount) === "over") count++;
      }
      return ok(count);
    },
  };

  return { service };
}
