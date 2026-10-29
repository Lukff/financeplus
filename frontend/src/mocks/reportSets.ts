// An in-memory port of internal/reportsets (ReportFilterService), M5-S10: same JSON shapes and the
// same rules. A set belongs to one tab; stores a period shortcut (a custom range is never stored,
// the result says periodSaved false), tags (none on the net worth tab) and accounts; the name is 1
// to 60 characters and unique per tab ignoring case and accents; at most one default per tab
// (moving it is one write, marking the current default again changes nothing); an update
// overwrites tags, accounts and period; a tag or account used by a set cannot be deleted (the tag
// and account mocks ask `filterSetsUsingTag` / `filterSetsUsingAccount`). The tag and account
// existence checks go through the services the screens use, so they follow the open ledger.

interface Deps {
  ledgerId: () => string | null;
  /** The ids of every tag of the open ledger. */
  tagIds: () => Promise<number[]>;
  /** The ids of the real (asset or liability) accounts of the open ledger. */
  accountIds: () => Promise<number[]>;
}

interface StoredSet {
  id: number;
  tab: string;
  name: string;
  period: string;
  tagIds: number[];
  accountIds: number[];
  isDefault: boolean;
}

interface FilterInput {
  period?: string;
  tagIds?: number[] | null;
  accountIds?: number[] | null;
}

const TABS = ["gastos", "comparar", "patrimonio", "caixa"];
const PERIODS = ["este-mes", "mes-passado", "3-meses", "6-meses", "12-meses", "este-ano"];
const MAX_NAME = 60;

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

const fold = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/\s+/g, " ").trim();

const byLedger = new Map<string, StoredSet[]>();
let nextId = 1;

function setsOf(ledger: string): StoredSet[] {
  let list = byLedger.get(ledger);
  if (!list) byLedger.set(ledger, (list = []));
  return list;
}

/** How many saved sets use the tag (the tag mock refuses to delete it while this is above zero). */
export function filterSetsUsingTag(ledger: string | null, tagId: number): number {
  return ledger ? setsOf(ledger).filter((s) => s.tagIds.includes(tagId)).length : 0;
}

/** How many saved sets use the account. */
export function filterSetsUsingAccount(ledger: string | null, accountId: number): number {
  return ledger ? setsOf(ledger).filter((s) => s.accountIds.includes(accountId)).length : 0;
}

const uniqueSorted = (ids: readonly number[] | null | undefined) => [...new Set(ids ?? [])].sort((a, b) => a - b);

export function createReportSetBackend(deps: Deps) {
  function store(): StoredSet[] {
    const id = deps.ledgerId();
    if (!id) fail("no_ledger_open");
    return setsOf(id);
  }

  const checkTab = (tab: string) => {
    if (!TABS.includes(tab)) fail("filter_set_tab_unknown", { tab });
  };

  function cleanName(name: string): string {
    const n = name.trim();
    if (!n || [...n].length > MAX_NAME) fail("filter_set_name_invalid", { max: MAX_NAME });
    return n;
  }

  function checkName(list: StoredSet[], tab: string, name: string, exceptId = 0) {
    if (list.some((s) => s.tab === tab && s.id !== exceptId && fold(s.name) === fold(name))) fail("filter_set_name_duplicate");
  }

  async function normalize(tab: string, f: FilterInput) {
    const period = f.period ?? "";
    if (period && period !== "personalizado" && !PERIODS.includes(period)) fail("filter_set_period_unknown", { period });
    const stored = PERIODS.includes(period) ? period : "";
    const tagIds = tab === "patrimonio" ? [] : uniqueSorted(f.tagIds);
    const accountIds = uniqueSorted(f.accountIds);
    if (tagIds.length) {
      const known = await deps.tagIds();
      for (const id of tagIds) if (!known.includes(id)) fail("report_filter_unknown_tag", { tag_id: id });
    }
    if (accountIds.length) {
      const known = await deps.accountIds();
      for (const id of accountIds) if (!known.includes(id)) fail("report_filter_unknown_account", { account_id: id });
    }
    if (!stored && !tagIds.length && !accountIds.length) fail("filter_set_empty");
    return { period: stored, tagIds, accountIds };
  }

  function find(list: StoredSet[], id: number): StoredSet {
    const found = list.find((s) => s.id === id);
    if (!found) fail("filter_set_not_found", { set_id: id });
    return found;
  }

  const service = {
    List: (tab: string) => {
      checkTab(tab);
      const rows = store()
        .filter((s) => s.tab === tab)
        .sort((a, b) => Number(b.isDefault) - Number(a.isDefault) || fold(a.name).localeCompare(fold(b.name)));
      return ok(rows);
    },

    Save: async (tab: string, name: string, filter: FilterInput) => {
      const list = store();
      checkTab(tab);
      const clean = cleanName(name);
      const row = await normalize(tab, filter);
      checkName(list, tab, clean);
      const set: StoredSet = { id: nextId++, tab, name: clean, ...row, isDefault: false };
      list.push(set);
      return { id: set.id, periodSaved: row.period !== "" };
    },

    Apply: (id: number) => ok(find(store(), id)),

    Rename: (id: number, name: string) => {
      const list = store();
      const set = find(list, id);
      const clean = cleanName(name);
      checkName(list, set.tab, clean, id);
      set.name = clean;
      return ok(undefined);
    },

    Update: async (id: number, filter: FilterInput) => {
      const set = find(store(), id);
      const row = await normalize(set.tab, filter);
      Object.assign(set, row);
      return { id, periodSaved: row.period !== "" };
    },

    Delete: (id: number) => {
      const list = store();
      find(list, id);
      byLedger.set(deps.ledgerId()!, list.filter((s) => s.id !== id));
      return ok(undefined);
    },

    SetDefault: (id: number) => {
      const list = store();
      const set = find(list, id);
      if (!set.isDefault) {
        for (const s of list) if (s.tab === set.tab) s.isDefault = false;
        set.isDefault = true;
      }
      return ok(undefined);
    },

    ClearDefault: (id: number) => {
      const set = find(store(), id);
      set.isDefault = false;
      return ok(undefined);
    },
  };

  return { service };
}
