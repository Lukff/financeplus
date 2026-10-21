// A small in-memory port of the Go account rules (internal/bookkeeping/accounts.go), enough to run
// the Accounts screen in a plain browser. One account tree per ledger, like the real thing.

import { foldName } from "../lib/payees";
import { createPayeeBackend, type PayeeInput } from "./payees";
import { createTagBackend } from "./tags";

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

interface MockTx {
  id: number;
  date: string;
  time: string;
  description: string;
  notes: string;
  /** The payee id, 0 for none. */
  payeeId: number;
  /** Raw amounts, debits positive; they sum to zero. */
  splits: MockSplit[];
}

interface MockSplit {
  id: number;
  accountId: number;
  raw: number;
  tagIds: number[];
  memo: string;
  /** none, cleared or reconciled. */
  reconcile: string;
}

interface SplitInput {
  id: number;
  accountId: number;
  amount: number;
  memo: string;
  categoryTagId?: number | null;
  otherTagIds?: number[] | null;
}

interface TransactionInput extends PayeeInput {
  date: string;
  time: string;
  description: string;
  notes: string;
  splits: SplitInput[];
  confirmReconciled?: boolean;
}

const MAX_AMOUNT = 1_000_000_000_000_000;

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

export function createAccountBackend(ledgerId: () => string | null) {
  const stores = new Map<string, MockAccount[]>();
  const txStores = new Map<string, MockTx[]>();
  let seq = 100;
  let entrySeq = 1;
  let splitSeq = 1;
  const mkSplit = (accountId: number, raw: number, tagIds: number[] = []): MockSplit => ({
    id: splitSeq++, accountId, raw, tagIds, memo: "", reconcile: "none",
  });

  /** The transactions of the open ledger (the register reads them; balances are kept on accounts). */
  function txs(): MockTx[] {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let list = txStores.get(id);
    if (!list) txStores.set(id, (list = []));
    return list;
  }

  // The tag rules live in ./tags; they need every split of the open ledger to count usage.
  const tags = createTagBackend(ledgerId, () => txs().flatMap((t) => t.splits));
  const payees = createPayeeBackend(ledgerId, () => txs());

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

  const AccountService = {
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
        txs().push({
          id: entrySeq++, date: input.openingDate, time: "", description: input.openingDescription, notes: "", payeeId: 0,
          splits: [mkSplit(account.id, debit), mkSplit(equity.id, -debit)],
        });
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

  interface EntryInput extends PayeeInput {
    kind: string;
    amount: number;
    fromId: number;
    toId: number;
    date: string;
    time: string;
    description: string;
    notes: string;
    /** Both null/omitted: tags untouched on an edit. Either sent: both replace the current tags. */
    categoryTagId?: number | null;
    otherTagIds?: number[] | null;
  }

  const tagsGiven = (input: EntryInput) => (input.categoryTagId ?? null) !== null || (input.otherTagIds ?? null) !== null;

  /** The two splits of an entry; the Income/Expenses one carries the tags (transfers carry none). */
  function entrySplits(input: EntryInput, from: MockAccount, to: MockAccount, tagIds: number[]): MockTx["splits"] {
    return [
      mkSplit(to.id, input.amount, input.kind === "expense" ? tagIds : []),
      mkSplit(from.id, -input.amount, input.kind === "income" ? tagIds : []),
    ];
  }

  // Same rules as bookkeeping.PostEntry: debit To, credit From; roots stand in by default.
  /** Validates an entry like the core does and returns its two accounts. */
  function resolveEntry(input: EntryInput): { from: MockAccount; to: MockAccount } {
    {
      const list = store();
      if (input.amount <= 0) fail("amount_not_positive", { amount: input.amount });
      const root = (type: AccountType) => list.find((a) => a.parentId === 0 && a.type === type)!;
      const real = (a: MockAccount) => a.type === "asset" || a.type === "liability";
      const pick = (id: number, fallback?: AccountType) => (id ? byId(list, id) : fallback ? root(fallback) : fail("account_not_found", { account_id: 0 }));

      let from: MockAccount;
      let to: MockAccount;
      if (input.kind === "expense") {
        from = pick(input.fromId);
        to = pick(input.toId, "expense");
        if (!real(from)) fail("entry_account_type", { kind: input.kind, role: "from", type: from.type });
        if (to.type !== "expense") fail("entry_account_type", { kind: input.kind, role: "to", type: to.type });
      } else if (input.kind === "income") {
        from = pick(input.fromId, "income");
        to = pick(input.toId);
        if (from.type !== "income") fail("entry_account_type", { kind: input.kind, role: "from", type: from.type });
        if (!real(to)) fail("entry_account_type", { kind: input.kind, role: "to", type: to.type });
      } else if (input.kind === "transfer") {
        from = pick(input.fromId);
        to = pick(input.toId);
        if (!real(from)) fail("entry_account_type", { kind: input.kind, role: "from", type: from.type });
        if (!real(to)) fail("entry_account_type", { kind: input.kind, role: "to", type: to.type });
      } else {
        fail("unknown_entry_kind", { kind: input.kind });
      }
      if (from.id === to.id) fail("entry_same_account", { account_id: from.id });
      for (const a of [from, to]) {
        if (a.closed) fail("account_closed", { account_id: a.id });
        if (a.placeholder) fail("placeholder_account", { account_id: a.id });
      }
      if (!/^\d{4}-\d{2}-\d{2}$/.test(input.date)) fail("invalid_date", { date: input.date });
      return { from, to };
    }
  }

  function apply(tx: MockTx, sign: 1 | -1) {
    const list = store();
    for (const split of tx.splits) {
      const account = byId(list, split.accountId);
      account.raw += sign * split.raw;
      account.entries += sign;
    }
  }

  const EntryService = {
    Create: (input: EntryInput) => {
      const { from, to } = resolveEntry(input);
      const tagIds = tags.entryTagIds(input.kind, input.categoryTagId ?? null, input.otherTagIds ?? null);
      const payeeId = payees.resolve(input) ?? 0;
      const tx: MockTx = {
        id: entrySeq++, date: input.date, time: input.time, description: input.description, notes: input.notes,
        payeeId, splits: entrySplits(input, from, to, tagIds),
      };
      apply(tx, 1);
      txs().push(tx);
      return ok(tx.id);
    },
  };

  const findTx = (id: number) => txs().find((t) => t.id === id) ?? fail("transaction_not_found", { transaction_id: id });

  // Ascending by date, time (empty last), id: the order the running balance accumulates in.
  const byTime = (a: MockTx, b: MockTx) =>
    a.date.localeCompare(b.date) || (a.time || "99:99").localeCompare(b.time || "99:99") || a.id - b.id;

  interface RegisterQuery {
    accountId: number;
    dateFrom: string;
    dateTo: string;
    text: string;
    amountMin: number | null;
    amountMax: number | null;
    /** Includes the tag's descendants. */
    tagId?: number | null;
    uncategorized?: boolean;
    payeeId?: number | null;
    limit: number;
    offset: number;
  }

  const RegisterService = {
    List: (q: RegisterQuery) => {
      if (q.limit < 1 || q.limit > 500 || q.offset < 0) fail("invalid_register_page", { limit: q.limit, offset: q.offset });
      const list = store();
      const account = byId(list, q.accountId);
      const text = foldName(q.text);
      const wanted = q.tagId ? tags.descendants(q.tagId) : [];
      let raw = 0;
      const all = txs()
        .filter((t) => t.splits.some((s) => s.accountId === q.accountId))
        .sort(byTime)
        .map((t) => {
          const own = t.splits.filter((s) => s.accountId === q.accountId).reduce((sum, s) => sum + s.raw, 0);
          raw += own;
          const others = t.splits.filter((s) => s.accountId !== q.accountId);
          const other = others.length === 1 ? byId(list, others[0].accountId) : undefined;
          // Tags live on the Income/Expenses splits; a transfer or an opening balance shows none.
          const taggedSplits = t.splits.filter((s) => ["income", "expense"].includes(byId(list, s.accountId).type));
          const described = tags.describe([...new Set(taggedSplits.flatMap((s) => s.tagIds))]);
          const categoryIds = [...new Set(described.category.map((c) => c.id))];
          const uncategorized = taggedSplits.some((s) => !s.tagIds.some((id) => tags.isCategory(id)));
          return {
            categoryTag: categoryIds.length === 1 ? described.category[0] : null,
            categoryMultiple: categoryIds.length > 1,
            otherTags: described.others,
            uncategorized,
            tagIds: t.splits.flatMap((s) => s.tagIds),
            payee: payees.ref(t.payeeId),
            transactionId: t.id, date: t.date, time: t.time, description: t.description, notes: t.notes,
            counterpartId: other?.id ?? 0, counterpartName: other?.name ?? "", multiple: others.length > 1,
            splitCount: t.splits.length, amount: naturalSign(account.type, own), balance: naturalSign(account.type, raw),
            rawAmount: own, rawBalance: raw,
          };
        })
        .reverse()
        .filter(
          (e) =>
            (!q.dateFrom || e.date >= q.dateFrom) &&
            (!q.dateTo || e.date <= q.dateTo) &&
            (!text || foldName(e.description).includes(text) || foldName(e.notes).includes(text)) &&
            (!q.payeeId || e.payee?.id === q.payeeId) &&
            (q.amountMin === null || Math.abs(e.amount) >= q.amountMin) &&
            (q.amountMax === null || Math.abs(e.amount) <= q.amountMax) &&
            (!q.tagId || e.tagIds.some((id) => wanted.includes(id))) &&
            (!q.uncategorized || e.uncategorized),
        )
        .map(({ tagIds: _tagIds, ...entry }) => entry);
      return ok({ entries: all.slice(q.offset, q.offset + q.limit), total: all.length });
    },

    Update: (transactionId: number, input: EntryInput) => {
      const tx = findTx(transactionId);
      if (tx.splits.length !== 2) fail("transaction_not_simple", { transaction_id: transactionId });
      const { from, to } = resolveEntry(input);
      // Omitting both tag fields keeps the tags of the Income/Expenses split; sending either replaces them.
      const kept = tx.splits.find((s) => ["income", "expense"].includes(byId(store(), s.accountId).type))?.tagIds ?? [];
      const tagIds = tagsGiven(input)
        ? tags.entryTagIds(input.kind, input.categoryTagId ?? null, input.otherTagIds ?? null)
        : input.kind === "transfer"
          ? []
          : kept;
      const payeeId = payees.resolve(input); // undefined leaves the payee alone
      apply(tx, -1);
      Object.assign(tx, {
        date: input.date, time: input.time, description: input.description, notes: input.notes,
        payeeId: payeeId ?? tx.payeeId, splits: entrySplits(input, from, to, tagIds),
      });
      apply(tx, 1);
      return ok(undefined);
    },

    Delete: (transactionId: number) => {
      const tx = findTx(transactionId);
      apply(tx, -1);
      txStores.set(ledgerId()!, txs().filter((t) => t !== tx));
      return ok(undefined);
    },
  };

  const TagService = {
    ...tags.service,
    Uncategorized: (limit: number, offset: number) => {
      if (limit < 1 || limit > 500 || offset < 0) fail("invalid_register_page", { limit, offset });
      const list = store();
      const items = txs()
        .slice()
        .sort(byTime)
        .reverse()
        .flatMap((t) =>
          t.splits
            .filter((s) => ["income", "expense"].includes(byId(list, s.accountId).type) && !s.tagIds.some((id) => tags.isCategory(id)))
            .map((s) => ({
              transactionId: t.id, splitId: s.id, date: t.date, time: t.time, description: t.description,
              accountId: s.accountId, kind: byId(list, s.accountId).type === "expense" ? "expense" : "income", amount: Math.abs(s.raw),
            })),
        );
      return ok({ items: items.slice(offset, offset + limit), total: items.length });
    },
  };

  const accountPath = (list: MockAccount[], id: number) => {
    const names: string[] = [];
    for (let a: MockAccount | undefined = byId(list, id); a; a = a.parentId ? byId(list, a.parentId) : undefined) names.unshift(a.name);
    return names.join(":");
  };

  /** Validates a whole-transaction input like bookkeeping.prepare/UpdateTransactionSplits and returns the new splits. */
  function resolveSplits(input: TransactionInput, existing: MockSplit[]): MockSplit[] {
    const list = store();
    if (!/^\d{4}-\d{2}-\d{2}$/.test(input.date)) fail("invalid_date", { date: input.date });
    if (input.time && !/^([01]\d|2[0-3]):[0-5]\d$/.test(input.time)) fail("invalid_time", { time: input.time });
    const given = input.splits ?? [];
    if (given.length < 2) fail("too_few_splits", { count: given.length });
    let sum = 0;
    given.forEach((s, i) => {
      if (s.amount > MAX_AMOUNT || s.amount < -MAX_AMOUNT) fail("amount_out_of_range", { split: i });
      if (s.amount === 0) fail("zero_amount_split", { split: i });
      sum += s.amount;
    });
    if (sum !== 0) fail("unbalanced_transaction", { sum, remaining: -sum });

    const seen = new Set<number>();
    for (const s of given) {
      if (!s.id) continue;
      if (!existing.some((e) => e.id === s.id)) fail("split_not_found", { split_id: s.id });
      if (seen.has(s.id)) fail("duplicate_split", { split_id: s.id });
      seen.add(s.id);
    }
    given.forEach((s, i) => {
      const account = list.find((a) => a.id === s.accountId) ?? fail("account_not_found", { split: i, account_id: s.accountId });
      if (account.placeholder) fail("placeholder_account", { account_id: account.id });
      const previous = existing.find((e) => e.id === s.id);
      if (account.closed && previous?.accountId !== account.id) fail("account_closed", { account_id: account.id });
    });

    const out = given.map((s) => {
      const account = byId(list, s.accountId);
      const wantsTags = !!s.categoryTagId || (s.otherTagIds?.length ?? 0) > 0;
      if (wantsTags && !["income", "expense"].includes(account.type)) fail("split_tags_not_allowed", { account_id: account.id });
      const tagIds = wantsTags ? tags.entryTagIds("expense", s.categoryTagId ?? null, s.otherTagIds ?? null) : [];
      const previous = existing.find((e) => e.id === s.id);
      const changed = !previous || previous.accountId !== s.accountId || previous.raw !== s.amount;
      return {
        id: previous?.id ?? 0, accountId: s.accountId, raw: s.amount, tagIds, memo: s.memo.trim(),
        reconcile: previous && !changed ? previous.reconcile : "none",
      };
    });

    const touched = existing.filter((old) => {
      const edit = given.find((s) => s.id === old.id);
      return old.reconcile === "reconciled" && (!edit || edit.accountId !== old.accountId || edit.amount !== old.raw);
    });
    if (touched.length > 0 && !input.confirmReconciled) {
      fail("reconciled_split", { split_ids: touched.map((t) => t.id) });
    }
    return out.map((s) => (s.id ? s : { ...s, id: splitSeq++ }));
  }

  const TransactionService = {
    Get: (id: number) => {
      const tx = findTx(id);
      const list = store();
      return ok({
        id: tx.id, date: tx.date, time: tx.time, description: tx.description, notes: tx.notes, status: "posted", payeeId: tx.payeeId, payeeName: payees.ref(tx.payeeId)?.name ?? "",
        splitCount: tx.splits.length,
        splits: tx.splits.map((s) => {
          const account = byId(list, s.accountId);
          const described = tags.describe(s.tagIds);
          return {
            id: s.id, accountId: s.accountId, accountPath: accountPath(list, s.accountId), accountType: account.type,
            amount: s.raw, side: s.raw > 0 ? "debit" : "credit", estimated: false, memo: s.memo,
            reconcileState: s.reconcile, reconcileDate: s.reconcile === "reconciled" ? tx.date : "",
            categoryTag: described.category[0] ?? null, otherTags: described.others,
          };
        }),
      });
    },

    Update: (id: number, input: TransactionInput) => {
      const tx = findTx(id);
      const splits = resolveSplits(input, tx.splits);
      const payeeId = payees.resolve(input);
      apply(tx, -1);
      Object.assign(tx, {
        date: input.date, time: input.time, description: input.description.trim(), notes: input.notes.trim(),
        payeeId: payeeId ?? tx.payeeId, splits,
      });
      apply(tx, 1);
      return ok(undefined);
    },

    Create: (input: TransactionInput) => {
      const splits = resolveSplits(input, []);
      const tx: MockTx = {
        id: entrySeq++, date: input.date, time: input.time, description: input.description.trim(), notes: input.notes.trim(),
        payeeId: payees.resolve(input) ?? 0, splits,
      };
      apply(tx, 1);
      txs().push(tx);
      return ok(tx.id);
    },
  };

  /** Test hook (see services.ts): marks every split of a transaction as reconciled. */
  function markReconciled(id: number) {
    for (const s of findTx(id).splits) s.reconcile = "reconciled";
  }

  const PayeeService = payees.service;

  return { AccountService, EntryService, PayeeService, RegisterService, TagService, TransactionService, markReconciled };
}
