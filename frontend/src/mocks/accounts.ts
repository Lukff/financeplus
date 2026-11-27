import {
  addDays,
  addMonths,
  closing as cardClosing,
  due as cardDue,
  period as cardPeriod,
  statementOf,
} from "../lib/cards";
import { foldName } from "../lib/payees";
import { createInstallmentBackend } from "./installments";
import { createScheduleBackend } from "./schedules";
import { createHomeDashboardBackend } from "./homeDashboard";
import { createPayeeBackend, type PayeeInput } from "./payees";
import { createImportBackend } from "./imports";
import { createReviewBackend } from "./review";
import { createRuleBackend } from "./rules";
import { createReportBackend } from "./reports";
import { budgetsUsingAccount } from "./budgets";
import { createCashFlowBackend } from "./reportsCashFlow";
import { filterSetsUsingAccount } from "./reportSets";
import { createTagBackend } from "./tags";

import type { AccountType, MockAccount, MockSplit, MockTx } from "./model";

export type { MockAccount, MockSplit, MockTx } from "./model";

interface SplitInput {
  id: number;
  accountId: number;
  amount: number;
  memo: string;
  tagIds?: number[] | null;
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
  closingDay?: number;
  dueDay?: number;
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
const naturalSign = (type: string, raw: number) =>
  type === "liability" || type === "income" || type === "equity" ? -raw : raw;

function cleanAccountName(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) fail("account_name_empty");
  if ([...trimmed].length > 80) fail("account_name_too_long", { max: 80 });
  return trimmed;
}

function checkCardDays(closingDay: number, dueDay: number) {
  const day = (n: number) => Number.isInteger(n) && n >= 1 && n <= 31;
  if (!day(closingDay) || !day(dueDay)) fail("card_settings_invalid", { closing_day: closingDay, due_day: dueDay });
}

function blank(over: Partial<MockAccount> & Pick<MockAccount, "id" | "parentId" | "name" | "type">): MockAccount {
  return { subtype: "", placeholder: false, hidden: false, closed: false, raw: 0, entries: 0, ...over };
}

export function createAccountBackend(ledgerId: () => string | null) {
  const stores = new Map<string, MockAccount[]>();
  const txStores = new Map<string, MockTx[]>();
  const forecastStores = new Map<string, MockTx[]>();
  let seq = 100;
  let entrySeq = 1;
  let splitSeq = 1;
  const mkSplit = (accountId: number, raw: number, tagIds: number[] = []): MockSplit => ({
    id: splitSeq++,
    accountId,
    raw,
    tagIds,
    memo: "",
    reconcile: "none",
  });

  /** Posted transactions of the open ledger; balances are stored on accounts. */
  function txs(): MockTx[] {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let list = txStores.get(id);
    if (!list) txStores.set(id, (list = []));
    return list;
  }

  /** Forecast entries of the open ledger (pending installments and schedules). */
  function forecasts(): MockTx[] {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let list = forecastStores.get(id);
    if (!list) forecastStores.set(id, (list = []));
    return list;
  }

  const tags = createTagBackend(ledgerId, () => txs().flatMap((t) => t.splits));
  const payees = createPayeeBackend(ledgerId, () => txs());
  const reports = createReportBackend({ accounts: () => store(), posted: () => txs(), tags: () => tags.all() });

  function store(): MockAccount[] {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let list = stores.get(id);
    if (!list) {
      const types: AccountType[] = ["asset", "liability", "income", "expense", "equity"];
      list = types.map((type, i) =>
        blank({
          id: i + 1,
          parentId: 0,
          name: type,
          type,
          placeholder: type === "asset" || type === "liability" || type === "equity",
        }),
      );
      stores.set(id, list);
    }
    return list;
  }

  const byId = (list: MockAccount[], id: number) =>
    list.find((a) => a.id === id) ?? fail("account_not_found", { account_id: id });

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

  type AccountRow = {
    id: number;
    parentId: number;
    name: string;
    type: string;
    subtype: string;
    placeholder: boolean;
    hidden: boolean;
    closed: boolean;
    root: boolean;
    depth: number;
    balance: number;
    total: number;
    closingDay: number;
    dueDay: number;
  };

  const AccountService = {
    List: () => {
      const list = store();
      const rows: AccountRow[] = [];
      const walk = (a: MockAccount, depth: number): number => {
        const at = rows.length;
        rows.push(null as unknown as AccountRow);
        let total = a.raw;
        const children = list
          .filter((x) => x.parentId === a.id)
          .sort((x, y) => x.name.toLowerCase().localeCompare(y.name.toLowerCase()));
        for (const c of children) total += walk(c, depth + 1);
        rows[at] = {
          id: a.id,
          parentId: a.parentId,
          name: a.name,
          type: a.type,
          subtype: a.subtype,
          placeholder: a.placeholder,
          hidden: a.hidden,
          closed: a.closed,
          root: a.parentId === 0,
          depth,
          balance: naturalSign(a.type, a.raw),
          total: naturalSign(a.type, total),
          closingDay: a.closingDay ?? 0,
          dueDay: a.dueDay ?? 0,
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
      const group = info.group
        ? list.find((a) => a.parentId === root.id && a.placeholder && a.subtype === info.group)
        : undefined;
      return ok({
        kind,
        type: info.type,
        subtype: info.subtype,
        rootId: root.id,
        groupKey: info.group,
        groupId: group?.id ?? 0,
      });
    },

    Create: (input: NewAccountInput) => {
      const name = cleanAccountName(input.name);
      const info = kindInfo[input.kind] ?? fail("unknown_account_kind", { kind: input.kind });
      const list = store();
      if (input.closingDay || input.dueDay) {
        if (input.kind !== "credit_card") fail("card_not_a_card");
        checkCardDays(input.closingDay ?? 0, input.dueDay ?? 0);
      }
      if (input.openingBalance !== 0 && info.type !== "asset" && info.type !== "liability") {
        fail("opening_balance_not_allowed", { type: info.type });
      }
      if (input.openingBalance > MAX_AMOUNT || input.openingBalance < -MAX_AMOUNT) fail("amount_out_of_range");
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
          group = blank({
            id: seq++,
            parentId: root.id,
            name: groupName,
            type: info.type,
            subtype: info.group,
            placeholder: true,
          });
          created.push(group);
        }
        parentId = group.id;
      }
      if (nameTaken([...list, ...created], parentId, name)) fail("account_name_taken", { name });

      const account = blank({ id: seq++, parentId, name, type: info.type, subtype: info.subtype });
      if (input.closingDay) {
        account.closingDay = input.closingDay;
        account.dueDay = input.dueDay;
      }
      if (input.openingBalance !== 0) {
        let equity = list.find((a) => a.type === "equity" && a.subtype === "opening_balances");
        if (!equity) {
          const equityName = cleanAccountName(input.openingAccountName);
          const equityRoot = list.find((a) => a.parentId === 0 && a.type === "equity")!;
          equity = blank({
            id: seq++,
            parentId: equityRoot.id,
            name: equityName,
            type: "equity",
            subtype: "opening_balances",
          });
          created.push(equity);
        }
        const debit = info.type === "liability" ? -input.openingBalance : input.openingBalance;
        account.raw = debit;
        account.entries = 1;
        equity.raw -= debit;
        equity.entries += 1;
        txs().push({
          id: entrySeq++,
          date: input.openingDate,
          time: "",
          description: input.openingDescription,
          notes: "",
          payeeId: 0,
          splits: [mkSplit(account.id, debit), mkSplit(equity.id, -debit)],
        });
      }
      list.push(...created, account);
      return ok(account.id);
    },

    SetCardSettings: (id: number, closingDay: number, dueDay: number) => {
      const list = store();
      if (closingDay !== 0 || dueDay !== 0) checkCardDays(closingDay, dueDay);
      const account = editable(list, id);
      if (account.subtype !== "credit_card") fail("card_not_a_card", { account_id: id });
      account.closingDay = closingDay;
      account.dueDay = dueDay;
      return ok(undefined);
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
        if (subtree(list, id).reduce((sum, a) => sum + a.raw, 0) !== 0)
          fail("account_balance_not_zero", { account_id: id });
      }
      account.closed = closed;
      return ok(undefined);
    },

    Delete: (id: number) => {
      const list = store();
      const account = editable(list, id);
      if (list.some((a) => a.parentId === id)) fail("account_has_children", { account_id: id });
      if (account.entries > 0) fail("account_has_splits", { account_id: id });
      const sets = filterSetsUsingAccount(ledgerId(), id);
      if (sets > 0) fail("account_in_filter_set", { account_id: id, count: sets });
      const budgets = budgetsUsingAccount(ledgerId(), id);
      if (budgets > 0) fail("account_in_budget", { account_id: id, count: budgets });
      stores.set(
        ledgerId()!,
        list.filter((a) => a.id !== id),
      );
      return ok(undefined);
    },

    OpeningBalance: (accountId: number) => {
      const account = openingAccount(accountId);
      const entry = openingEntry(account.id);
      const own = entry?.splits.find((s) => s.accountId === account.id);
      const earliest = txs()
        .filter((t) => t !== entry && t.splits.some((s) => s.accountId === account.id))
        .map((t) => t.date)
        .sort()[0];
      return ok({
        accountId,
        exists: !!entry,
        transactionId: entry?.id ?? 0,
        amount: own ? naturalSign(account.type, own.raw) : 0,
        date: entry?.date ?? "",
        reconciled: own?.reconcile === "reconciled",
        earliestDate: earliest ?? "",
        balance: naturalSign(account.type, account.raw),
      });
    },

    SetOpeningBalance: (input: {
      accountId: number;
      amount: number;
      date: string;
      openingDescription: string;
      openingAccountName: string;
    }) => {
      if (input.amount > MAX_AMOUNT || input.amount < -MAX_AMOUNT)
        fail("amount_out_of_range", { amount: input.amount });
      if (input.amount !== 0 && !/^\d{4}-\d{2}-\d{2}$/.test(input.date)) fail("invalid_date", { date: input.date });
      const account = openingAccount(input.accountId);
      if (account.placeholder) fail("placeholder_account", { account_id: account.id });
      if (account.closed) fail("account_closed", { account_id: account.id });
      const entry = openingEntry(account.id);
      const debit = account.type === "liability" ? -input.amount : input.amount;
      if (!entry) {
        if (input.amount === 0) return ok({ outcome: "unchanged", transactionId: 0 });
        const list = store();
        let equity = list.find((a) => a.type === "equity" && a.subtype === "opening_balances");
        if (!equity) {
          const equityName = cleanAccountName(input.openingAccountName);
          const equityRoot = list.find((a) => a.parentId === 0 && a.type === "equity")!;
          if (nameTaken(list, equityRoot.id, equityName)) fail("account_name_taken", { name: equityName });
          equity = blank({
            id: seq++,
            parentId: equityRoot.id,
            name: equityName,
            type: "equity",
            subtype: "opening_balances",
          });
          list.push(equity);
        }
        const tx: MockTx = {
          id: entrySeq++,
          date: input.date,
          time: "",
          description: input.openingDescription,
          notes: "",
          payeeId: 0,
          splits: [mkSplit(account.id, debit), mkSplit(equity.id, -debit)],
        };
        apply(tx, 1);
        txs().push(tx);
        return ok({ outcome: "created", transactionId: tx.id });
      }
      const own = entry.splits.find((s) => s.accountId === account.id)!;
      if (own.reconcile === "reconciled")
        fail("opening_balance_reconciled", { account_id: account.id, transaction_id: entry.id });
      if (input.amount === 0) {
        apply(entry, -1);
        txStores.set(
          ledgerId()!,
          txs().filter((t) => t !== entry),
        );
        return ok({ outcome: "removed", transactionId: 0 });
      }
      if (own.raw === debit && entry.date === input.date) return ok({ outcome: "unchanged", transactionId: entry.id });
      apply(entry, -1);
      entry.date = input.date;
      if (own.raw !== debit) {
        for (const s of entry.splits) {
          s.raw = s === own ? debit : -debit;
          s.reconcile = "none";
          s.reconcileDate = "";
        }
      }
      apply(entry, 1);
      return ok({ outcome: "updated", transactionId: entry.id });
    },
  };

  function openingAccount(id: number): MockAccount {
    const account = editable(store(), id);
    if (account.type !== "asset" && account.type !== "liability")
      fail("opening_balance_not_allowed", { type: account.type });
    return account;
  }

  /** Earliest two-split transaction against the opening balances account. */
  function openingEntry(accountId: number): MockTx | undefined {
    const equity = store().find((a) => a.type === "equity" && a.subtype === "opening_balances");
    if (!equity) return undefined;
    return txs()
      .filter(
        (t) =>
          t.splits.length === 2 &&
          t.splits.some((s) => s.accountId === accountId) &&
          t.splits.some((s) => s.accountId === equity.id),
      )
      .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)[0];
  }

  const isOpening = (t: MockTx) =>
    t.splits.some((s) => {
      const a = store().find((x) => x.id === s.accountId);
      return a?.type === "equity" && a.subtype === "opening_balances";
    });

  interface EntryInput extends PayeeInput {
    kind: string;
    amount: number;
    fromId: number;
    toId: number;
    date: string;
    time: string;
    description: string;
    notes: string;
    /** Edit only: allows changing the account or amount of reconciled splits. */
    confirmReconciled?: boolean;
    /** Null/omitted: tags untouched on an edit. An array (even empty) replaces the current tags. */
    tagIds?: number[] | null;
    /** A one-off forecast instead of a posted entry; amountState is fixed (or ""), estimated or unknown. */
    forecast?: boolean;
    amountState?: string;
  }

  const tagsGiven = (input: EntryInput) => (input.tagIds ?? null) !== null;

  function entryTagIds(kind: string, tagIds: number[] | null): number[] {
    const ids = tagIds ?? [];
    if (ids.length === 0) return [];
    if (kind === "transfer") fail("entry_tags_not_allowed", { kind });
    return tags.checkSet(ids);
  }

  /** The two splits of an entry; the Income/Expenses one carries the tags (transfers carry none). */
  function entrySplits(input: EntryInput, from: MockAccount, to: MockAccount, tagIds: number[]): MockTx["splits"] {
    return [
      mkSplit(to.id, input.amount, input.kind === "expense" ? tagIds : []),
      mkSplit(from.id, -input.amount, input.kind === "income" ? tagIds : []),
    ];
  }

  /** Debit To, credit From; empty account id defaults to the kind's root. */
  function resolveEntry(input: EntryInput): { from: MockAccount; to: MockAccount } {
    {
      const list = store();
      if (input.amount <= 0 && !(input.forecast && input.amountState === "unknown"))
        fail("amount_not_positive", { amount: input.amount });
      const root = (type: AccountType) => list.find((a) => a.parentId === 0 && a.type === type)!;
      const real = (a: MockAccount) => a.type === "asset" || a.type === "liability";
      const pick = (id: number, fallback?: AccountType) =>
        id ? byId(list, id) : fallback ? root(fallback) : fail("account_not_found", { account_id: 0 });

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

  const installments = createInstallmentBackend({
    ledgerId,
    accounts: () => store(),
    posted: () => txs(),
    forecasts: () => forecasts(),
    newTxId: () => entrySeq++,
    mkSplit,
    apply,
    today: () => todayIso(),
    checkTags: (ids) => entryTagIds("expense", ids),
    resolvePayee: (input) => payees.resolve(input as never),
    payeeName: (id) => payees.ref(id)?.name ?? "",
    fail,
    ok,
  });
  const { InstallmentService } = installments;
  const schedules = createScheduleBackend({
    ledgerId,
    accounts: () => store(),
    posted: () => txs(),
    forecasts: () => forecasts(),
    newTxId: () => entrySeq++,
    mkSplit,
    apply,
    today: () => todayIso(),
    resolveAccounts: (kind, fromId, toId) => {
      const { from, to } = resolveEntry({
        kind,
        amount: 1,
        fromId,
        toId,
        date: todayIso(),
        time: "",
        description: "x",
        notes: "",
      } as EntryInput);
      return { fromId: from.id, toId: to.id };
    },
    entryTagIds: (kind, ids) => entryTagIds(kind, ids),
    resolvePayee: (input) => payees.resolve(input as never),
    payeeName: (id) => payees.ref(id)?.name ?? "",
    tagRef: (id) => tags.ref(id),
    tagSubtree: (id) => tags.descendants(id),
    fail,
    ok,
  });
  const { ScheduleService } = schedules;

  const EntryService = {
    Create: (input: EntryInput) => {
      const { from, to } = resolveEntry(input);
      const tagIds = entryTagIds(input.kind, input.tagIds ?? null);
      const payeeId = payees.resolve(input) ?? 0;
      const tx: MockTx = {
        id: entrySeq++,
        date: input.date,
        time: input.time,
        description: input.description,
        notes: input.notes,
        payeeId,
        splits: entrySplits(input, from, to, tagIds),
      };
      if (input.forecast) {
        const state = input.amountState || "fixed";
        if (!["fixed", "estimated", "unknown"].includes(state) || (state === "unknown") !== (input.amount === 0))
          fail("forecast_amount_state", { state, amount: input.amount });
        // Forecasts never count in balances: kept apart and never applied.
        tx.forecast = true;
        tx.unknownAmount = state === "unknown";
        tx.estimated = state === "estimated";
        forecasts().push(tx);
        return ok(tx.id);
      }
      apply(tx, 1);
      txs().push(tx);
      return ok(tx.id);
    },
  };

  /** Rewrites a one-off forecast from the entry form; with `forecast` off it is posted. */
  function updateOneOff(tx: MockTx, input: EntryInput) {
    if (tx.scheduleId || tx.planId || tx.splits.length !== 2)
      fail("transaction_not_simple", { transaction_id: tx.id, splits: tx.splits.length });
    const state = input.forecast ? input.amountState || "fixed" : "fixed";
    if (input.forecast && (state === "unknown") !== (input.amount === 0))
      fail("forecast_amount_state", { state, amount: input.amount });
    if (!input.forecast && input.amount <= 0) fail("amount_not_positive", { amount: input.amount });
    const { from, to } = resolveEntry(input);
    const tagIds = entryTagIds(input.kind, input.tagIds ?? null);
    const payeeId = payees.resolve(input);
    Object.assign(tx, {
      date: input.date,
      time: input.time,
      description: input.description,
      notes: input.notes,
      payeeId: payeeId ?? tx.payeeId,
      splits: entrySplits(input, from, to, tagIds).map((s, i) => ({ ...s, id: tx.splits[i].id })),
      unknownAmount: state === "unknown",
      estimated: state === "estimated",
    });
    if (!input.forecast) {
      const list = forecasts();
      list.splice(list.indexOf(tx), 1);
      tx.forecast = false;
      apply(tx, 1);
      txs().push(tx);
    }
    return ok(undefined);
  }

  const findTx = (id: number) =>
    txs().find((t) => t.id === id) ?? fail("transaction_not_found", { transaction_id: id });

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
    untagged?: boolean;
    payeeId?: number | null;
    /** "", none, cleared or reconciled. */
    reconcile?: string;
    importBatchId?: number | null;
    installmentPlanId?: number | null;
    scheduleId?: number | null;
    limit: number;
    offset: number;
  }

  /** All matching register lines (unpaged), newest first. */
  function registerRows(q: RegisterQuery) {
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
        const ownSplits = t.splits.filter((s) => s.accountId === q.accountId);
        const states = ownSplits.map((s) => s.reconcile);
        const reconcileState = states.every((x) => x === "reconciled")
          ? "reconciled"
          : states.every((x) => x === "none")
            ? "none"
            : "cleared";
        const reconcileDate =
          ownSplits
            .map((s) => s.reconcileDate ?? "")
            .sort()
            .pop() ?? "";
        const others = t.splits.filter((s) => s.accountId !== q.accountId);
        const other = others.length === 1 ? byId(list, others[0].accountId) : undefined;
        // Tags live on the Income/Expenses splits; a transfer or an opening balance shows none.
        const taggedSplits = t.splits.filter((s) => ["income", "expense"].includes(byId(list, s.accountId).type));
        const untagged = taggedSplits.some((s) => s.tagIds.length === 0);
        return {
          tags: tags.refs([...new Set(taggedSplits.flatMap((s) => s.tagIds))]),
          untagged,
          tagIds: t.splits.flatMap((s) => s.tagIds),
          importBatchId: t.importBatchId ?? 0,
          payee: payees.ref(t.payeeId),
          transactionId: t.id,
          date: t.date,
          time: t.time,
          description: t.description,
          notes: t.notes,
          counterpartId: other?.id ?? 0,
          counterpartName: other?.name ?? "",
          multiple: others.length > 1,
          splitCount: t.splits.length,
          amount: naturalSign(account.type, own),
          balance: naturalSign(account.type, raw),
          rawAmount: own,
          rawBalance: raw,
          reconcileState,
          reconcileDate,
          ...installments.refOf(t),
          ...schedules.scheduleRef(t),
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
          (!q.untagged || e.untagged) &&
          (!q.reconcile || e.reconcileState === q.reconcile) &&
          (!q.importBatchId || e.importBatchId === q.importBatchId) &&
          (!q.installmentPlanId || e.installmentPlanId === q.installmentPlanId) &&
          (!q.scheduleId || e.scheduleId === q.scheduleId),
      )
      .map(({ tagIds: _tagIds, importBatchId: _batch, ...entry }) => entry);
    return all;
  }

  const RegisterService = {
    /** Every posted transaction across accounts (Go: RegisterService.All). */
    All: (q: {
      text: string;
      amount?: number | null;
      dateFrom: string;
      dateTo: string;
      tagId: number | null;
      untagged: boolean;
      payeeId: number | null;
      accountId: number | null;
      limit: number;
      offset: number;
    }) => {
      const list = store();
      const text = foldName(q.text);
      const wanted = q.tagId ? tags.descendants(q.tagId) : [];
      const isReal = (id: number) => {
        const a = byId(list, id);
        return (a.type === "asset" || a.type === "liability") && a.parentId !== 0 && !a.placeholder;
      };
      const isFlow = (id: number) => ["income", "expense"].includes(byId(list, id).type);
      const rows = txs()
        .filter(
          (t) =>
            (!q.dateFrom || t.date >= q.dateFrom) &&
            (!q.dateTo || t.date <= q.dateTo) &&
            ((!text && !q.amount) ||
              (!!text &&
                [t.description, t.notes, payees.ref(t.payeeId)?.name ?? ""].some((v) => foldName(v).includes(text))) ||
              (!!q.amount && t.splits.reduce((sum, s) => sum + Math.max(s.raw, 0), 0) === q.amount)) &&
            (!q.payeeId || t.payeeId === q.payeeId) &&
            (!q.accountId || t.splits.some((s) => s.accountId === q.accountId)),
        )
        .map((t) => {
          const flows = t.splits.filter((s) => isFlow(s.accountId));
          const counted = q.tagId
            ? flows.filter((s) => s.tagIds.some((id) => wanted.includes(id)))
            : q.untagged
              ? flows.filter((s) => s.tagIds.length === 0)
              : flows;
          const real = t.splits.filter((s) => isReal(s.accountId)).sort((x, y) => x.raw - y.raw);
          const transfer = flows.length === 0;
          return {
            keep: (!q.tagId && !q.untagged) || counted.length > 0,
            entry: {
              transactionId: t.id,
              date: t.date,
              time: t.time,
              description: t.description,
              notes: t.notes,
              payee: payees.ref(t.payeeId),
              tags: tags.refs([...new Set(counted.flatMap((s) => s.tagIds))]),
              untagged: flows.some((s) => s.tagIds.length === 0),
              accountIds: [...new Set(real.map((s) => s.accountId))],
              accountNames: [...new Set(real.map((s) => byId(list, s.accountId).name))],
              amount: transfer
                ? Math.abs(real.find((s) => s.raw > 0)?.raw ?? 0)
                : -counted.reduce((sum, s) => sum + s.raw, 0),
              transfer,
              ...schedules.scheduleRef(t),
              ...installments.refOf(t),
            },
          };
        })
        .filter((r) => r.keep)
        .map((r) => r.entry)
        .sort(
          (x, y) =>
            y.date.localeCompare(x.date) ||
            (y.time || "").localeCompare(x.time || "") ||
            y.transactionId - x.transactionId,
        );
      return ok({
        entries: rows.slice(q.offset, q.offset + q.limit),
        total: rows.length,
        sum: rows.filter((r) => !r.transfer).reduce((s, r) => s + r.amount, 0),
      });
    },
    Upcoming: (accountId: number) => {
      const account = byId(store(), accountId);
      return ok(
        forecasts()
          .filter((t) => t.splits.some((s) => s.accountId === accountId))
          .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)
          .map((t) => ({
            transactionId: t.id,
            date: t.date,
            description: t.description,
            payee: payees.ref(t.payeeId)?.name ?? "",
            amount: t.unknownAmount
              ? null
              : naturalSign(account.type, t.splits.find((s) => s.accountId === accountId)!.raw),
            estimated: !!t.estimated,
            scheduleId: t.scheduleId ?? 0,
            ...installments.refOf(t),
          })),
      );
    },

    List: (q: RegisterQuery) => {
      if (q.limit < 1 || q.limit > 500 || q.offset < 0)
        fail("invalid_register_page", { limit: q.limit, offset: q.offset });
      const all = registerRows(q);
      return ok({ entries: all.slice(q.offset, q.offset + q.limit), total: all.length });
    },

    /** Every id matching the filters (limit and offset ignored) and the total of their Amount column. */
    SelectAll: (q: RegisterQuery) => {
      const all = registerRows(q);
      return ok({
        transactionIds: all.map((e) => e.transactionId),
        count: all.length,
        total: all.reduce((sum, e) => sum + e.amount, 0),
      });
    },

    Update: (transactionId: number, input: EntryInput) => {
      const planned = forecasts().find((t) => t.id === transactionId);
      if (planned) return updateOneOff(planned, input);
      if (input.forecast) fail("invalid_status", { transaction_id: transactionId });
      const tx = findTx(transactionId);
      if (tx.splits.length !== 2) fail("transaction_not_simple", { transaction_id: transactionId });
      const { from, to } = resolveEntry(input);
      // Omitting both tag fields keeps the tags of the Income/Expenses split; sending either replaces them.
      const kept = tx.splits.find((s) => ["income", "expense"].includes(byId(store(), s.accountId).type))?.tagIds ?? [];
      const tagIds = tagsGiven(input)
        ? entryTagIds(input.kind, input.tagIds ?? null)
        : input.kind === "transfer"
          ? []
          : kept;
      const payeeId = payees.resolve(input); // undefined leaves the payee alone
      // Splits are matched by side (debit/credit); reconciled ones need confirmation to change.
      const next = entrySplits(input, from, to, tagIds);
      const touched: number[] = [];
      tx.splits.forEach((old) => {
        const fresh = next.find((n) => n.raw > 0 === old.raw > 0)!;
        const changed = old.accountId !== fresh.accountId || old.raw !== fresh.raw;
        if (changed && old.reconcile === "reconciled") touched.push(old.id);
        if (!changed) {
          fresh.reconcile = old.reconcile;
          fresh.reconcileDate = old.reconcileDate;
        }
        fresh.id = old.id;
        fresh.memo = old.memo;
      });
      if (touched.length > 0 && !input.confirmReconciled)
        fail("reconciled_split", { transaction_id: transactionId, split_ids: touched });
      apply(tx, -1);
      Object.assign(tx, {
        date: input.date,
        time: input.time,
        description: input.description,
        notes: input.notes,
        payeeId: payeeId ?? tx.payeeId,
        splits: next,
      });
      apply(tx, 1);
      return ok(undefined);
    },

    Delete: (transactionId: number, confirmReconciled: boolean) => {
      const tx = findTx(transactionId);
      const reconciled = tx.splits.filter((s) => s.reconcile === "reconciled").map((s) => s.id);
      if (reconciled.length > 0 && !confirmReconciled)
        fail("reconciled_split", { transaction_id: transactionId, split_ids: reconciled });
      apply(tx, -1);
      txStores.set(
        ledgerId()!,
        txs().filter((t) => t !== tx),
      );
      return ok(undefined);
    },
  };

  // Validate the whole batch before writing.
  const MAX_BATCH = 50000;
  const taggable = (type: string) => type === "income" || type === "expense";
  const classOf = (type: string) => (taggable(type) ? type : "real");

  /** Refusal naming up to 50 transaction ids and the total count. */
  const refuse = (code: string, ids: number[]): never =>
    fail(code, { transaction_ids: ids.slice(0, 50), count: ids.length });

  function batchTxs(rawIds: number[]): { ids: number[]; found: MockTx[] } {
    const ids = [...new Set(rawIds)];
    if (ids.length === 0) fail("batch_empty");
    if (ids.length > MAX_BATCH) fail("batch_too_large", { max: MAX_BATCH, count: ids.length });
    const all = new Map(txs().map((t) => [t.id, t]));
    const missing = ids.filter((id) => !all.has(id));
    if (missing.length) refuse("batch_not_found", missing);
    return { ids, found: ids.map((id) => all.get(id)!) };
  }

  interface BatchInput extends PayeeInput {
    addTagIds: number[] | null;
    removeTagIds: number[] | null;
    counterpart: { registerAccountId: number; accountId: number } | null;
    date: string;
    description: string;
    confirmReconciled: boolean;
  }

  /** The split tag ids after the changes; null when a tree would get two tags on the split. */
  function applyTags(current: number[], input: BatchInput): number[] | null {
    const set = current.filter((id) => !(input.removeTagIds ?? []).includes(id));
    for (const id of input.addTagIds ?? []) if (!set.includes(id)) set.push(id);
    try {
      return tags.checkSet(set);
    } catch {
      return null;
    }
  }

  const BatchService = {
    Update: (rawIds: number[], input: BatchInput) => {
      const { ids, found } = batchTxs(rawIds ?? []);
      const add = input.addTagIds ?? [];
      const remove = input.removeTagIds ?? [];
      const hasPayee = (input.payeeId ?? null) !== null || !!(input.payeeName ?? "");
      if (!add.length && !remove.length && !input.counterpart && !input.date && !input.description && !hasPayee)
        fail("batch_no_changes");
      if (input.date && !/^\d{4}-\d{2}-\d{2}$/.test(input.date)) fail("invalid_date", { date: input.date });
      if (input.description && !input.description.trim()) fail("description_empty");
      if (input.counterpart && input.counterpart.accountId === input.counterpart.registerAccountId) {
        fail("entry_same_account", { account_id: input.counterpart.accountId });
      }

      tags.checkSet(add);
      for (const id of remove) {
        tags.ref(id);
        if (add.includes(id)) fail("batch_tag_conflict", { tag_id: id });
      }

      const list = store();
      let target: MockAccount | undefined;
      if (input.counterpart) {
        target = byId(list, input.counterpart.accountId);
        if (target.placeholder) fail("placeholder_account", { account_id: target.id });
        if (target.closed) fail("account_closed", { account_id: target.id });
        byId(list, input.counterpart.registerAccountId);
      }

      const tagChange = add.length > 0 || remove.length > 0;
      const noTagSplit: number[] = [];
      const sameTree: number[] = [];
      const notSimple: number[] = [];
      const badType: number[] = [];
      const reconciled: number[] = [];
      const tagWrites: [MockSplit, number[]][] = [];
      const moves: [MockTx, MockSplit][] = [];
      for (const tx of found) {
        if (tagChange) {
          const own = tx.splits.filter((s) => taggable(byId(list, s.accountId).type));
          for (const s of own) {
            const final = applyTags(s.tagIds, input);
            if (!final) {
              sameTree.push(tx.id);
              break;
            }
            tagWrites.push([s, final]);
          }
          if (!own.length && add.length > 0) noTagSplit.push(tx.id);
        }
        if (input.counterpart && target) {
          const reg = tx.splits.find((s) => s.accountId === input.counterpart!.registerAccountId);
          const other = tx.splits.find((s) => s !== reg);
          if (tx.splits.length !== 2 || !reg || !other || other.accountId === reg.accountId) notSimple.push(tx.id);
          else if (classOf(byId(list, other.accountId).type) !== classOf(target.type)) badType.push(tx.id);
          else if (other.accountId !== target.id) {
            if (other.reconcile === "reconciled") reconciled.push(tx.id);
            moves.push([tx, other]);
          }
        }
      }
      if (noTagSplit.length) refuse("batch_tags_not_applicable", noTagSplit);
      if (sameTree.length) refuse("batch_tag_same_tree", sameTree);
      if (notSimple.length) refuse("batch_not_simple", notSimple);
      if (badType.length) refuse("batch_counterpart_type", badType);
      if (reconciled.length && !input.confirmReconciled) refuse("batch_reconciled", reconciled);

      // Nothing can fail from here on: write.
      const payeeId = payees.resolve(input);
      for (const tx of found) {
        if (input.date) tx.date = input.date;
        if (input.description) tx.description = input.description.trim().replace(/\s+/g, " ");
        if (payeeId !== undefined) tx.payeeId = payeeId;
      }
      for (const [tx, split] of moves) {
        apply(tx, -1);
        split.accountId = target!.id;
        split.reconcile = "none";
        split.reconcileDate = "";
        apply(tx, 1);
      }
      for (const [split, final] of tagWrites) split.tagIds = final;
      return ok({ count: ids.length });
    },

    Delete: (rawIds: number[], confirmReconciled: boolean) => {
      const { ids, found } = batchTxs(rawIds ?? []);
      const reconciled = found.filter((t) => t.splits.some((s) => s.reconcile === "reconciled")).map((t) => t.id);
      if (reconciled.length && !confirmReconciled) refuse("batch_reconciled", reconciled);
      for (const tx of found) apply(tx, -1);
      const gone = new Set(ids);
      txStores.set(
        ledgerId()!,
        txs().filter((t) => !gone.has(t.id)),
      );
      return ok({ count: ids.length });
    },

    Summary: (accountId: number, rawIds: number[]) => {
      const account = byId(store(), accountId);
      const ids = [...new Set(rawIds ?? [])];
      const all = new Map(txs().map((t) => [t.id, t]));
      let raw = 0;
      let count = 0;
      for (const id of ids) {
        const own = all.get(id)?.splits.filter((s) => s.accountId === accountId) ?? [];
        if (!own.length) continue;
        count++;
        raw += own.reduce((sum, s) => sum + s.raw, 0);
      }
      return ok({ count, missing: ids.length - count, total: naturalSign(account.type, raw) });
    },
  };

  const TagService = {
    ...tags.service,
    Untagged: (limit: number, offset: number) => {
      if (limit < 1 || limit > 500 || offset < 0) fail("invalid_register_page", { limit, offset });
      const list = store();
      const items = txs()
        .slice()
        .sort(byTime)
        .reverse()
        .flatMap((t) =>
          t.splits
            .filter((s) => ["income", "expense"].includes(byId(list, s.accountId).type) && s.tagIds.length === 0)
            .map((s) => ({
              transactionId: t.id,
              splitId: s.id,
              date: t.date,
              time: t.time,
              description: t.description,
              accountId: s.accountId,
              kind: byId(list, s.accountId).type === "expense" ? "expense" : "income",
              amount: Math.abs(s.raw),
            })),
        );
      return ok({ items: items.slice(offset, offset + limit), total: items.length });
    },
  };

  const accountPath = (list: MockAccount[], id: number) => {
    const names: string[] = [];
    for (let a: MockAccount | undefined = byId(list, id); a; a = a.parentId ? byId(list, a.parentId) : undefined)
      names.unshift(a.name);
    return names.join(":");
  };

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
      const account =
        list.find((a) => a.id === s.accountId) ?? fail("account_not_found", { split: i, account_id: s.accountId });
      if (account.placeholder) fail("placeholder_account", { account_id: account.id });
      const previous = existing.find((e) => e.id === s.id);
      if (account.closed && previous?.accountId !== account.id) fail("account_closed", { account_id: account.id });
    });

    const out = given.map((s) => {
      const account = byId(list, s.accountId);
      const wantsTags = (s.tagIds?.length ?? 0) > 0;
      if (wantsTags && !["income", "expense"].includes(account.type))
        fail("split_tags_not_allowed", { account_id: account.id });
      const tagIds = wantsTags ? tags.checkSet(s.tagIds!) : [];
      const previous = existing.find((e) => e.id === s.id);
      const changed = !previous || previous.accountId !== s.accountId || previous.raw !== s.amount;
      return {
        id: previous?.id ?? 0,
        accountId: s.accountId,
        raw: s.amount,
        tagIds,
        memo: s.memo.trim(),
        reconcile: previous && !changed ? previous.reconcile : "none",
        reconcileDate: previous && !changed ? previous.reconcileDate : "",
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
      const tx = txs().find((t) => t.id === id) ?? forecasts().find((t) => t.id === id) ?? findTx(id);
      const list = store();
      return ok({
        id: tx.id,
        date: tx.date,
        time: tx.time,
        description: tx.description,
        notes: tx.notes,
        status: tx.forecast ? "forecast" : "posted",
        payeeId: tx.payeeId,
        payeeName: payees.ref(tx.payeeId)?.name ?? "",
        ...schedules.scheduleRef(tx),
        splitCount: tx.splits.length,
        splits: tx.splits.map((s) => {
          const account = byId(list, s.accountId);
          return {
            id: s.id,
            accountId: s.accountId,
            accountPath: accountPath(list, s.accountId),
            accountType: account.type,
            amount: tx.unknownAmount ? null : s.raw,
            side: tx.unknownAmount ? "" : s.raw > 0 ? "debit" : "credit",
            estimated: !!tx.estimated,
            memo: s.memo,
            reconcileState: s.reconcile,
            reconcileDate: s.reconcile === "reconciled" ? (s.reconcileDate ?? "") : "",
            tags: tags.refs(s.tagIds),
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
        date: input.date,
        time: input.time,
        description: input.description.trim(),
        notes: input.notes.trim(),
        payeeId: payeeId ?? tx.payeeId,
        splits,
      });
      apply(tx, 1);
      return ok(undefined);
    },

    Create: (input: TransactionInput) => {
      const splits = resolveSplits(input, []);
      const tx: MockTx = {
        id: entrySeq++,
        date: input.date,
        time: input.time,
        description: input.description.trim(),
        notes: input.notes.trim(),
        payeeId: payees.resolve(input) ?? 0,
        splits,
      };
      apply(tx, 1);
      txs().push(tx);
      return ok(tx.id);
    },
  };

  // Stateless reconciliation sessions.
  const DATE = /^\d{4}-\d{2}-\d{2}$/;

  function reconcilable(accountId: number, date: string) {
    const account = byId(store(), accountId);
    if (account.type !== "asset" && account.type !== "liability")
      fail("reconcile_account_type", { account_id: accountId, type: account.type });
    if (!DATE.test(date)) fail("invalid_date", { date });
    return account;
  }

  function candidatesOf(account: MockAccount, date: string) {
    return txs()
      .filter((t) => t.date <= date)
      .sort(byTime)
      .flatMap((t) =>
        t.splits.filter((s) => s.accountId === account.id && s.reconcile !== "reconciled").map((s) => ({ t, s })),
      );
  }

  function reconciledBalance(account: MockAccount) {
    return naturalSign(
      account.type,
      txs()
        .flatMap((t) => t.splits)
        .filter((s) => s.accountId === account.id && s.reconcile === "reconciled")
        .reduce((sum, s) => sum + s.raw, 0),
    );
  }

  const ReconcileService = {
    Start: (accountId: number, statementDate: string, statementBalance: number) => {
      const account = reconcilable(accountId, statementDate);
      const reconciled = reconciledBalance(account);
      const dates = txs()
        .flatMap((t) => t.splits)
        .filter((s) => s.accountId === accountId && s.reconcile === "reconciled")
        .map((s) => s.reconcileDate ?? "");
      const candidates = candidatesOf(account, statementDate).map(({ t, s }) => ({
        splitId: s.id,
        transactionId: t.id,
        date: t.date,
        time: t.time,
        description: t.description,
        payeeName: payees.ref(t.payeeId)?.name ?? "",
        amount: naturalSign(account.type, s.raw),
        cleared: s.reconcile === "cleared",
      }));
      const clearedTotal = candidates.filter((c) => c.cleared).reduce((sum, c) => sum + c.amount, 0);
      return ok({
        accountId,
        statementDate,
        statementBalance,
        reconciledBalance: reconciled,
        lastReconcileDate: dates.sort().pop() ?? "",
        candidates,
        clearedTotal,
        difference: statementBalance - (reconciled + clearedTotal),
      });
    },

    Finish: (accountId: number, statementDate: string, statementBalance: number, markedSplitIds: number[]) => {
      const account = reconcilable(accountId, statementDate);
      const ids = [...new Set(markedSplitIds ?? [])];
      const byIdMap = new Map(candidatesOf(account, statementDate).map(({ s }) => [s.id, s]));
      let marked = 0;
      for (const id of ids) {
        const split = byIdMap.get(id);
        if (!split) fail("reconcile_invalid_split", { split_id: id });
        marked += naturalSign(account.type, split.raw);
      }
      const reconciled = reconciledBalance(account);
      const difference = statementBalance - (reconciled + marked);
      if (difference !== 0) {
        fail("reconcile_difference", {
          difference,
          statement_balance: statementBalance,
          reconciled_balance: reconciled,
          marked_total: marked,
        });
      }
      for (const id of ids) {
        const split = byIdMap.get(id)!;
        split.reconcile = "reconciled";
        split.reconcileDate = statementDate;
      }
      return ok({ reconciled: ids.length, reconciledBalance: reconciled + marked });
    },

    SetCleared: (accountId: number, transactionIds: number[], cleared: boolean, confirmReconciled: boolean) => {
      byId(store(), accountId);
      const state = cleared ? "cleared" : "none";
      const wanted = new Set(transactionIds ?? []);
      const own = txs()
        .filter((t) => wanted.has(t.id))
        .flatMap((t) => t.splits.filter((s) => s.accountId === accountId).map((s) => ({ t, s })));
      const reconciled = own.filter(({ s }) => s.reconcile === "reconciled");
      if (reconciled.length > 0 && !confirmReconciled) {
        fail("reconciled_split", {
          split_ids: reconciled.map(({ s }) => s.id),
          transaction_ids: [...new Set(reconciled.map(({ t }) => t.id))],
        });
      }
      const todo = own.filter(({ s }) => s.reconcile !== state);
      for (const { s } of todo) {
        s.reconcile = state;
        s.reconcileDate = "";
      }
      return ok(todo.length);
    },
  };

  /** Posted figures only, natural signs, month to date. */
  /** Open statement for a card with a configured cycle; null otherwise. */
  function homeStatement(a: MockAccount) {
    if (a.subtype !== "credit_card" || !a.closingDay || !a.dueDay) return null;
    const s = statementView(a.id, statementOf(cardCalendar(a.id), todayIso()), todayIso());
    return { total: s.total, due: s.due, end: s.end };
  }

  const homeDashboard = createHomeDashboardBackend({
    ledgerId,
    accounts: () => store(),
    today: () => todayIso(),
    due: (days) => ScheduleService.Due(days) as never,
    statement: (cardId, month, today) => statementView(cardId, month, today),
  });

  const HomeService = {
    ...homeDashboard,
    Summary: () => {
      const list = store();
      const d = new Date();
      const pad = (n: number) => String(n).padStart(2, "0");
      const today = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
      const monthStart = `${today.slice(0, 8)}01`;
      const real = (type: string) => type === "asset" || type === "liability";

      const rows = list
        .filter((a) => real(a.type) && !a.placeholder && ((!a.hidden && !a.closed) || a.raw !== 0))
        .map((a) => {
          const parent = list.find((p) => p.id === a.parentId);
          return {
            id: a.id,
            name: a.name,
            group: parent && parent.parentId !== 0 ? parent.name : "",
            subtype: a.subtype,
            balance: naturalSign(a.type, a.raw),
            type: a.type,
            statement: homeStatement(a),
          };
        })
        .sort((x, y) => x.group.localeCompare(y.group) || x.name.localeCompare(y.name) || x.id - y.id);
      const view = ({ type: _type, ...rest }: (typeof rows)[number]) => rest;
      const assets = rows.filter((r) => r.type === "asset").map(view);
      const liabilities = rows.filter((r) => r.type === "liability").map(view);
      const rawTotal = (type: string) => list.filter((a) => a.type === type).reduce((sum, a) => sum + a.raw, 0);
      const assetsTotal = rawTotal("asset");
      const liabilitiesTotal = -rawTotal("liability");

      let income = 0;
      let expenses = 0;
      const perAccount = new Map<number, number>();
      let untaggedCount = 0;
      for (const t of txs()) {
        const inMonth = t.date >= monthStart && t.date <= today;
        let counted = false; // the count is of transactions, like the to-review list
        for (const s of t.splits) {
          const type = byId(list, s.accountId).type;
          if (inMonth && type === "income") income -= s.raw;
          if (inMonth && type === "expense") expenses += s.raw;
          if ((type === "income" || type === "expense") && s.tagIds.length === 0) {
            if (!counted) untaggedCount++;
            counted = true;
            for (const o of t.splits) {
              if (o !== s && real(byId(list, o.accountId).type))
                perAccount.set(o.accountId, (perAccount.get(o.accountId) ?? 0) + 1);
            }
          }
        }
      }
      let top = 0;
      let topCount = 0;
      for (const [id, n] of perAccount) if (n > topCount || (n === topCount && id < top)) [top, topCount] = [id, n];

      return ok({
        assets,
        liabilities,
        assetsTotal,
        liabilitiesTotal,
        netWorth: assetsTotal - liabilitiesTotal,
        monthStart,
        today,
        income,
        expenses,
        result: income - expenses,
        untaggedCount,
        untaggedAccountId: top,
        untaggedInAccount: topCount,
      });
    },
  };

  const PayeeService = payees.service;

  const isTaggable = (type: string) => type === "income" || type === "expense";
  const isReal = (type: string) => type === "asset" || type === "liability";

  const rules = createRuleBackend(ledgerId, {
    tag: (id) => {
      try {
        return { rootId: tags.rootOf(id) };
      } catch {
        return undefined;
      }
    },
    payeeName: (id) => {
      if (!id) return undefined;
      try {
        return payees.ref(id)?.name;
      } catch {
        return undefined;
      }
    },
    accountType: (id) => store().find((a) => a.id === id)?.type,
    candidates: () => {
      const list = store();
      return txs()
        .map((t) => {
          const types = t.splits.map((s) => byId(list, s.accountId).type);
          const taggable = t.splits.filter((_, i) => isTaggable(types[i]));
          const real = t.splits.filter((_, i) => isReal(types[i]));
          if (taggable.length !== 1) return null;
          return {
            txId: t.id,
            date: t.date,
            time: t.time,
            description: t.description,
            payeeId: t.payeeId,
            amount: -taggable[0].raw,
            accountId: real.length === 1 ? real[0].accountId : 0,
            split: taggable[0],
          };
        })
        .filter((c): c is NonNullable<typeof c> => c !== null)
        .sort((a, b) => b.date.localeCompare(a.date) || b.time.localeCompare(a.time) || b.txId - a.txId);
    },
    setPayee: (txId, payeeId) => {
      const t = txs().find((x) => x.id === txId);
      if (t) t.payeeId = payeeId;
    },
  });
  const { RuleService } = rules;

  const { ImportService, recorded, suggestFor } = createImportBackend(ledgerId, {
    payees,
    rules,
    account: (id) => store().find((a) => a.id === id),
    balanceOn: (accountId, date) =>
      txs().reduce(
        (sum, t) =>
          t.date <= date ? sum + t.splits.filter((s) => s.accountId === accountId).reduce((n, s) => n + s.raw, 0) : sum,
        0,
      ),
    // Opening balances are excluded from duplicate candidates.
    entriesOf: (accountId) =>
      txs()
        .filter((t) => t.splits.some((s) => s.accountId === accountId) && !isOpening(t))
        .map((t) => ({
          id: t.id,
          date: t.date,
          amount: t.splits.filter((s) => s.accountId === accountId).reduce((n, s) => n + s.raw, 0),
        })),
    linkable: (txId, accountId, amount) => {
      const t = txs().find((x) => x.id === txId);
      if (!t || t.splits.length !== 2) return false;
      const list = store();
      return t.splits.some((s, i) => {
        const other = t.splits[1 - i];
        const own = byId(list, s.accountId);
        const real = byId(list, other.accountId);
        return (
          s.raw === amount &&
          other.raw === -amount &&
          (own.type === "income" || own.type === "expense") &&
          (real.type === "asset" || real.type === "liability") &&
          real.id !== accountId
        );
      });
    },
    post: (batchId, accountId, line) => {
      const list = store();
      const type = line.amount >= 0 ? "income" : "expense";
      const counterpart = line.counterpartId
        ? byId(list, line.counterpartId)
        : list.find((a) => a.parentId === 0 && a.type === type)!;
      const tx: MockTx = {
        id: entrySeq++,
        date: line.date,
        time: "",
        description: line.description,
        notes: "",
        payeeId: line.payeeId,
        splits: [mkSplit(accountId, line.amount), mkSplit(counterpart.id, -line.amount, [...line.tagIds])],
        importBatchId: batchId,
      };
      apply(tx, 1);
      txs().push(tx);
      return tx.id;
    },
    link: (txId, accountId, amount) => {
      const list = store();
      const t =
        txs().find((x) => x.id === txId) ??
        fail("import_transfer_not_eligible", { transaction_id: txId, account_id: accountId });
      const split = t.splits.find(
        (s) => s.raw === amount && ["income", "expense"].includes(byId(list, s.accountId).type),
      );
      if (!split) fail("import_transfer_not_eligible", { transaction_id: txId, account_id: accountId });
      const before = { splitId: split!.id, previousAccountId: split!.accountId, previousTagIds: [...split!.tagIds] };
      apply(t, -1);
      split!.accountId = accountId;
      split!.tagIds = [];
      split!.reconcile = "none";
      apply(t, 1);
      return before;
    },
    transaction: (txId) => {
      const t = txs().find((x) => x.id === txId);
      if (!t) return undefined;
      const list = store();
      return {
        date: t.date,
        time: t.time,
        description: t.description,
        notes: t.notes,
        payeeId: t.payeeId,
        importBatchId: t.importBatchId ?? 0,
        planId: t.planId ?? 0,
        planNo: t.planNo ?? 0,
        splits: t.splits.map((s) => ({
          id: s.id,
          accountId: s.accountId,
          accountType: byId(list, s.accountId).type,
          raw: s.raw,
          reconciled: s.reconcile === "reconciled",
          tagIds: [...s.tagIds],
        })),
      };
    },
    remove: (txId) => {
      const list = txs();
      const at = list.findIndex((x) => x.id === txId);
      if (at < 0) return;
      apply(list[at], -1);
      list.splice(at, 1);
    },
    cardPlans: (cardId) => installments.cardPlans(cardId),
    startPlan: (txId) => installments.startFromLine(txId),
    postDiscount: (batchId, planId, line) => installments.postDiscount(batchId, planId, line),
    planRemovable: (planId, deleted) => installments.removable(planId, deleted),
    dropPlan: (planId) => installments.dropIfOnlyForecasts(planId),
    forecasts: (accountId) =>
      forecasts()
        .filter((t) => t.scheduleId && t.splits.length === 2 && t.splits.some((s) => s.accountId === accountId))
        .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)
        .map((t) => {
          const idx = t.splits.findIndex((s) => s.accountId === accountId);
          return {
            id: t.id,
            date: t.date,
            description: t.description,
            payeeId: t.payeeId,
            payeeName: payees.ref(t.payeeId)?.name ?? "",
            amount: t.unknownAmount ? null : t.splits[idx].raw,
            expectedSign: idx === 0 ? 1 : -1,
            estimated: !!t.estimated,
            scheduleId: t.scheduleId!,
          };
        }),
    promote: (batchId, accountId, txId, line) => {
      const t = forecasts().find((x) => x.id === txId);
      const mine = t ? t.splits.findIndex((s) => s.accountId === accountId) : -1;
      if (!t || mine < 0 || t.splits.length !== 2 || (mine === 0) !== line.amount > 0)
        fail("import_forecast_mismatch", { transaction_id: txId, account_id: accountId });
      const original = structuredClone(t);
      const other = 1 - mine;
      t.splits[mine].raw = line.amount;
      t.splits[other].raw = -line.amount;
      t.date = line.date;
      t.description = line.description;
      if (line.payeeId) t.payeeId = line.payeeId;
      const tagged = ["income", "expense"].includes(byId(store(), t.splits[other].accountId).type) ? other : -1;
      if (line.tagIds.length > 0 && tagged >= 0) t.splits[tagged].tagIds = [...line.tagIds];
      t.forecast = false;
      t.unknownAmount = false;
      t.estimated = false;
      t.importBatchId = batchId;
      const fl = forecasts();
      fl.splice(fl.indexOf(t), 1);
      apply(t, 1);
      txs().push(t);
      return () => {
        apply(t, -1);
        const posted = txs();
        posted.splice(posted.indexOf(t), 1);
        Object.assign(t, original);
        forecasts().push(t);
      };
    },
    unlink: (txId, splitId, accountId, tagIds) => {
      const t = txs().find((x) => x.id === txId);
      const split = t?.splits.find((s) => s.id === splitId);
      if (!t || !split) return;
      const account = store().find((a) => a.id === accountId);
      const back =
        account && !account.placeholder
          ? account.id
          : store().find((a) => a.parentId === 0 && a.type === (split.raw < 0 ? "income" : "expense"))!.id;
      apply(t, -1);
      split.accountId = back;
      split.tagIds = tagIds.filter((id) => {
        try {
          return !!tags.ref(id); // tags deleted since the link are not restored
        } catch {
          return false;
        }
      });
      split.reconcile = "none";
      apply(t, 1);
    },
    rootId: (type) => store().find((a) => a.parentId === 0 && a.type === type)!.id,
    accountName: (id) => store().find((a) => a.id === id)?.name ?? "",
    history: () => {
      const list = store();
      const exists = (id: number) => {
        try {
          return !!tags.ref(id);
        } catch {
          return false;
        }
      };
      return [...txs()]
        .sort((a, b) => a.date.localeCompare(b.date) || a.time.localeCompare(b.time) || a.id - b.id)
        .flatMap((t) =>
          t.splits
            .filter((s) => isTaggable(byId(list, s.accountId).type))
            .map((s) => ({ description: t.description, payeeId: t.payeeId, tagIds: s.tagIds.filter(exists) }))
            .filter((h) => h.tagIds.length > 0),
        );
    },
    checkTags: (tagIds) => {
      tags.checkSet(tagIds); // fails with tag_not_found / tag_same_tree
    },
  });

  const { ReviewService } = createReviewBackend({
    transactions: () =>
      txs().map((t) => ({
        id: t.id,
        date: t.date,
        time: t.time,
        description: t.description,
        notes: t.notes,
        payeeId: t.payeeId,
        importBatchId: t.importBatchId,
        splits: t.splits.map((s) => ({
          id: s.id,
          accountId: s.accountId,
          accountType: byId(store(), s.accountId).type,
          raw: s.raw,
          tagIds: s.tagIds,
        })),
      })),
    accountPath: (id) => {
      const list = store();
      const names: string[] = [];
      for (let a = list.find((x) => x.id === id); a; a = list.find((x) => x.id === a!.parentId)) {
        if (a.parentId === 0 && a.placeholder && names.length > 0) break;
        names.unshift(a.name);
      }
      return names.join(" > ");
    },
    payee: (id) => payees.ref(id),
    tagRef: (id) => {
      try {
        return tags.ref(id);
      } catch {
        return undefined;
      }
    },
    checkTags: (tagIds) => tags.checkSet(tagIds),
    recorded,
    suggest: suggestFor,
    setSplitTags: (txId, splitId, tagIds) => {
      const split = txs()
        .find((t) => t.id === txId)
        ?.splits.find((s) => s.id === splitId);
      if (split) split.tagIds = tagIds;
    },
  });

  const todayIso = () => {
    const override = (globalThis as { __mockToday?: string }).__mockToday;
    if (override) return override;
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  };

  /** The card's cycle, or card-cycle errors when unconfigured. */
  function cardCalendar(accountId: number) {
    const a = store().find((x) => x.id === accountId);
    if (!a || a.subtype !== "credit_card") fail("card_not_a_card", { account_id: accountId });
    if (!a.closingDay || !a.dueDay) fail("card_cycle_missing", { account_id: accountId });
    return { closingDay: a.closingDay, dueDay: a.dueDay, actual: a.stated ?? {} };
  }

  /** Splits on the card; `spending` flags whether the tx also has an Income/Expenses split. */
  function cardTransactions(accountId: number) {
    const list = store();
    const type = (id: number) => list.find((a) => a.id === id)?.type;
    return [...txs(), ...forecasts()]
      .map((t) => {
        const split = t.splits.find((sp) => sp.accountId === accountId);
        if (!split) return null;
        const spending = t.splits.some(
          (sp) => sp !== split && (type(sp.accountId) === "income" || type(sp.accountId) === "expense"),
        );
        return { tx: t, raw: split.raw, spending, forecast: !!t.forecast };
      })
      .filter((x): x is { tx: MockTx; raw: number; spending: boolean; forecast: boolean } => x !== null);
  }

  function statementView(accountId: number, month: string, today: string) {
    const cal = cardCalendar(accountId);
    const { start, end } = cardPeriod(cal, month);
    const inRange = cardTransactions(accountId).filter((x) => x.spending && x.tx.date >= start && x.tx.date <= end);
    const inside = inRange.filter((x) => !x.forecast);
    const planned = inRange.filter((x) => x.forecast);
    const computed = `${month}-${String(Math.min(cal.closingDay, new Date(Date.UTC(+month.slice(0, 4), +month.slice(5), 0)).getUTCDate())).padStart(2, "0")}`;
    const statedClosing = cal.actual[month]?.closing ?? "";
    return {
      month,
      start,
      end,
      due: cardDue(cal, month),
      state: end >= today ? "open" : "closed",
      total: -inside.reduce((sum, x) => sum + x.raw, 0),
      forecast: -planned.filter((x) => !x.tx.unknownAmount).reduce((sum, x) => sum + x.raw, 0),
      forecastCount: planned.length,
      forecastUnknown: planned.filter((x) => x.tx.unknownAmount).length,
      postedCount: inside.length,
      ...paymentFields(accountId, month, -inside.reduce((sum, x) => sum + x.raw, 0)),
      bankClosing: statedClosing && statedClosing !== computed ? statedClosing : "",
      daysLeft: Math.round((Date.parse(end) - Date.parse(today)) / 86_400_000),
    };
  }

  // Links pointing to deleted transactions are ignored (matching ON DELETE CASCADE).
  const payLinks = new Map<string, { cardId: number; month: string; txId: number }[]>();
  function links() {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    const live = (payLinks.get(id) ?? []).filter((l) => txs().some((t) => t.id === l.txId));
    payLinks.set(id, live);
    return live;
  }
  const cardSplit = (accountId: number, txId: number) =>
    txs()
      .find((t) => t.id === txId)
      ?.splits.find((s) => s.accountId === accountId);

  function paymentFields(accountId: number, month: string, total: number) {
    const mine = links().filter((l) => l.cardId === accountId && l.month === month);
    const paid = mine.reduce((sum, l) => sum + (cardSplit(accountId, l.txId)?.raw ?? 0), 0);
    return {
      paid,
      paidCount: mine.length,
      remaining: total - paid,
      paymentState: mine.length === 0 ? "" : paid >= total ? "paid" : "partial",
    };
  }

  const paymentView = (accountId: number, txId: number) => {
    const t = txs().find((x) => x.id === txId)!;
    return { transactionId: t.id, date: t.date, description: t.description, amount: cardSplit(accountId, txId)!.raw };
  };

  function checkMonth(month: string) {
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) fail("statement_not_found", { month });
  }

  function requireCard(accountId: number) {
    const a = store().find((x) => x.id === accountId);
    if (!a || a.subtype !== "credit_card") fail("card_not_a_card", { account_id: accountId });
    return a;
  }

  const CardService = {
    Pay: (input: {
      cardId: number;
      month: string;
      fromId: number;
      date: string;
      amount: number;
      description: string;
    }) => {
      if (input.amount <= 0) fail("amount_not_positive", { amount: input.amount });
      checkMonth(input.month);
      requireCard(input.cardId);
      const from =
        store().find((x) => x.id === input.fromId) ?? fail("account_not_found", { account_id: input.fromId });
      if (from.type !== "asset") fail("statement_payment_account_invalid", { account_id: input.fromId });
      return EntryService.Create({
        kind: "transfer",
        amount: input.amount,
        fromId: input.fromId,
        toId: input.cardId,
        date: input.date,
        time: "",
        description: input.description,
        notes: "",
      } as unknown as EntryInput).then((txId) => {
        links().push({ cardId: input.cardId, month: input.month, txId });
        return txId;
      });
    },

    StatementPayments: (accountId: number, month: string) => {
      cardCalendar(accountId);
      return ok(
        links()
          .filter((l) => l.cardId === accountId && l.month === month)
          .map((l) => paymentView(accountId, l.txId))
          .sort((a, b) => a.date.localeCompare(b.date) || a.transactionId - b.transactionId),
      );
    },

    SuggestedPayments: (accountId: number, month: string) => {
      const cal = cardCalendar(accountId);
      const from = cardClosing(cal, month);
      const until = addDays(cardDue(cal, month), 45);
      const list = store();
      const type = (id: number) => list.find((a) => a.id === id)?.type;
      const linked = new Set(links().map((l) => l.txId));
      return ok(
        cardTransactions(accountId)
          .filter((x) => !x.spending && x.raw > 0 && x.tx.date >= from && x.tx.date <= until && !linked.has(x.tx.id))
          .filter((x) => x.tx.splits.some((s) => s.accountId !== accountId && type(s.accountId) === "asset"))
          .sort((a, b) => a.tx.date.localeCompare(b.tx.date) || a.tx.id - b.tx.id)
          .map((x) => paymentView(accountId, x.tx.id)),
      );
    },

    LinkPayment: (accountId: number, month: string, txId: number) => {
      checkMonth(month);
      requireCard(accountId);
      if (links().some((l) => l.txId === txId)) fail("statement_payment_linked_already", { transaction_id: txId });
      const isPayment = cardTransactions(accountId).some((x) => x.tx.id === txId && !x.spending && x.raw > 0);
      if (!isPayment) fail("statement_payment_not_a_payment", { transaction_id: txId });
      links().push({ cardId: accountId, month, txId });
      return ok(undefined);
    },

    UnlinkPayment: (txId: number) => {
      const list = links();
      const at = list.findIndex((l) => l.txId === txId);
      if (at < 0) fail("statement_payment_not_linked", { transaction_id: txId });
      list.splice(at, 1);
      return ok(undefined);
    },

    Statements: (accountId: number) => {
      const cal = cardCalendar(accountId);
      const today = todayIso();
      const openMonth = statementOf(cal, today);
      const open = { ...statementView(accountId, openMonth, today), state: "open" };
      const all = cardTransactions(accountId);
      const closed: ReturnType<typeof statementView>[] = [];
      const future: ReturnType<typeof statementView>[] = [];
      if (all.length) {
        const first = statementOf(cal, all.map((x) => x.tx.date).sort()[0]);
        for (let m = addMonths(openMonth, -1); m >= first; m = addMonths(m, -1)) {
          const view = statementView(accountId, m, today);
          if (view.postedCount + view.forecastCount > 0) closed.push(view);
        }
        const last = all
          .map((x) => x.tx.date)
          .sort()
          .pop()!;
        for (let i = 1; i <= 12; i++) {
          const m = addMonths(openMonth, i);
          if (cardPeriod(cal, m).start > last) break;
          const view = statementView(accountId, m, today);
          if (view.forecastCount > 0) future.push({ ...view, state: "open" });
        }
      }
      return ok({ accountId, closingDay: cal.closingDay, dueDay: cal.dueDay, open, future, closed });
    },

    StatementRows: (accountId: number, month: string) => {
      const cal = cardCalendar(accountId);
      const { start, end } = cardPeriod(cal, month);
      const rows = cardTransactions(accountId)
        .filter((x) => x.tx.date >= start && x.tx.date <= end)
        .sort((a, b) => a.tx.date.localeCompare(b.tx.date) || a.tx.time.localeCompare(b.tx.time) || a.tx.id - b.tx.id)
        .map((x) => ({
          transactionId: x.tx.id,
          date: x.tx.date,
          time: x.tx.time,
          description: x.tx.description,
          payee: payees.ref(x.tx.payeeId)?.name ?? "",
          amount: x.tx.unknownAmount ? null : -x.raw,
          forecast: x.forecast,
          payment: !x.spending,
          ...schedules.scheduleRef(x.tx),
          ...installments.refOf(x.tx),
        }));
      return ok(rows);
    },
  };

  const cashFlow = createCashFlowBackend({
    accounts: () => store(),
    posted: () => txs(),
    forecasts: () => forecasts(),
    today: () => todayIso(),
    calendar: (cardId) => {
      const a = store().find((x) => x.id === cardId);
      return a && a.closingDay && a.dueDay
        ? { closingDay: a.closingDay, dueDay: a.dueDay, actual: a.stated ?? {} }
        : null;
    },
    statement: (cardId, month, today) => statementView(cardId, month, today),
  });
  const budgetFeed = { forecasts: () => forecasts(), accounts: () => store(), tags: () => tags.all() };
  return {
    budgetFeed,
    AccountService,
    BatchService,
    ReportService: { ...reports.service, ...cashFlow },
    CardService,
    EntryService,
    HomeService,
    ImportService,
    InstallmentService,
    ScheduleService,
    PayeeService,
    RegisterService,
    ReconcileService,
    ReviewService,
    RuleService,
    TagService,
    TransactionService,
  };
}
