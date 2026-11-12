// Pure helpers of the "Caixa" tab of Relatórios (M5-S8): the horizon and accounts kept in the URL
// (`horizonte=3|6|12`, `contas=`), the shapes of ReportService.CashFlow (reports.CashFlowResult),
// the chart categories and the links of the pending list. No Svelte here so they are cheap to unit
// test. Money is int64 centavos; every figure is a projection.

import { statementsPath } from "./cards";
import { formatDate } from "./format";
import { registerPath } from "./register";

export type Horizon = 3 | 6 | 12;
export const horizonOptions: readonly Horizon[] = [3, 6, 12];
export const defaultHorizon: Horizon = 6;

export interface CashAccount {
  id: number;
  name: string;
  group: string;
  balance: number;
  selected: boolean;
}

export interface CashFlowPoint {
  date: string;
  balance: number;
  kind: "start" | "event" | "end";
}

export interface CashFlowEvent {
  date: string;
  kind: "forecast" | "statement";
  description: string;
  accountId: number;
  accountName: string;
  amount: number; // signed: negative leaves the selected accounts
  estimated: boolean;
  balance: number; // running balance after the event
  transactionId: number;
  scheduleId: number;
  installmentPlanId: number;
  cardAccountId: number;
  month: string;
  paysCardId: number;
}

export interface CashFlowPending {
  kind: "no_amount" | "overdue" | "statement_overdue";
  date: string;
  description: string;
  accountId: number;
  accountName: string;
  transactionId: number;
  scheduleId: number;
  installmentPlanId: number;
  cardAccountId: number;
  month: string;
  amount: number | null;
}

export interface CashFlowCard {
  accountId: number;
  name: string;
  payerAccountId: number;
  payerAccountName: string;
  payerSource: "" | "last_payment" | "chosen";
  payerSelected: boolean;
  needsPayerAccount: boolean;
  cycleMissing: boolean;
}

export interface CashFlowStatement {
  cardAccountId: number;
  cardName: string;
  month: string;
  due: string;
  expected: number;
  paid: number;
  toPay: number;
  estimated: boolean;
  replacedByScheduled: boolean;
  counted: boolean;
}

export interface CashFlowResult {
  today: string;
  end: string;
  horizonMonths: number;
  accounts: CashAccount[];
  startBalance: number;
  points: CashFlowPoint[];
  events: CashFlowEvent[];
  lowest: { date: string; balance: number };
  firstNegativeDate: string;
  pending: CashFlowPending[];
  cards: CashFlowCard[];
  statements: CashFlowStatement[];
}

/** A card paid from an account, as ReportService.CashFlow takes it (services.CashFlowPayer). */
export interface CashFlowPayer {
  cardAccountId: number;
  accountId: number;
}

export const CASH_FLOW_PATH = "/relatorios";

/** Reads `horizonte` from a hash path (or its query); null when absent or not 3, 6 or 12. */
export function parseHorizon(path: string): Horizon | null {
  const query = path.includes("?") ? path.slice(path.indexOf("?") + 1) : "";
  const value = new URLSearchParams(query).get("horizonte");
  return value === "3" ? 3 : value === "6" ? 6 : value === "12" ? 12 : null;
}

/** The hash path of the tab: `aba=caixa`, the accounts chosen and the horizon (default left out). */
export function cashFlowPath(accountIds: number[], horizon: Horizon): string {
  const params = new URLSearchParams();
  params.set("aba", "caixa");
  if (accountIds.length) params.set("contas", accountIds.join(","));
  if (horizon !== defaultHorizon) params.set("horizonte", String(horizon));
  return `${CASH_FLOW_PATH}?${params.toString()}`;
}

/** The account ids the chooser has checked, given what the user toggled (an empty list is "all"). */
export function toggleAccount(selected: number[], all: number[], id: number): number[] {
  const current = selected.length ? selected : all;
  const next = current.includes(id) ? current.filter((x) => x !== id) : [...current, id];
  // Everything checked is the default and is not written to the URL; nothing checked is not allowed.
  if (next.length === 0) return selected;
  return next.length === all.length ? [] : next;
}

const dayMonth = (date: string) => `${date.slice(8, 10)}/${date.slice(5, 7)}`;

/** One chart category per point of the projection: "Hoje" first, then each day with events. */
export function cashFlowCategories(points: CashFlowPoint[], today: string, todayLabel: string) {
  return points.map((p, i) => ({
    key: `${i}-${p.date}`,
    label: p.kind === "start" ? todayLabel : p.date === today ? `${dayMonth(p.date)}*` : dayMonth(p.date),
    values: { balance: p.balance },
  }));
}

/** Where a pending item can be fixed: the schedule, the card's statement, or the account register. */
export function pendingLink(p: CashFlowPending): string {
  if (p.kind === "statement_overdue") return statementsPath(p.cardAccountId);
  if (p.scheduleId) return "/agendados";
  if (p.installmentPlanId && p.accountId) return statementsPath(p.accountId);
  return registerPath(p.accountId);
}

/** One row of "Fora da projeção": what repeats under one schedule is a single item. */
export interface PendingGroup {
  key: string;
  kind: CashFlowPending["kind"];
  name: string; // the schedule or entry (the card, for a statement)
  count: number;
  from: string; // earliest date of the group
  to: string; // latest date of the group
  first: CashFlowPending; // the earliest item: its link and its texts
}

/**
 * Groups the pending items by what has to be fixed: occurrences of one schedule with the same
 * problem are one row (the fix is the schedule, not each occurrence); anything else stays alone.
 * Order of first appearance is kept.
 */
export function groupPending(items: CashFlowPending[]): PendingGroup[] {
  const groups = new Map<string, PendingGroup>();
  for (const p of items) {
    const name = p.kind === "statement_overdue" ? p.accountName : p.description;
    const key = p.scheduleId
      ? `${p.kind}-schedule-${p.scheduleId}`
      : `${p.kind}-${p.transactionId}-${p.cardAccountId}-${p.month}-${p.installmentPlanId}-${p.accountId}`;
    const found = groups.get(key);
    if (!found) {
      groups.set(key, { key, kind: p.kind, name, count: 1, from: p.date, to: p.date, first: p });
      continue;
    }
    found.count += 1;
    if (p.date < found.from) {
      found.from = p.date;
      found.first = p;
    }
    if (p.date > found.to) found.to = p.date;
  }
  return [...groups.values()];
}

/** Where an event comes from: the statement of a card, or the entry's account. */
export function eventLink(e: CashFlowEvent): string {
  if (e.kind === "statement") return statementsPath(e.cardAccountId);
  return e.scheduleId ? "/agendados" : registerPath(e.accountId);
}

/** Cards that still need the user to say which account pays them (and have not been answered). */
export function cardsNeedingPayer(cards: CashFlowCard[], chosen: Record<number, number>): CashFlowCard[] {
  return cards.filter((c) => c.needsPayerAccount && !chosen[c.accountId]);
}

export function payersList(chosen: Record<number, number>): CashFlowPayer[] {
  return Object.entries(chosen).map(([card, account]) => ({ cardAccountId: Number(card), accountId: account }));
}

/** "20/10/2026" for the table. */
export const eventDate = (iso: string) => formatDate(iso);
