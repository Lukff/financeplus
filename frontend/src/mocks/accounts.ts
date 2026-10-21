// A small in-memory port of the Go account rules (internal/bookkeeping/accounts.go), enough to run
// the Accounts screen in a plain browser. One account tree per ledger, like the real thing.

type AccountType = "asset" | "liability" | "income" | "expense" | "equity";

interface MockAccount {
  id: number;
  parentId: number;
  name: string;
  type: AccountType;
  subtype: string;
  placeholder: boolean;
  hidden: boolean;
  closed: boolean;
  /** Raw balance: debits positive, like the core's. */
  raw: number;
  entries: number;
}

interface NewAccountInput {
  name: string;
  kind: string;
  parentId: number;
  groupName: string;
  openingBalance: number;
  openingDate: string;
  openingDescription: string;
  openingAccountName: string;
}

const kindInfo: Record<string, { type: AccountType; subtype: string; group: string }> = {
  checking: { type: "asset", subtype: "bank", group: "bank" },
  savings: { type: "asset", subtype: "savings", group: "bank" },
  cash: { type: "asset", subtype: "cash", group: "cash" },
  credit_card: { type: "liability", subtype: "credit_card", group: "credit_card" },
  investment: { type: "asset", subtype: "investment", group: "investment" },
  loan: { type: "liability", subtype: "loan", group: "loan" },
  receivable: { type: "asset", subtype: "receivable", group: "receivable" },
  income_source: { type: "income", subtype: "income_source", group: "" },
};

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));
const naturalSign = (type: string, raw: number) => (type === "liability" || type === "income" || type === "equity" ? -raw : raw);

function cleanAccountName(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) fail("account_name_empty");
  if ([...trimmed].length > 80) fail("account_name_too_long", { max: 80 });
  return trimmed;
}

function blank(over: Partial<MockAccount> & Pick<MockAccount, "id" | "parentId" | "name" | "type">): MockAccount {
  return { subtype: "", placeholder: false, hidden: false, closed: false, raw: 0, entries: 0, ...over };
}

export function createAccountService(ledgerId: () => string | null) {
  const stores = new Map<string, MockAccount[]>();
  let seq = 100;

  function store(): MockAccount[] {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let list = stores.get(id);
    if (!list) {
      const types: AccountType[] = ["asset", "liability", "income", "expense", "equity"];
      list = types.map((type, i) =>
        blank({ id: i + 1, parentId: 0, name: type, type, placeholder: type === "asset" || type === "liability" || type === "equity" }),
      );
      stores.set(id, list);
    }
    return list;
  }

  const byId = (list: MockAccount[], id: number) => list.find((a) => a.id === id) ?? fail("account_not_found", { account_id: id });

  function editable(list: MockAccount[], id: number): MockAccount {
    const account = byId(list, id);
    if (account.parentId === 0) fail("root_account_fixed", { account_id: id });
    return account;
  }

  const nameTaken = (list: MockAccount[], parentId: number, name: string, exceptId = 0) =>
    list.some((a) => a.parentId === parentId && a.id !== exceptId && a.name.toLowerCase() === name.toLowerCase());

  function subtree(list: MockAccount[], id: number): MockAccount[] {
    const out = [byId(list, id)];
    for (const a of list) if (out.some((o) => o.id === a.parentId) && !out.includes(a)) out.push(a);
    return out;
  }

  return {
    List: () => {
      const list = store();
      const rows: unknown[] = [];
      const walk = (a: MockAccount, depth: number): number => {
        const at = rows.length;
        rows.push(null);
        let total = a.raw;
        const children = list.filter((x) => x.parentId === a.id).sort((x, y) => x.name.toLowerCase().localeCompare(y.name.toLowerCase()));
        for (const c of children) total += walk(c, depth + 1);
        rows[at] = {
          id: a.id, parentId: a.parentId, name: a.name, type: a.type, subtype: a.subtype,
          placeholder: a.placeholder, hidden: a.hidden, closed: a.closed, root: a.parentId === 0, depth,
          balance: naturalSign(a.type, a.raw), total: naturalSign(a.type, total),
        };
        return total;
      };
      list.filter((a) => a.parentId === 0).forEach((r) => walk(r, 0));
      return ok(rows);
    },

    Suggest: (kind: string) => {
      const info = kindInfo[kind] ?? fail("unknown_account_kind", { kind });
      const list = store();
      const root = list.find((a) => a.parentId === 0 && a.type === info.type)!;
      const group = info.group ? list.find((a) => a.parentId === root.id && a.placeholder && a.subtype === info.group) : undefined;
      return ok({ kind, type: info.type, subtype: info.subtype, rootId: root.id, groupKey: info.group, groupId: group?.id ?? 0 });
    },

    Create: (input: NewAccountInput) => {
      const name = cleanAccountName(input.name);
      const info = kindInfo[input.kind] ?? fail("unknown_account_kind", { kind: input.kind });
      const list = store();
      if (input.openingBalance !== 0 && info.type !== "asset" && info.type !== "liability") {
        fail("opening_balance_not_allowed", { type: info.type });
      }
      if (input.openingBalance !== 0 && !/^\d{4}-\d{2}-\d{2}$/.test(input.openingDate)) {
        fail("invalid_date", { date: input.openingDate });
      }

      const root = list.find((a) => a.parentId === 0 && a.type === info.type)!;
      const created: MockAccount[] = [];
      let parentId = input.parentId;
      if (parentId) {
        if (byId(list, parentId).type !== info.type) fail("account_type_mismatch", { expected: info.type });
      } else if (!info.group) {
        parentId = root.id;
      } else {
        let group = list.find((a) => a.parentId === root.id && a.placeholder && a.subtype === info.group);
        if (!group) {
          const groupName = cleanAccountName(input.groupName);
          if (nameTaken(list, root.id, groupName)) fail("account_name_taken", { name: groupName });
          group = blank({ id: seq++, parentId: root.id, name: groupName, type: info.type, subtype: info.group, placeholder: true });
          created.push(group);
        }
        parentId = group.id;
      }
      if (nameTaken([...list, ...created], parentId, name)) fail("account_name_taken", { name });

      const account = blank({ id: seq++, parentId, name, type: info.type, subtype: info.subtype });
      if (input.openingBalance !== 0) {
        let equity = list.find((a) => a.type === "equity" && a.subtype === "opening_balances");
        if (!equity) {
          const equityName = cleanAccountName(input.openingAccountName);
          const equityRoot = list.find((a) => a.parentId === 0 && a.type === "equity")!;
          equity = blank({ id: seq++, parentId: equityRoot.id, name: equityName, type: "equity", subtype: "opening_balances" });
          created.push(equity);
        }
        const debit = info.type === "liability" ? -input.openingBalance : input.openingBalance;
        account.raw = debit;
        account.entries = 1;
        equity.raw -= debit;
        equity.entries += 1;
      }
      list.push(...created, account);
      return ok(account.id);
    },

    Rename: (id: number, name: string) => {
      const list = store();
      const clean = cleanAccountName(name);
      const account = editable(list, id);
      if (nameTaken(list, account.parentId, clean, id)) fail("account_name_taken", { name: clean });
      account.name = clean;
      return ok(undefined);
    },

    Move: (id: number, parentId: number) => {
      const list = store();
      const account = editable(list, id);
      const parent = byId(list, parentId);
      if (parent.type !== account.type) fail("account_type_mismatch", { expected: account.type });
      if (subtree(list, id).some((a) => a.id === parentId)) fail("account_cycle", { account_id: id });
      if (nameTaken(list, parentId, account.name, id)) fail("account_name_taken", { name: account.name });
      account.parentId = parentId;
      return ok(undefined);
    },

    SetHidden: (id: number, hidden: boolean) => {
      editable(store(), id).hidden = hidden;
      return ok(undefined);
    },

    SetPlaceholder: (id: number, placeholder: boolean) => {
      const account = editable(store(), id);
      if (placeholder && account.entries > 0) fail("account_has_splits", { account_id: id });
      account.placeholder = placeholder;
      return ok(undefined);
    },

    SetClosed: (id: number, closed: boolean) => {
      const list = store();
      const account = editable(list, id);
      if (closed) {
        if (list.some((a) => a.parentId === id && !a.closed)) fail("account_has_open_children", { account_id: id });
        if (subtree(list, id).reduce((sum, a) => sum + a.raw, 0) !== 0) fail("account_balance_not_zero", { account_id: id });
      }
      account.closed = closed;
      return ok(undefined);
    },

    Delete: (id: number) => {
      const list = store();
      const account = editable(list, id);
      if (list.some((a) => a.parentId === id)) fail("account_has_children", { account_id: id });
      if (account.entries > 0) fail("account_has_splits", { account_id: id });
      stores.set(ledgerId()!, list.filter((a) => a.id !== id));
      return ok(undefined);
    },
  };
}
