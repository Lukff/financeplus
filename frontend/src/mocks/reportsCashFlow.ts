import { addDays, addMonths, statementOf, type CardCalendar } from "../lib/cards";
import type {
  CashFlowCard,
  CashFlowEvent,
  CashFlowPayer,
  CashFlowPending,
  CashFlowResult,
  CashFlowStatement,
} from "../lib/cashFlow";
import type { MockAccount, MockTx } from "./accounts";

interface Filter {
  accountIds?: number[] | null;
}

interface StatementFigures {
  total: number;
  forecast: number;
  paid: number;
  due: string;
  end: string;
  state: string;
}

export interface CashFlowDeps {
  accounts: () => MockAccount[];
  posted: () => MockTx[];
  forecasts: () => MockTx[];
  today: () => string;
  /** The card's cycle, null when its closing or due day is not set. */
  calendar: (cardId: number) => CardCalendar | null;
  statement: (cardId: number, month: string, today: string) => StatementFigures;
}

const GRACE_DAYS = 7;
const OVERDUE_STATEMENT_DAYS = 45;

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

/** 31 Jan + 1 month = 28/29 Feb, like addMonthsClamped in Go. */
export function addMonthsClamped(date: string, n: number): string {
  const [y, m, d] = date.split("-").map(Number);
  const first = new Date(Date.UTC(y, m - 1 + n, 1));
  const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
  const pad = (v: number) => String(v).padStart(2, "0");
  return `${first.getUTCFullYear()}-${pad(first.getUTCMonth() + 1)}-${pad(Math.min(d, last))}`;
}

export function createCashFlowBackend(deps: CashFlowDeps) {
  function cashFlow(
    f: Filter,
    horizonMonths: number,
    payerList: CashFlowPayer[] | null | undefined,
  ): Promise<CashFlowResult> {
    const today = deps.today();
    if (horizonMonths !== 3 && horizonMonths !== 6 && horizonMonths !== 12)
      fail("report_horizon_invalid", { months: horizonMonths });
    const accounts = deps.accounts();
    const byId = new Map(accounts.map((a) => [a.id, a]));
    const chosen = [...new Set(f.accountIds ?? [])];
    const payers = new Map((payerList ?? []).map((p) => [p.cardAccountId, p.accountId]));
    for (const id of [...chosen, ...payers.values()])
      if (byId.get(id)?.type !== "asset") fail("report_filter_unknown_account", { account_id: id });

    // Balances count posted splits only, never forecasts.
    const raw = new Map<number, number>();
    for (const tx of deps.posted())
      for (const s of tx.splits) raw.set(s.accountId, (raw.get(s.accountId) ?? 0) + s.raw);

    const assets = accounts.filter((a) => a.type === "asset");
    const selected = new Set<number>();
    if (!chosen.length) {
      for (const a of assets)
        if (!a.placeholder && ((!a.hidden && !a.closed) || (raw.get(a.id) ?? 0) !== 0)) selected.add(a.id);
    } else {
      const walk = (id: number) => {
        const a = byId.get(id);
        if (a && a.type === "asset" && !a.placeholder) selected.add(id);
        for (const c of assets) if (c.parentId === id) walk(c.id);
      };
      chosen.forEach(walk);
    }

    const end = addMonthsClamped(today, horizonMonths);
    const parentName = (a: MockAccount) => {
      const p = byId.get(a.parentId);
      return p && p.parentId !== 0 ? p.name : "";
    };
    const result: CashFlowResult = {
      today,
      end,
      horizonMonths,
      accounts: [],
      startBalance: 0,
      points: [],
      events: [],
      lowest: { date: today, balance: 0 },
      firstNegativeDate: "",
      pending: [],
      cards: [],
      statements: [],
    };
    for (const a of assets) {
      const balance = raw.get(a.id) ?? 0;
      if (a.placeholder || !(selected.has(a.id) || (!a.hidden && !a.closed) || balance !== 0)) continue;
      result.accounts.push({
        id: a.id,
        name: a.name,
        currency: a.currency ?? "BRL",
        group: parentName(a),
        balance,
        selected: selected.has(a.id),
      });
      if (selected.has(a.id)) result.startBalance += balance;
    }

    const cards = accounts
      .filter((a) => a.type === "liability" && a.subtype === "credit_card" && !a.placeholder)
      .sort((a, b) => a.id - b.id);
    const cardIds = new Set(cards.map((c) => c.id));
    const name = (id: number) => byId.get(id)?.name ?? "";
    const isSpending = (tx: MockTx, own: number) =>
      tx.splits.some((s) => s.accountId !== own && ["income", "expense"].includes(byId.get(s.accountId)?.type ?? ""));

    const events: CashFlowEvent[] = [];
    const pending: CashFlowPending[] = [];
    const blankEvent = {
      transactionId: 0,
      scheduleId: 0,
      installmentPlanId: 0,
      cardAccountId: 0,
      month: "",
      paysCardId: 0,
    };

    // Forecast entries.
    const forecasts = deps
      .forecasts()
      .filter((t) => t.date <= end)
      .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id);
    for (const tx of forecasts) {
      const asked = tx.splits.filter((s) => selected.has(s.accountId) || cardIds.has(s.accountId));
      if (!asked.length) continue;
      const hasNull = !!tx.unknownAmount;
      const mine = asked.filter((s) => selected.has(s.accountId));
      const net = hasNull ? 0 : mine.reduce((sum, s) => sum + s.raw, 0);
      let acc = 0;
      let best = -1;
      for (const s of mine) if (!hasNull && Math.abs(s.raw) > best) ((acc = s.accountId), (best = Math.abs(s.raw)));
      if (!acc) acc = asked[0].accountId;
      const link = { transactionId: tx.id, scheduleId: tx.scheduleId ?? 0, installmentPlanId: tx.planId ?? 0 };
      if (tx.date < today) {
        pending.push({
          kind: "overdue",
          date: tx.date,
          description: tx.description,
          accountId: acc,
          accountName: name(acc),
          ...link,
          cardAccountId: 0,
          month: "",
          amount: null,
        });
      } else if (hasNull) {
        pending.push({
          kind: "no_amount",
          date: tx.date,
          description: tx.description,
          accountId: acc,
          accountName: name(acc),
          ...link,
          cardAccountId: 0,
          month: "",
          amount: null,
        });
      } else if (mine.length && net !== 0) {
        events.push({
          ...blankEvent,
          ...link,
          date: tx.date,
          kind: "forecast",
          description: tx.description,
          accountId: acc,
          accountName: name(acc),
          amount: net,
          estimated: !!tx.estimated,
          balance: 0,
        });
      }
    }

    // Card statements.
    const graceEnd = addDays(end, GRACE_DAYS);
    const payments: { id: number; date: string; card: number; amount: number | null }[] = [];
    for (const tx of forecasts) {
      if (tx.date < today || tx.date > graceEnd) continue;
      for (const s of tx.splits) {
        if (!cardIds.has(s.accountId) || isSpending(tx, s.accountId)) continue;
        if (tx.unknownAmount) payments.push({ id: tx.id, date: tx.date, card: s.accountId, amount: null });
        else if (s.raw > 0) payments.push({ id: tx.id, date: tx.date, card: s.accountId, amount: s.raw });
      }
    }
    const lastPayer = new Map<number, number>();
    for (const tx of [...deps.posted()].sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)) {
      for (const s of tx.splits) {
        if (!cardIds.has(s.accountId) || s.raw <= 0 || isSpending(tx, s.accountId)) continue;
        const from = tx.splits.find((o) => o !== s && o.raw < 0 && byId.get(o.accountId)?.type === "asset");
        if (from) lastPayer.set(s.accountId, from.accountId);
      }
    }
    const overdueFrom = addDays(today, -OVERDUE_STATEMENT_DAYS);
    for (const card of cards) {
      const info: CashFlowCard = {
        accountId: card.id,
        name: card.name,
        payerAccountId: 0,
        payerAccountName: "",
        payerSource: "",
        payerSelected: false,
        needsPayerAccount: false,
        cycleMissing: false,
      };
      if (payers.has(card.id)) ((info.payerAccountId = payers.get(card.id)!), (info.payerSource = "chosen"));
      else if (lastPayer.has(card.id))
        ((info.payerAccountId = lastPayer.get(card.id)!), (info.payerSource = "last_payment"));
      if (info.payerAccountId) {
        info.payerAccountName = name(info.payerAccountId);
        info.payerSelected = selected.has(info.payerAccountId);
      }
      const cal = deps.calendar(card.id);
      if (!cal) {
        info.cycleMissing = true;
        result.cards.push(info);
        continue;
      }
      const openMonth = statementOf(cal, today);
      for (let month = addMonths(openMonth, -2); month <= end.slice(0, 7); month = addMonths(month, 1)) {
        const st = deps.statement(card.id, month, today);
        const toPay = st.total + st.forecast - st.paid;
        if (toPay <= 0) continue;
        if (st.due < today) {
          if (st.due >= overdueFrom) {
            pending.push({
              kind: "statement_overdue",
              date: st.due,
              description: "",
              accountId: card.id,
              accountName: card.name,
              transactionId: 0,
              scheduleId: 0,
              installmentPlanId: 0,
              cardAccountId: card.id,
              month,
              amount: toPay,
            });
          }
          continue;
        }
        if (st.due > end) continue;
        const windowStart = addDays(st.end, 1);
        const windowEnd = addDays(st.due, GRACE_DAYS);
        const replaced = payments.some(
          (p) =>
            p.card === card.id && p.amount !== null && p.amount > 0 && p.date >= windowStart && p.date <= windowEnd,
        );
        const stmt: CashFlowStatement = {
          cardAccountId: card.id,
          cardName: card.name,
          month,
          due: st.due,
          expected: st.total + st.forecast,
          paid: st.paid,
          toPay,
          estimated: st.state === "open" || st.forecast !== 0,
          replacedByScheduled: replaced,
          counted: false,
        };
        if (!replaced) {
          if (!info.payerAccountId) info.needsPayerAccount = true;
          else if (info.payerSelected) {
            stmt.counted = true;
            events.push({
              ...blankEvent,
              date: st.due,
              kind: "statement",
              description: card.name,
              accountId: info.payerAccountId,
              accountName: info.payerAccountName,
              amount: -toPay,
              estimated: stmt.estimated,
              balance: 0,
              cardAccountId: card.id,
              month,
            });
          }
        }
        result.statements.push(stmt);
      }
      result.cards.push(info);
    }
    for (const e of events) {
      if (e.kind === "forecast") e.paysCardId = payments.find((p) => p.id === e.transactionId)?.card ?? 0;
    }

    events.sort(
      (a, b) => a.date.localeCompare(b.date) || a.kind.localeCompare(b.kind) || a.transactionId - b.transactionId,
    );
    pending.sort((a, b) => a.date.localeCompare(b.date) || a.transactionId - b.transactionId);
    result.pending = pending;

    let balance = result.startBalance;
    result.points.push({ date: today, balance, kind: "start" });
    result.lowest = { date: today, balance };
    if (balance < 0) result.firstNegativeDate = today;
    for (let i = 0; i < events.length;) {
      let j = i;
      while (j < events.length && events[j].date === events[i].date) {
        balance += events[j].amount;
        events[j].balance = balance;
        j++;
      }
      result.points.push({ date: events[i].date, balance, kind: "event" });
      if (balance < result.lowest.balance) result.lowest = { date: events[i].date, balance };
      if (balance < 0 && !result.firstNegativeDate) result.firstNegativeDate = events[i].date;
      i = j;
    }
    if (result.points[result.points.length - 1].date !== end) result.points.push({ date: end, balance, kind: "end" });
    result.events = events;
    return Promise.resolve(structuredClone(result));
  }

  // Match Wails: failures reject the promise rather than throwing synchronously.
  return {
    CashFlow: (f: Filter, horizonMonths: number, payerList: CashFlowPayer[] | null | undefined) => {
      try {
        return cashFlow(f, horizonMonths, payerList);
      } catch (error) {
        return Promise.reject(error);
      }
    },
  };
}
