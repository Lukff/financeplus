// Layout rules mirror bookkeeping.HomeLayout in Go. Money is int64 centavos; Go owns the numbers.

import { statementsPath } from "./cards";
import { reportsPath, defaultFilter, withPeriod } from "./reportFilter";
import { netWorthPath } from "./netWorth";
import { cashFlowPath } from "./cashFlow";

/** The dashboard cards, in the default order. The fixed blocks of the Home are not part of it. */
export const HOME_CARDS = ["spending", "networth", "upcoming", "cashflow"] as const;

/** Maps retired card ids to their replacement so saved layouts keep working. */
const RETIRED: Record<string, HomeCardId> = { budget: "spending" };
export type HomeCardId = (typeof HOME_CARDS)[number];

/** More ids than this is refused by Go (home_layout_invalid). */
export const MAX_LAYOUT_IDS = 32;

export const defaultLayout = (): HomeCardId[] => [...HOME_CARDS];

const isCard = (id: unknown): id is HomeCardId =>
  typeof id === "string" && (HOME_CARDS as readonly string[]).includes(id);

/** Keeps the known ids (a retired id becomes its replacement), drops unknown and repeated ones, keeps the order. */
export function cleanLayout(ids: readonly unknown[]): HomeCardId[] {
  const out: HomeCardId[] = [];
  for (const raw of ids) {
    const id = typeof raw === "string" && RETIRED[raw] ? RETIRED[raw] : raw;
    if (isCard(id) && !out.includes(id)) out.push(id);
  }
  return out;
}

export function sameLayout(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((id, i) => id === b[i]);
}

export interface CustomizeRow {
  id: HomeCardId;
  visible: boolean;
}

/** Every card as a row: the visible ones first in layout order, then the hidden ones in default order. */
export function rowsFromLayout(layout: readonly string[]): CustomizeRow[] {
  const shown = cleanLayout(layout);
  return [
    ...shown.map((id) => ({ id, visible: true })),
    ...HOME_CARDS.filter((id) => !shown.includes(id)).map((id) => ({ id, visible: false })),
  ];
}

/** The layout a list of rows stands for: the visible rows, in order. */
export const layoutFromRows = (rows: readonly CustomizeRow[]): HomeCardId[] =>
  rows.filter((r) => r.visible).map((r) => r.id);

export function toggleRow(rows: readonly CustomizeRow[], id: HomeCardId): CustomizeRow[] {
  return rows.map((r) => (r.id === id ? { ...r, visible: !r.visible } : r));
}

/** The visible row a row would swap places with when moved up (-1) or down (+1); -1 when there is none. */
function moveTarget(rows: readonly CustomizeRow[], id: HomeCardId, delta: -1 | 1): number {
  const from = rows.findIndex((r) => r.id === id);
  if (from < 0 || !rows[from].visible) return -1; // a hidden card has no place to move
  for (let i = from + delta; i >= 0 && i < rows.length; i += delta) if (rows[i].visible) return i;
  return -1;
}

export const canMoveRow = (rows: readonly CustomizeRow[], id: HomeCardId, delta: -1 | 1): boolean =>
  moveTarget(rows, id, delta) >= 0;

/** Moves a visible row past the next visible one, up (-1) or down (+1); hidden rows stay where they are. */
export function moveRow(rows: readonly CustomizeRow[], id: HomeCardId, delta: -1 | 1): CustomizeRow[] {
  const to = moveTarget(rows, id, delta);
  if (to < 0) return [...rows];
  const from = rows.findIndex((r) => r.id === id);
  const next = [...rows];
  [next[from], next[to]] = [next[to], next[from]];
  return next;
}

export const monthStartOf = (today: string): string => `${today.slice(0, 7)}-01`;

/** First day of the month that is `back` months before the one of `today`. */
export function monthStartBack(today: string, back: number): string {
  const index = Number(today.slice(0, 4)) * 12 + (Number(today.slice(5, 7)) - 1) - back;
  return `${String(Math.floor(index / 12)).padStart(4, "0")}-${String((index % 12) + 1).padStart(2, "0")}-01`;
}

/** The last `months` calendar months up to today, as the net worth filter wants them. */
export function netWorthWindow(today: string, months = 6) {
  return {
    from: monthStartBack(today, months - 1),
    to: today,
    tagIds: [] as number[],
    accountIds: [] as number[],
    includeUntagged: false,
  };
}

/** The spending of the month so far, the way the reports tab takes it. */
export function spendingWindow(today: string) {
  return {
    from: monthStartOf(today),
    to: today,
    tagIds: [] as number[],
    accountIds: [] as number[],
    includeUntagged: false,
  };
}

export const spendingLink = (today: string): string =>
  reportsPath("gastos", withPeriod(defaultFilter(today), "este-mes", today));
export const netWorthLink = (today: string): string => netWorthPath(withPeriod(defaultFilter(today), "6-meses", today));
export const cashLink = (): string => cashFlowPath([], 3);

/** HomeService.Upcoming rows. */
export interface UpcomingRow {
  kind: "forecast" | "statement";
  date: string;
  description: string;
  amount: number;
  /** Amount's currency (a forecast's real account); "" for the main one. */
  currency: string;
  estimated: boolean;
  flow: string;
  transactionId: number;
  scheduleId: number;
  accountId: number;
  month: string;
}

export const ONE_OFFS_PATH = "/planejar?aba=avulsos";

/** Where a bill leads: the card's statements, the scheduled list, or the one-off forecasts. */
export const upcomingLink = (row: Pick<UpcomingRow, "kind" | "accountId" | "scheduleId">): string =>
  row.kind === "statement" ? statementsPath(row.accountId) : row.scheduleId ? "/planejar" : ONE_OFFS_PATH;

export const upcomingKey = (row: UpcomingRow): string =>
  row.kind === "statement" ? `s${row.accountId}-${row.month}` : `f${row.transactionId}`;

/** The part of ScheduleService.Due the merged card reads. */
export interface DueRow {
  transactionId: number;
  date: string;
  description: string;
  payee: string;
  amount: number;
  /** Amount's currency (the real account's); "" or missing for the main one. */
  currency?: string;
  unknown: boolean;
  estimated: boolean;
  overdue: boolean;
  /** "expense", "income" or "transfer"; missing reads as an expense. */
  kind?: string;
  /** Where the row leads; the scheduled list by default. */
  link?: string;
}

/** The direction of a bill: money out, money in or between the user's own accounts. */
export type BillFlow = "expense" | "income" | "transfer";

const billFlow = (value: string | undefined): BillFlow =>
  value === "income" || value === "transfer" ? value : "expense";

/** One row of the "Próximas contas" card: an overdue or scheduled entry, or a card statement. */
export interface UpcomingBill {
  key: string;
  kind: "forecast" | "statement";
  date: string;
  description: string;
  /** Positive minor units of `currency`; meaningless when `unknown`. */
  amount: number;
  /** "" for the ledger's main currency. */
  currency: string;
  /** The amount is a guess ("~"). */
  estimated: boolean;
  /** No amount yet ("valor a definir"). */
  unknown: boolean;
  overdue: boolean;
  /** Direction of the money; a card statement is always an expense. */
  flow: BillFlow;
  /** Where the row leads. */
  link: string;
}

export interface UpcomingMerge {
  /** At most `limit` rows: overdue first, then by date. */
  rows: UpcomingBill[];
  /** All overdue entries, shown or not. */
  overdueCount: number;
  /** Where "Resolver" leads: the oldest overdue entry's list. */
  overdueLink: string;
}

/**
 * Combines ScheduleService.Due (overdue entries and the next days, amount unknown included) with
 * HomeService.Upcoming (known-amount forecasts further ahead and card statements): overdue first
 * (oldest first), then the rest by date. An entry in both lists counts once.
 */
export function mergeUpcoming(due: readonly DueRow[], upcoming: readonly UpcomingRow[], limit: number): UpcomingMerge {
  const bills: UpcomingBill[] = due.map((d) => ({
    key: `f${d.transactionId}`,
    kind: "forecast",
    date: d.date,
    description: d.payee || d.description,
    amount: d.amount,
    currency: d.currency ?? "",
    estimated: d.estimated,
    unknown: d.unknown,
    overdue: d.overdue,
    flow: billFlow(d.kind),
    link: d.link ?? "/planejar",
  }));
  const seen = new Set(bills.map((b) => b.key));
  for (const row of upcoming) {
    const key = upcomingKey(row);
    if (seen.has(key)) continue;
    seen.add(key);
    bills.push({
      key,
      kind: row.kind,
      date: row.date,
      description: row.description,
      amount: row.amount,
      currency: row.currency,
      estimated: row.estimated,
      unknown: false,
      overdue: false,
      flow: row.kind === "statement" ? "expense" : billFlow(row.flow),
      link: upcomingLink(row),
    });
  }
  const order = (a: UpcomingBill, b: UpcomingBill) =>
    Number(b.overdue) - Number(a.overdue) ||
    a.date.localeCompare(b.date) ||
    a.kind.localeCompare(b.kind) ||
    a.key.localeCompare(b.key);
  bills.sort(order);
  const overdue = bills.filter((b) => b.overdue);
  return {
    rows: bills.slice(0, Math.max(0, limit)),
    overdueCount: overdue.length,
    overdueLink: overdue[0]?.link ?? "/planejar",
  };
}

/** The part of ReportService.CashFlow the warning reads. */
export interface CashWarningSource {
  firstNegativeDate: string;
  lowest: { date: string; balance: number };
}

export interface CashWarning {
  firstNegativeDate: string;
  lowestDate: string;
  lowestBalance: number;
}

/** The warning to show, or null when the projected balance never goes below zero. */
export function cashWarning(result: CashWarningSource | null | undefined): CashWarning | null {
  if (!result || !result.firstNegativeDate) return null;
  return {
    firstNegativeDate: result.firstNegativeDate,
    lowestDate: result.lowest.date,
    lowestBalance: result.lowest.balance,
  };
}
