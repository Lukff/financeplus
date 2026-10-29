// An in-memory port of internal/budget (BudgetService), M5-S3: same JSON shapes and the same rules.
// A budget with month "" is the default for every month; one with a month ("YYYY-MM") is an
// exception, and for a month and a tag the exception rows replace the default rows of that tag as a
// whole. Amount > 0; the tag must exist; accounts must be real (asset or liability); two budgets of
// one tag and month value may not have overlapping account sets ("all accounts" = [] overlaps with
// everything); a parent and a child may both have one. A tag or an account used by a budget cannot
// be deleted (the tag and account mocks ask `budgetsUsingTag` / `budgetsUsingAccount`). "Mudar só
// neste mês" copies every default row of the tag to the month, so the rows not touched keep counting.

interface Deps {
  ledgerId: () => string | null;
  /** The ids of every tag of the open ledger. */
  tagIds: () => Promise<number[]>;
  /** The ids of the real (asset or liability) accounts of the open ledger. */
  accountIds: () => Promise<number[]>;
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

export function createBudgetBackend(deps: Deps) {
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
  };

  return { service };
}
