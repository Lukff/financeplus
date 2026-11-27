import { unchanged } from "./unchanged";
import { detect, type Txn } from "../lib/detect";
import { adjustDate } from "../lib/businessday";
import { addDaysIso, between, ruleError, type Rule } from "../lib/recurrence";
import type { MockAccount, MockSplit, MockTx } from "./accounts";

type Adjust = "none" | "previous" | "next";
type AmountState = "fixed" | "estimated" | "unknown";

interface Schedule {
  id: number;
  name: string;
  description: string;
  kind: string;
  fromId: number;
  toId: number;
  amountState: AmountState;
  amount: number;
  payeeId: number;
  tagIds: number[];
  rule: Rule;
  adjust: Adjust;
  paused: boolean;
  generatedThrough: string;
}

export interface ScheduleDeps {
  ledgerId: () => string | null;
  accounts: () => MockAccount[];
  posted: () => MockTx[];
  forecasts: () => MockTx[];
  newTxId: () => number;
  mkSplit: (accountId: number, raw: number, tagIds?: number[]) => MockSplit;
  apply: (tx: MockTx, sign: 1 | -1) => void;
  today: () => string;
  resolveAccounts: (kind: string, fromId: number, toId: number) => { fromId: number; toId: number };
  entryTagIds: (kind: string, ids: number[]) => number[];
  resolvePayee: (input: { payeeId?: number | null; payeeName?: string }) => number | undefined;
  payeeName: (id: number) => string;
  /** The tag as the services return it, and the tag with its descendants. */
  tagRef: (id: number) => { id: number; rootId: number; name: string; path: string; colorSlot: number };
  tagSubtree: (id: number) => number[];
  fail: (code: string, params?: Record<string, unknown>) => never;
  ok: <T>(value: T) => Promise<T>;
}

interface Input {
  name: string;
  description: string;
  kind: string;
  fromId: number;
  toId: number;
  amountState: string;
  amount: number;
  payeeId?: number | null;
  payeeName?: string;
  tagIds?: number[] | null;
  rule: Rule;
  adjust: string;
}

const MAX_AMOUNT = 1_000_000_000_000_000;

export function createScheduleBackend(d: ScheduleDeps) {
  const fail: ScheduleDeps["fail"] = d.fail;
  const ok: ScheduleDeps["ok"] = d.ok;
  const stores = new Map<string, Schedule[]>();
  const skips = new Map<string, Set<string>>();
  let seq = 1;

  function list(): Schedule[] {
    const id = d.ledgerId();
    if (!id) fail("no_ledger_open");
    let l = stores.get(id);
    if (!l) stores.set(id, (l = []));
    return l;
  }
  const skipSet = () => {
    const id = d.ledgerId()!;
    let s = skips.get(id);
    if (!s) skips.set(id, (s = new Set()));
    return s;
  };
  const skipKey = (scheduleId: number, nominal: string) => `${scheduleId}|${nominal}`;
  const dismissals = new Map<string, Map<string, string>>();
  const dismissedMap = () => {
    const id = d.ledgerId()!;
    let m = dismissals.get(id);
    if (!m) dismissals.set(id, (m = new Map()));
    return m;
  };
  const find = (id: number) => list().find((s) => s.id === id) ?? fail("schedule_not_found", { schedule_id: id });

  const isDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(Date.parse(s));
  const horizon = (today: string) => {
    const [y, m, day] = today.split("-").map(Number);
    return new Date(Date.UTC(y, m - 1 + 12, day)).toISOString().slice(0, 10);
  };

  const occurrences = (id: number) => [...d.posted(), ...d.forecasts()].filter((t) => t.scheduleId === id);

  function check(input: Input): Omit<Schedule, "id" | "paused" | "generatedThrough"> {
    const name = input.name.trim().replace(/\s+/g, " ");
    if (!name || [...name].length > 80) fail("schedule_name_invalid", { max: 80 });
    const description = input.description.trim() || name;
    if (input.amountState === "fixed" || input.amountState === "estimated") {
      if (!(input.amount > 0) || input.amount > MAX_AMOUNT) fail("schedule_amount_invalid", { amount: input.amount });
    } else if (input.amountState === "unknown") {
      if (input.amount !== 0) fail("schedule_amount_invalid", { amount: input.amount });
    } else {
      fail("schedule_amount_invalid", { state: input.amountState });
    }
    const adjust = (input.adjust || "none") as Adjust;
    if (!["none", "previous", "next"].includes(adjust)) fail("rule_invalid", { field: "adjust" });
    const rule: Rule = { ...input.rule, start: input.rule.start || d.today() };
    const err = ruleError(rule);
    if (err) fail(err.code, err.field ? { field: err.field } : undefined);
    const { fromId, toId } = d.resolveAccounts(input.kind, input.fromId, input.toId);
    const tagIds = d.entryTagIds(input.kind, input.tagIds ?? []);
    const payeeId = d.resolvePayee(input) ?? 0;
    return {
      name,
      description,
      kind: input.kind,
      fromId,
      toId,
      amountState: input.amountState as AmountState,
      amount: input.amount,
      payeeId,
      tagIds,
      rule,
      adjust,
    };
  }

  function post(s: Schedule, nominal: string, date: string): MockTx {
    const unknown = s.amountState === "unknown";
    const amt = unknown ? 0 : s.amount;
    const tagged = s.kind === "expense" ? 0 : s.kind === "income" ? 1 : -1;
    const splits = [d.mkSplit(s.toId, amt), d.mkSplit(s.fromId, -amt)];
    if (tagged >= 0) splits[tagged].tagIds = [...s.tagIds];
    const tx: MockTx = {
      id: d.newTxId(),
      date,
      time: "",
      description: s.description,
      notes: "",
      payeeId: s.payeeId,
      splits,
      forecast: true,
      scheduleId: s.id,
      scheduleNominal: nominal,
      unknownAmount: unknown,
      estimated: s.amountState === "estimated",
    };
    d.forecasts().push(tx);
    return tx;
  }

  function generate(s: Schedule, today: string) {
    if (s.paused) return;
    const h = horizon(today);
    let from = s.generatedThrough;
    if (!from) {
      const start = s.rule.start || today;
      from = addDaysIso(start > today ? start : today, -1);
    }
    if (from >= h) return;
    const have = new Set(occurrences(s.id).map((t) => t.scheduleNominal));
    for (const nominal of between(s.rule, from, h)) {
      if (skipSet().has(skipKey(s.id, nominal)) || have.has(nominal)) continue;
      post(s, nominal, adjustDate(nominal, s.adjust));
    }
    s.generatedThrough = h;
  }

  function removeForecast(t: MockTx) {
    const l = d.forecasts();
    l.splice(l.indexOf(t), 1);
  }

  function forecastOf(txId: number): MockTx {
    // A schedule's occurrence or a one-off forecast; installments have their own actions.
    const t = d.forecasts().find((x) => x.id === txId && (x.scheduleId || !x.planId));
    return t ?? fail("forecast_not_found", { transaction_id: txId });
  }

  const absAmount = (t: MockTx) => Math.max(...t.splits.map((sp) => Math.abs(sp.raw)));

  const typeOf = (accountId: number) => d.accounts().find((a) => a.id === accountId)?.type ?? "";

  /** A transaction's kind from its accounts, as the core reads a one-off's. */
  function kindOf(t: MockTx): string {
    const types = t.splits.map((sp) => typeOf(sp.accountId));
    return types.includes("expense") ? "expense" : types.includes("income") ? "income" : "transfer";
  }

  function estimate(id: number): number {
    const done = d
      .posted()
      .filter((t) => t.scheduleId === id)
      .sort((a, b) => b.date.localeCompare(a.date) || b.id - a.id)
      .slice(0, 3)
      .map(absAmount);
    return done.length ? Math.floor((done.reduce((a, b) => a + b, 0) + done.length / 2) / done.length) : 0;
  }

  function view(s: Schedule) {
    const today = d.today();
    const fc = occurrences(s.id).filter((t) => t.forecast);
    const upcoming = fc
      .filter((t) => t.date >= today)
      .map((t) => t.date)
      .sort();
    return {
      id: s.id,
      name: s.name,
      description: s.description,
      kind: s.kind,
      fromId: s.fromId,
      toId: s.toId,
      amountState: s.amountState,
      amount: s.amount,
      currency: d.accounts().find((a) => a.id === (s.kind === "expense" ? s.fromId : s.toId))?.currency ?? "BRL",
      payeeId: s.payeeId,
      payeeName: s.payeeId ? d.payeeName(s.payeeId) : "",
      tagIds: [...s.tagIds],
      rule: structuredClone(s.rule),
      adjust: s.adjust,
      paused: s.paused,
      nextDate: upcoming[0] ?? "",
      overdue: fc.filter((t) => t.date < today).length,
      estimate: estimate(s.id),
    };
  }

  const ScheduleService = {
    List: () =>
      ok(
        list()
          .map(view)
          .sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.id - b.id),
      ),

    Get: (id: number) => ok(view(find(id))),

    Create: (input: Input) => {
      const checked = check(input);
      const s: Schedule = { id: seq++, ...checked, paused: false, generatedThrough: "" };
      list().push(s);
      generate(s, d.today());
      return ok(s.id);
    },

    Update: (id: number, input: Input, scope: string) => {
      const s = find(id);
      const checked = check(input);
      const today = d.today();
      const redo: { nominal: string; date: string }[] = [];
      for (const t of occurrences(id).filter((x) => x.forecast)) {
        if ((t.scheduleNominal ?? "") >= today) removeForecast(t);
        else if (scope === "all") {
          removeForecast(t);
          redo.push({ nominal: t.scheduleNominal!, date: t.date });
        }
      }
      Object.assign(s, checked, { generatedThrough: addDaysIso(today, -1) });
      for (const r of redo) post(s, r.nominal, r.date);
      generate(s, today);
      return ok(undefined);
    },

    SetPaused: (id: number, paused: boolean) => {
      const s = find(id);
      if (s.paused === paused) return ok(undefined);
      const today = d.today();
      s.paused = paused;
      if (paused) {
        occurrences(id)
          .filter((t) => t.forecast && (t.scheduleNominal ?? "") >= today)
          .forEach(removeForecast);
      } else {
        s.generatedThrough = addDaysIso(today, -1);
        generate(s, today);
      }
      return ok(undefined);
    },

    Delete: (id: number) => {
      const s = find(id);
      occurrences(id)
        .filter((t) => t.forecast)
        .forEach(removeForecast);
      for (const t of d.posted().filter((x) => x.scheduleId === id)) {
        t.scheduleId = undefined;
        t.scheduleNominal = undefined;
      }
      list().splice(list().indexOf(s), 1);
      return ok(undefined);
    },

    TopUp: () => {
      const today = d.today();
      const h = horizon(today);
      const due = list().filter((s) => !s.paused && s.generatedThrough < h);
      due.forEach((s) => generate(s, today));
      if (due.length === 0) unchanged();
      return ok(due.length);
    },

    Preview: (rule: Rule, adjust: string, n: number) => {
      const today = d.today();
      const r: Rule = { ...rule, start: rule.start || today };
      const err = ruleError(r);
      if (err) fail(err.code, err.field ? { field: err.field } : undefined);
      const from = addDaysIso(r.start! > today ? r.start! : today, -1);
      let nominals: string[] = [];
      for (let years = 2; years <= 32 && nominals.length < (n || 6); years *= 2) {
        const [y, m, day] = from.split("-").map(Number);
        nominals = between(r, from, new Date(Date.UTC(y + years, m - 1, day)).toISOString().slice(0, 10));
      }
      return ok(
        nominals.slice(0, n || 6).map((nominal) => {
          const date = adjustDate(nominal, adjust as Adjust);
          return { nominal, date, adjusted: date !== nominal };
        }),
      );
    },

    Due: (days: number) => {
      const today = d.today();
      const until = addDaysIso(today, days);
      const estimates = new Map<number, number>();
      return ok(
        d
          .forecasts()
          .filter((t) => t.scheduleId && t.date <= until)
          .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)
          .map((t) => {
            const s = find(t.scheduleId!);
            if (t.unknownAmount && !estimates.has(s.id)) estimates.set(s.id, estimate(s.id));
            return {
              transactionId: t.id,
              scheduleId: s.id,
              nominal: t.scheduleNominal ?? "",
              date: t.date,
              description: t.description,
              payee: t.payeeId ? d.payeeName(t.payeeId) : "",
              kind: s.kind,
              amount: t.unknownAmount ? 0 : absAmount(t),
              currency:
                d.accounts().find((a) => a.id === (s.kind === "expense" ? s.fromId : s.toId))?.currency ?? "BRL",
              unknown: !!t.unknownAmount,
              estimated: !!t.estimated,
              estimate: t.unknownAmount ? (estimates.get(s.id) ?? 0) : 0,
              overdue: t.date < today,
            };
          }),
      );
    },

    OneOffs: (tagId: number) => {
      list(); // fails when no ledger is open
      const today = d.today();
      const wanted = tagId > 0 ? new Set(d.tagSubtree(tagId)) : null;
      const tagged = (t: MockTx) => !wanted || t.splits.some((sp) => sp.tagIds.some((id) => wanted.has(id)));
      const items = d
        .forecasts()
        .filter((t) => !t.scheduleId && !t.planId && tagged(t))
        .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)
        .map((t) => {
          const kind = kindOf(t);
          const real = t.splits.filter((sp) => ["asset", "liability"].includes(typeOf(sp.accountId)));
          const account = d.accounts().find((a) => a.id === real[real.length - 1]?.accountId)?.name ?? "";
          const tagIds = [...new Set(t.splits.flatMap((sp) => sp.tagIds))];
          return {
            transactionId: t.id,
            date: t.date,
            description: t.description,
            payee: t.payeeId ? d.payeeName(t.payeeId) : "",
            kind,
            account,
            tags: tagIds.map((id) => d.tagRef(id)),
            amount: t.unknownAmount ? 0 : absAmount(t),
            unknown: !!t.unknownAmount,
            estimated: !!t.estimated,
            overdue: t.date < today,
          };
        });
      let planned = 0;
      for (const i of items) {
        if (i.unknown) continue;
        if (i.kind === "expense") planned += i.amount;
        if (i.kind === "income") planned -= i.amount;
      }
      let posted = 0;
      let postedCount = 0;
      if (wanted) {
        for (const t of d.posted()) {
          const own = t.splits.filter(
            (sp) => ["income", "expense"].includes(typeOf(sp.accountId)) && sp.tagIds.some((id) => wanted.has(id)),
          );
          if (own.length === 0) continue;
          postedCount++;
          posted += own.reduce((sum, sp) => sum + sp.raw, 0);
        }
      }
      return ok({ items, planned, unknown: items.filter((i) => i.unknown).length, posted, postedCount });
    },

    Realize: (input: { transactionId: number; date: string; amount: number; quantity?: number }) => {
      if (!(input.amount > 0) || input.amount > MAX_AMOUNT) fail("amount_not_positive", { amount: input.amount });
      if (!isDate(input.date)) fail("invalid_date", { date: input.date });
      const t = forecastOf(input.transactionId);
      t.splits[0].raw = input.amount;
      t.splits[1].raw = -input.amount;
      t.date = input.date;
      t.forecast = false;
      t.unknownAmount = false;
      t.estimated = false;
      removeForecast(t);
      d.apply(t, 1);
      d.posted().push(t);
      return ok(undefined);
    },

    Skip: (transactionId: number) => {
      const t = forecastOf(transactionId);
      removeForecast(t);
      if (t.scheduleNominal) skipSet().add(skipKey(t.scheduleId!, t.scheduleNominal));
      return ok(undefined);
    },

    DeleteOccurrence: (transactionId: number) => {
      removeForecast(forecastOf(transactionId));
      return ok(undefined);
    },

    Suggestions: () => {
      list(); // fails when no ledger is open
      const accounts = d.accounts();
      const type = (id: number) => accounts.find((a) => a.id === id)?.type;
      const txns: Txn[] = [];
      for (const t of d.posted()) {
        if (t.scheduleId || t.planId || t.splits.length !== 2) continue;
        const x = t.splits.find((sp) => ["income", "expense"].includes(type(sp.accountId) ?? ""));
        const r = t.splits.find((sp) => ["asset", "liability"].includes(type(sp.accountId) ?? ""));
        if (!x || !r || x.raw === 0) continue;
        const kind = type(x.accountId) as "expense" | "income";
        txns.push({
          id: t.id,
          date: t.date,
          amount: Math.abs(x.raw),
          payeeId: t.payeeId,
          description: t.description,
          kind,
          fromId: kind === "expense" ? r.accountId : x.accountId,
          toId: kind === "expense" ? x.accountId : r.accountId,
        });
      }
      const covered = list().map((s) => ({ payeeId: s.payeeId, description: s.description, kind: s.kind }));
      const found = detect(txns, d.today(), covered, new Set(dismissedMap().keys()));
      return ok(
        found.map((f) => ({
          ...f,
          payeeName: f.payeeId ? d.payeeName(f.payeeId) : "",
          count: f.transactionIds.length,
        })),
      );
    },

    Dismiss: (key: string, label: string) => {
      list();
      dismissedMap().set(key, label);
      return ok(undefined);
    },

    Restore: (key: string) => {
      list();
      if (!dismissedMap().delete(key)) fail("suggestion_not_dismissed", { key });
      return ok(undefined);
    },

    Dismissed: () => {
      list();
      return ok([...dismissedMap().entries()].reverse().map(([key, label]) => ({ key, label })));
    },

    CreateFromSuggestion: async (input: Input, transactionIds: number[]) => {
      const scheduleId = await ScheduleService.Create(input);
      const taken = new Set<string>();
      let linked = 0;
      for (const id of transactionIds) {
        const t = d.posted().find((x) => x.id === id);
        if (!t || t.scheduleId || t.planId || taken.has(t.date)) continue;
        taken.add(t.date);
        t.scheduleId = scheduleId;
        t.scheduleNominal = t.date;
        linked++;
      }
      return { scheduleId, linked };
    },

    UpdateOccurrence: (input: {
      transactionId: number;
      date: string;
      amount: number | null;
      tagIds: number[] | null;
    }) => {
      if (input.amount !== null && !(input.amount > 0)) fail("amount_not_positive", { amount: input.amount });
      if (input.date && !isDate(input.date)) fail("invalid_date", { date: input.date });
      const t = forecastOf(input.transactionId);
      const kind = t.scheduleId ? find(t.scheduleId).kind : kindOf(t);
      if (input.date) t.date = input.date;
      if (input.amount !== null) {
        t.splits[0].raw = input.amount;
        t.splits[1].raw = -input.amount;
        t.unknownAmount = false;
        t.estimated = false;
      }
      if (input.tagIds !== null) {
        const ids = d.entryTagIds(kind, input.tagIds);
        const i = kind === "expense" ? 0 : kind === "income" ? 1 : -1;
        if (i >= 0) t.splits[i].tagIds = ids;
      }
      return ok(undefined);
    },
  };

  /** The schedule a transaction belongs to, as the register and statements show it. */
  const scheduleRef = (t: MockTx) => {
    const s = t.scheduleId ? list().find((x) => x.id === t.scheduleId) : undefined;
    return { scheduleId: s?.id ?? 0, scheduleName: s?.name ?? "" };
  };
  return { ScheduleService, scheduleOf: (t: MockTx) => t.scheduleId ?? 0, scheduleRef };
}
