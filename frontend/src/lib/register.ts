import { formatBRL, formatDate } from "./format";
import { m } from "./paraglide/messages";
import type { PayeeSelection } from "./payees";
import type { EntryKind } from "./quickEntry.svelte";

export const REGISTER_PREFIX = "/contas/";

/** Filters a register link can open with (the Home summary links to "untagged"). */
export interface RegisterLink {
  /** Shows the entries with this tag or one of its descendants. */
  tagId?: number;
  /** Shows only the entries without tags. */
  untagged?: boolean;
  /** Shows only the entries of this payee. */
  payeeId?: number;
  /** Shows only the entries created by this import batch (the import screen links here). */
  batchId?: number;
  /** Shows only the transactions of this installment plan (the plan dialog links here). */
  planId?: number;
  /** Shows only the transactions of this schedule (Planejar's "Ver lançamentos" links here). */
  scheduleId?: number;
  /** Period (YYYY-MM-DD, inclusive): `de` and `ate` in the path (used by reports). */
  from?: string;
  to?: string;
  /** The entry to select once the register shows it (the command bar's search links here). */
  transactionId?: number;
}

/** The hash path of an account's register, optionally with filters (`?tag=12`, `?sem-tags=1`). */
export function registerPath(accountId: number, link: RegisterLink = {}): string {
  const params = new URLSearchParams();
  if (link.untagged) params.set("sem-tags", "1");
  else if (link.tagId) params.set("tag", String(link.tagId));
  if (link.payeeId) params.set("favorecido", String(link.payeeId));
  if (link.batchId) params.set("importacao", String(link.batchId));
  if (link.planId) params.set("compra", String(link.planId));
  if (link.scheduleId) params.set("agendamento", String(link.scheduleId));
  if (link.from) params.set("de", link.from);
  if (link.to) params.set("ate", link.to);
  if (link.transactionId) params.set("lancamento", String(link.transactionId));
  const query = params.toString();
  return `${REGISTER_PREFIX}${accountId}${query ? `?${query}` : ""}`;
}

/** The filters carried by a register path; empty for anything else. */
export function registerLinkFromPath(path: string): RegisterLink {
  const params = new URLSearchParams(path.split("?")[1] ?? "");
  const link: RegisterLink = {};
  const id = (value: string | null) =>
    value !== null && /^[0-9]+$/.test(value) && Number(value) > 0 ? Number(value) : undefined;
  if (params.get("sem-tags") === "1") link.untagged = true;
  else {
    const tagId = id(params.get("tag"));
    if (tagId) link.tagId = tagId;
  }
  const payeeId = id(params.get("favorecido"));
  if (payeeId) link.payeeId = payeeId;
  const batchId = id(params.get("importacao"));
  if (batchId) link.batchId = batchId;
  const planId = id(params.get("compra"));
  if (planId) link.planId = planId;
  const scheduleId = id(params.get("agendamento"));
  if (scheduleId) link.scheduleId = scheduleId;
  const date = (value: string | null) => (value !== null && /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : undefined);
  const from = date(params.get("de"));
  if (from) link.from = from;
  const to = date(params.get("ate"));
  if (to) link.to = to;
  const transactionId = id(params.get("lancamento"));
  if (transactionId) link.transactionId = transactionId;
  return link;
}

/** The account id of a register path (a query string is ignored), or null when the path is not one. */
export function accountIdFromPath(path: string): number | null {
  if (!path.startsWith(REGISTER_PREFIX)) return null;
  const rest = path.slice(REGISTER_PREFIX.length).split("?")[0];
  if (!/^\d+$/.test(rest)) return null;
  const id = Number(rest);
  return id > 0 ? id : null;
}

export interface EntryForm {
  kind: EntryKind;
  amount: number;
  mainAmount?: number;
  fromQuantity?: number;
  toQuantity?: number;
  fromId: number;
  toId: number;
  date: string;
  time: string;
  description: string;
  notes: string;
  /** The tags; always sent on an edit (an empty list clears them). */
  tagIds: number[];
  /** The payee (id > 0), or null for none. */
  payee: PayeeSelection;
  /** Set for a one-off forecast: the form edits it as one (its amount is 0 while unknown). */
  amountState?: "fixed" | "estimated" | "unknown";
}

/** The parts of TransactionService.Get a one-off forecast's edit form reads. */
export interface ForecastDetail {
  id: number;
  date: string;
  time: string;
  description: string;
  notes: string;
  payeeId: number;
  payeeName: string;
  splits:
    | {
        accountId: number;
        accountType: string;
        amount: number | null;
        quantity?: number | null;
        estimated: boolean;
        tags?: { id: number }[] | null;
      }[]
    | null;
}

/**
 * The simple form of a two-split one-off forecast. The entry form writes the debit (To) split
 * first; when both amounts are known their signs decide. `isRoot` tells the Expenses and Income
 * roots, which the form shows as account 0. Null when it does not fit the simple form.
 */
export function forecastEntryForm(d: ForecastDetail, isRoot: (accountId: number) => boolean): EntryForm | null {
  if (d.splits?.length !== 2) return null;
  let [to, from] = d.splits;
  if (to.amount !== null && from.amount !== null && to.amount < from.amount) [to, from] = [from, to];
  const real = (s: { accountType: string }) => s.accountType === "asset" || s.accountType === "liability";
  let kind: EntryKind;
  if (to.accountType === "expense" && real(from)) kind = "expense";
  else if (from.accountType === "income" && real(to)) kind = "income";
  else if (real(to) && real(from)) kind = "transfer";
  else return null;
  const mainAmount = Math.abs(to.amount ?? from.amount ?? 0);
  const fromQty = Math.abs(from.quantity ?? mainAmount);
  const toQty = Math.abs(to.quantity ?? mainAmount);
  const amount = kind === "expense" ? fromQty : kind === "income" ? toQty : mainAmount;
  const unknown = to.amount === null;
  const tagged = kind === "expense" ? to : kind === "income" ? from : null;
  return {
    kind,
    amount,
    mainAmount,
    fromQuantity: fromQty,
    toQuantity: toQty,
    fromId: isRoot(from.accountId) ? 0 : from.accountId,
    toId: isRoot(to.accountId) ? 0 : to.accountId,
    date: d.date,
    time: d.time,
    description: d.description,
    notes: d.notes,
    tagIds: (tagged?.tags ?? []).map((t) => t.id),
    payee: d.payeeId ? { id: d.payeeId, name: d.payeeName } : null,
    amountState: unknown ? "unknown" : to.estimated || from.estimated ? "estimated" : "fixed",
  };
}

export interface AccountRef {
  id: number;
  type: string;
  root: boolean;
}

export interface EntryLine {
  splitCount: number;
  multiple: boolean;
  rawAmount: number;
  mainAmount?: number;
  date: string;
  time: string;
  description: string;
  notes: string;
  tags?: { id: number }[] | null;
  payee?: { id: number; name: string } | null;
}

const isReal = (a: AccountRef) => a.type === "asset" || a.type === "liability";

/**
 * Derives the simple edit form from a register line of `account` whose other side is `counterpart`.
 * A positive raw amount means this account was debited (it is the "foi para" side). Returns null
 * when the line cannot be edited with the simple form: more than two splits, or accounts that do
 * not fit Gastei/Recebi/Transferi (for example an opening balance against Equity).
 * The Expenses and Income roots stand in as account 0, like the form's defaults.
 */
export function entryToForm(
  line: EntryLine,
  account: AccountRef,
  counterpart: AccountRef | undefined,
): EntryForm | null {
  if (line.splitCount !== 2 || line.multiple || !counterpart || line.rawAmount === 0) return null;
  const debited = line.rawAmount > 0;
  const from = debited ? counterpart : account;
  const to = debited ? account : counterpart;

  let kind: EntryKind;
  if (isReal(from) && to.type === "expense") kind = "expense";
  else if (from.type === "income" && isReal(to)) kind = "income";
  else if (isReal(from) && isReal(to)) kind = "transfer";
  else return null;

  const amount = Math.abs(line.rawAmount);
  const mainAmt = line.mainAmount !== undefined ? Math.abs(line.mainAmount) : amount;
  return {
    kind,
    amount,
    ...(mainAmt !== amount ? { mainAmount: mainAmt } : {}),
    fromId: from.root ? 0 : from.id,
    toId: to.root ? 0 : to.id,
    date: line.date,
    time: line.time,
    description: line.description,
    notes: line.notes,
    tagIds: kind === "transfer" ? [] : (line.tags ?? []).map((t) => t.id),
    payee: line.payee ? { id: line.payee.id, name: line.payee.name } : null,
  };
}

/** Whether a line is an incoming or outgoing transfer between own accounts (shown muted). */
export function isTransferLine(counterpart: AccountRef | undefined): boolean {
  return !!counterpart && isReal(counterpart);
}

/** The rows to render for a scroll position, with some overscan, clamped to the list. */
export function visibleRange(scrollTop: number, viewport: number, rowHeight: number, total: number, overscan = 6) {
  if (total <= 0 || rowHeight <= 0) return { start: 0, end: 0 };
  const first = Math.floor(scrollTop / rowHeight);
  const last = Math.ceil((scrollTop + viewport) / rowHeight);
  const end = Math.min(total, last + overscan);
  return { start: Math.min(end, Math.max(0, first - overscan)), end };
}

/** Fetches several pages at once and returns them by page number with the total of the last answer. */
export async function fetchPages<T>(
  pages: number[],
  fetch: (page: number) => Promise<{ entries: T[] | null; total: number }>,
): Promise<{ pages: Map<number, T[]>; total: number }> {
  const results = await Promise.all(pages.map(fetch));
  return {
    pages: new Map(pages.map((page, i) => [page, results[i].entries ?? []])),
    total: results.at(-1)?.total ?? 0,
  };
}

/**
 * The pages after a keep-place reload: the fresh pages win, pages loaded while it ran stay, and
 * stale pages still in view stay on screen until refetched (`refetch`), so nothing blanks.
 */
export function mergeReload<T>(
  old: Map<number, T[]>,
  fresh: Map<number, T[]>,
  loadedSince: Set<number>,
  inView: number[],
): { pages: Map<number, T[]>; refetch: number[] } {
  const keep = (p: number) => !fresh.has(p) && (loadedSince.has(p) || inView.includes(p));
  const refetch = inView.filter((p) => !fresh.has(p) && !loadedSince.has(p) && old.has(p));
  return { pages: new Map([...[...old].filter(([p]) => keep(p)), ...fresh]), refetch };
}

/** Indexes of the pages that cover rows [start, end). */
export function pagesFor(start: number, end: number, pageSize: number): number[] {
  if (end <= start) return [];
  const out: number[] = [];
  for (let p = Math.floor(start / pageSize); p <= Math.floor((end - 1) / pageSize); p++) out.push(p);
  return out;
}

export interface RegisterPillsFilter {
  amountMin: number | null;
  amountMax: number | null;
  currency: string;
  tagIds: number[];
  tagNames: Map<number, string>;
  onlyUntagged: boolean;
  payeeName: string;
  reconcileLabel: string;
}

export function buildRegisterPills(
  f: RegisterPillsFilter,
  onClear: (key: string) => void,
): Array<{ key: string; label: string; onremove: () => void }> {
  const out: Array<{ key: string; label: string; onremove: () => void }> = [];
  if (f.amountMin !== null)
    out.push({
      key: "min",
      label: `${m.register_filter_min()}: ${formatBRL(f.amountMin, { currency: f.currency })}`,
      onremove: () => onClear("min"),
    });
  if (f.amountMax !== null)
    out.push({
      key: "max",
      label: `${m.register_filter_max()}: ${formatBRL(f.amountMax, { currency: f.currency })}`,
      onremove: () => onClear("max"),
    });
  if (f.tagIds.length)
    out.push({
      key: "tags",
      label: `${m.register_filter_tag()}: ${f.tagIds.map((id) => f.tagNames.get(id) ?? "?").join(", ")}`,
      onremove: () => onClear("tags"),
    });
  if (f.onlyUntagged)
    out.push({ key: "untagged", label: m.register_filter_untagged(), onremove: () => onClear("untagged") });
  if (f.payeeName)
    out.push({ key: "payee", label: `${m.register_filter_payee()}: ${f.payeeName}`, onremove: () => onClear("payee") });
  if (f.reconcileLabel)
    out.push({
      key: "state",
      label: `${m.register_filter_reconcile()}: ${f.reconcileLabel}`,
      onremove: () => onClear("state"),
    });
  return out;
}

export function reconcileStateLabel(state: string, reconcileDate: string, description: string): string {
  if (state === "reconciled")
    return m.reconcile_state_reconciled_aria({ date: formatDate(reconcileDate), description });
  if (state === "cleared") return m.reconcile_state_cleared_aria({ description });
  return m.reconcile_state_none_aria({ description });
}

export async function fetchTransferSplitAmounts(
  getTx: (id: number) => Promise<{
    splits?: ReadonlyArray<{ accountId: number; amount?: number | null; quantity?: number | null }> | null;
  }>,
  txId: number,
  fromId: number,
  toId: number,
): Promise<{ outAmount: number; inAmount: number } | null> {
  const det = await getTx(txId);
  const fromSp = (det.splits ?? []).find((s) => s.accountId === fromId);
  const toSp = (det.splits ?? []).find((s) => s.accountId === toId);
  if (!fromSp || !toSp) return null;
  return {
    outAmount: Math.abs(fromSp.quantity ?? fromSp.amount ?? 0),
    inAmount: Math.abs(toSp.quantity ?? toSp.amount ?? 0),
  };
}
