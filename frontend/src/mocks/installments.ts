import { closing as cardClosing, period as cardPeriod, statementOf } from "../lib/cards";
import {
  installmentDates,
  installmentDescription,
  MAX_INSTALLMENTS,
  MIN_INSTALLMENTS,
  refreshedDescription,
  splitTotal,
} from "../lib/installments";
import type { MockAccount, MockSplit, MockTx } from "./accounts";

interface Plan {
  id: number;
  cardId: number;
  purchaseDate: string;
  count: number;
  total: number;
  description: string;
  payeeId: number;
  ended: boolean;
  tagIds: number[];
}

export interface InstallmentDeps {
  ledgerId: () => string | null;
  accounts: () => MockAccount[];
  posted: () => MockTx[];
  forecasts: () => MockTx[];
  newTxId: () => number;
  mkSplit: (accountId: number, raw: number, tagIds?: number[]) => MockSplit;
  apply: (tx: MockTx, sign: 1 | -1) => void;
  today: () => string;
  checkTags: (ids: number[]) => number[];
  resolvePayee: (input: { payeeId?: number | null; payeeName?: string }) => number | undefined;
  payeeName: (id: number) => string;
  fail: (code: string, params?: Record<string, unknown>) => never;
  ok: <T>(value: T) => Promise<T>;
}

interface PlanInput {
  cardId: number;
  purchaseDate: string;
  count: number;
  total: number;
  description: string;
  payeeId?: number | null;
  payeeName?: string;
  tagIds?: number[] | null;
  expenseId: number;
}

export function createInstallmentBackend(d: InstallmentDeps) {
  const plans = new Map<string, Plan[]>();
  let planSeq = 1;
  const fail: InstallmentDeps["fail"] = d.fail;
  const ok: InstallmentDeps["ok"] = d.ok;

  function planList(): Plan[] {
    const id = d.ledgerId();
    if (!id) fail("no_ledger_open");
    let list = plans.get(id);
    if (!list) plans.set(id, (list = []));
    return list;
  }
  const findPlan = (id: number) =>
    planList().find((p) => p.id === id) ?? fail("installment_plan_not_found", { plan_id: id });

  const isDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(Date.parse(s));

  function card(id: number): MockAccount {
    const a = d.accounts().find((x) => x.id === id);
    if (!a || a.subtype !== "credit_card") fail("card_not_a_card", { account_id: id });
    return a;
  }

  function calendar(cardId: number) {
    const a = card(cardId);
    if (!a.closingDay || !a.dueDay) fail("card_cycle_missing", { account_id: cardId });
    return { closingDay: a.closingDay, dueDay: a.dueDay, actual: a.stated ?? {} };
  }

  function checkInput(input: PlanInput) {
    if (input.count < MIN_INSTALLMENTS || input.count > MAX_INSTALLMENTS) {
      fail("installment_count_invalid", { count: input.count, min: MIN_INSTALLMENTS, max: MAX_INSTALLMENTS });
    }
    if (input.total <= 0 || input.total < input.count) fail("installment_amount_invalid", { total: input.total });
    if (!isDate(input.purchaseDate)) fail("invalid_date", { date: input.purchaseDate });
  }

  function expenseId(id: number): number {
    const list = d.accounts();
    const acc = id ? list.find((a) => a.id === id) : list.find((a) => a.parentId === 0 && a.type === "expense");
    if (!acc) fail("account_not_found", { account_id: id });
    if (acc.type !== "expense") fail("entry_account_type", { expected: "expense", found: acc.type });
    if (acc.closed) fail("account_closed", { account_id: acc.id });
    return acc.id;
  }

  const planTxs = (planId: number): MockTx[] => [...d.posted(), ...d.forecasts()].filter((t) => t.planId === planId);
  const installments = (planId: number) => planTxs(planId).filter((t) => (t.planNo ?? 0) > 0);

  function cardSplit(t: MockTx, cardId: number): MockSplit {
    return t.splits.find((s) => s.accountId === cardId)!;
  }
  const amountOf = (t: MockTx, cardId: number) => -cardSplit(t, cardId).raw;

  /** After a renumbering or a resize: generated descriptions follow the plan's numbers (Go: refreshInstallmentDescriptions). */
  function refreshDescriptions(plan: Plan) {
    for (const t of installments(plan.id))
      t.description = refreshedDescription(t.description, plan.description, t.planNo!, plan.count);
  }

  function build(plan: Plan, no: number, date: string, amount: number, expense: number, forecast: boolean): MockTx {
    const tx: MockTx = {
      id: d.newTxId(),
      date,
      time: "",
      description: installmentDescription(plan.description, no, plan.count),
      notes: "",
      payeeId: plan.payeeId,
      planId: plan.id,
      planNo: no,
      splits: [d.mkSplit(expense, amount, plan.tagIds), d.mkSplit(plan.cardId, -amount)],
    };
    if (forecast) {
      tx.forecast = true;
      d.forecasts().push(tx);
    } else {
      d.apply(tx, 1);
      d.posted().push(tx);
    }
    return tx;
  }

  function remove(t: MockTx) {
    if (t.forecast) {
      const list = d.forecasts();
      list.splice(list.indexOf(t), 1);
    } else {
      d.apply(t, -1);
      const list = d.posted();
      list.splice(list.indexOf(t), 1);
    }
  }

  function expenseOf(planId: number, cardId: number): number {
    const first = planTxs(planId)[0];
    const other = first?.splits.find((s) => s.accountId !== cardId);
    return other?.accountId ?? d.accounts().find((a) => a.parentId === 0 && a.type === "expense")!.id;
  }

  function itemView(t: MockTx, plan: Plan, cal: ReturnType<typeof calendar> | null) {
    const cardRaw = cardSplit(t, plan.cardId).raw;
    return {
      transactionId: t.id,
      no: t.planNo ?? 0,
      date: t.date,
      month: cal ? statementOf(cal, t.date) : "",
      description: t.description,
      forecast: !!t.forecast,
      amount: (t.planNo ?? 0) > 0 ? -cardRaw : cardRaw,
    };
  }

  function planView(plan: Plan) {
    const cardAcc = d.accounts().find((a) => a.id === plan.cardId);
    let cal: ReturnType<typeof calendar> | null = null;
    try {
      cal = calendar(plan.cardId);
    } catch {
      cal = null;
    }
    const all = planTxs(plan.id);
    const items = all
      .filter((t) => (t.planNo ?? 0) > 0)
      .sort((a, b) => (a.planNo ?? 0) - (b.planNo ?? 0))
      .map((t) => itemView(t, plan, cal));
    const discounts = all
      .filter((t) => !(t.planNo ?? 0))
      .sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id)
      .map((t) => itemView(t, plan, cal));
    return {
      id: plan.id,
      cardId: plan.cardId,
      cardName: cardAcc?.name ?? "",
      purchaseDate: plan.purchaseDate,
      count: plan.count,
      total: plan.total,
      description: plan.description,
      ended: plan.ended,
      tagIds: [...plan.tagIds],
      payeeId: plan.payeeId,
      payeeName: plan.payeeId ? d.payeeName(plan.payeeId) : "",
      paid: items.filter((i) => !i.forecast).reduce((s, i) => s + i.amount, 0),
      left: items.filter((i) => i.forecast).reduce((s, i) => s + i.amount, 0),
      discountTotal: discounts.reduce((s, i) => s + i.amount, 0),
      installments: items,
      discounts,
    };
  }

  /** The plan, number and count of a transaction (for the register badge). */
  function refOf(t: { planId?: number; planNo?: number }) {
    if (!t.planId) return { installmentPlanId: 0, installmentNo: 0, installmentCount: 0 };
    const plan = planList().find((p) => p.id === t.planId);
    return { installmentPlanId: t.planId, installmentNo: t.planNo ?? 0, installmentCount: plan?.count ?? 0 };
  }

  function rows(input: PlanInput) {
    checkInput(input);
    const cal = calendar(input.cardId);
    const dates = installmentDates(cal, input.purchaseDate, input.count);
    const amounts = splitTotal(input.total, input.count);
    const today = d.today();
    return dates.map((date, i) => ({
      no: i + 1,
      date,
      month: statementOf(cal, date),
      amount: amounts[i],
      forecast: date > today,
    }));
  }

  /** Groups posted card purchases into a plan; onlyAfter makes the remaining ones start after the last given. */
  function group(
    input: { transactionIds: number[]; count: number; total: number; createRemaining: boolean },
    onlyAfter: boolean,
  ): number {
    const list = d.accounts();
    const type = (id: number) => list.find((a) => a.id === id);
    let cardId = 0;
    let expense = 0;
    const picked = input.transactionIds.map((id) => {
      const t = d.posted().find((x) => x.id === id);
      if (!t || t.planId || t.splits.length !== 2) fail("installment_plan_invalid_selection", { transaction_id: id });
      const c = t.splits.find((s) => type(s.accountId)?.subtype === "credit_card");
      const e = t.splits.find((s) => type(s.accountId)?.type === "expense");
      if (!c || !e || c.raw >= 0) fail("installment_plan_invalid_selection", { transaction_id: id });
      if (cardId && cardId !== c.accountId) fail("installment_plan_invalid_selection", { transaction_id: id });
      cardId = c.accountId;
      expense = e.accountId;
      const m = /^(.*?)(?:\s*-\s*|\s+)(?:parcela|parc\.?)\s*(\d{1,2})\s*(?:\/|\s+de\s+)\s*(\d{1,2})\s*$/i.exec(
        t.description,
      );
      return { t, amount: -c.raw, marker: m ? { base: m[1].trim(), no: Number(m[2]), count: Number(m[3]) } : null };
    });
    picked.sort((a, b) => a.t.date.localeCompare(b.t.date) || a.t.id - b.t.id);
    const marked =
      picked.every((p) => p.marker && p.marker.count === picked[0].marker?.count) &&
      new Set(picked.map((p) => p.marker?.no)).size === picked.length;
    const numbers = marked ? picked.map((p) => p.marker!.no) : picked.map((_, i) => i + 1);
    const count = input.count || (marked ? picked[0].marker!.count : picked.length);
    if (count < MIN_INSTALLMENTS || count > MAX_INSTALLMENTS || numbers.some((n) => n > count)) {
      fail("installment_count_invalid", { count, min: MIN_INSTALLMENTS, max: MAX_INSTALLMENTS });
    }
    const sum = picked.reduce((s, p) => s + p.amount, 0);
    const total = input.total || Math.max(picked[picked.length - 1].amount * count, sum);
    if (total < sum) fail("installment_amount_invalid", { total });
    const first = picked[0];
    const plan: Plan = {
      id: planSeq++,
      cardId,
      purchaseDate: first.t.date,
      count,
      total,
      description: first.marker ? first.marker.base || first.t.description : first.t.description,
      payeeId: first.t.payeeId,
      ended: false,
      tagIds: [...(first.t.splits.find((s) => s.accountId === expense)?.tagIds ?? [])],
    };
    planList().push(plan);
    picked.forEach((p, i) => {
      p.t.planId = plan.id;
      p.t.planNo = numbers[i];
    });
    if (input.createRemaining) {
      const have = new Set(numbers);
      const last = Math.max(...numbers);
      const open: number[] = [];
      for (let n = 1; n <= count; n++) if (!have.has(n) && (!onlyAfter || n > last)) open.push(n);
      if (open.length) {
        const remaining = onlyAfter ? picked[picked.length - 1].amount * open.length : total - sum;
        if (remaining < open.length) fail("installment_amount_invalid", { total });
        const [y, mo, day] = plan.purchaseDate.split("-").map(Number);
        const shift = new Date(Date.UTC(y, mo - 1 - (numbers[0] - 1), 1));
        const lastDay = new Date(Date.UTC(shift.getUTCFullYear(), shift.getUTCMonth() + 1, 0)).getUTCDate();
        const base = `${shift.getUTCFullYear()}-${String(shift.getUTCMonth() + 1).padStart(2, "0")}-${String(Math.min(day, lastDay)).padStart(2, "0")}`;
        const dates = installmentDates(calendar(cardId), base, count);
        splitTotal(remaining, open.length).forEach((amount, i) =>
          build(plan, open[i], dates[open[i] - 1], amount, expense, true),
        );
      }
    }
    refreshDescriptions(plan);
    return plan.id;
  }

  const InstallmentService = {
    Preview: (input: PlanInput) => ok(rows(input)),

    Create: (input: PlanInput) => {
      const planned = rows(input);
      const description = input.description.trim();
      if (!description) fail("installment_amount_invalid", { field: "description" });
      const expense = expenseId(input.expenseId);
      const tagIds = d.checkTags(input.tagIds ?? []);
      const payeeId = d.resolvePayee(input) ?? 0;
      const plan: Plan = {
        id: planSeq++,
        cardId: input.cardId,
        purchaseDate: input.purchaseDate,
        count: input.count,
        total: input.total,
        description,
        payeeId,
        ended: false,
        tagIds,
      };
      planList().push(plan);
      for (const r of planned) build(plan, r.no, r.date, r.amount, expense, r.forecast);
      return ok(plan.id);
    },

    Plan: (planId: number) => ok(planView(findPlan(planId))),

    PlanOf: (txId: number) => {
      const t =
        [...d.posted(), ...d.forecasts()].find((x) => x.id === txId) ??
        fail("transaction_not_found", { transaction_id: txId });
      const ref = refOf(t);
      return ok({ planId: ref.installmentPlanId, no: ref.installmentNo, count: ref.installmentCount });
    },

    Anticipate: (input: { planId: number; numbers: number[]; date: string; discount: number }) => {
      const plan = findPlan(input.planId);
      if (!isDate(input.date)) fail("invalid_date", { date: input.date });
      if (!input.numbers.length) fail("installment_plan_invalid_selection", { plan_id: plan.id });
      const byNo = new Map(installments(plan.id).map((t) => [t.planNo!, t]));
      let sum = 0;
      const seen = new Set<number>();
      for (const n of input.numbers) {
        const t = byNo.get(n);
        if (!t || !t.forecast || seen.has(n))
          fail("installment_plan_invalid_selection", { plan_id: plan.id, number: n });
        seen.add(n);
        sum += amountOf(t, plan.cardId);
      }
      if (input.discount < 0 || input.discount > sum)
        fail("installment_discount_invalid", { discount: input.discount, anticipated: sum });
      for (const n of input.numbers) {
        const t = byNo.get(n)!;
        remove(t);
        t.forecast = false;
        t.date = input.date;
        d.apply(t, 1);
        d.posted().push(t);
      }
      if (input.discount === 0) return ok(0);
      const expense = expenseOf(plan.id, plan.cardId);
      const tx: MockTx = {
        id: d.newTxId(),
        date: input.date,
        time: "",
        description: `Desconto Antecipação ${plan.description}`,
        notes: "",
        payeeId: plan.payeeId,
        planId: plan.id,
        planNo: 0,
        splits: [d.mkSplit(plan.cardId, input.discount), d.mkSplit(expense, -input.discount, plan.tagIds)],
      };
      d.apply(tx, 1);
      d.posted().push(tx);
      return ok(tx.id);
    },

    CancelRemaining: (planId: number) => {
      const plan = findPlan(planId);
      const open = installments(plan.id).filter((t) => t.forecast);
      open.forEach(remove);
      plan.ended = true;
      return ok(open.length);
    },

    Resize: (planId: number, count: number, total: number) => {
      const plan = findPlan(planId);
      if (count < MIN_INSTALLMENTS || count > MAX_INSTALLMENTS) {
        fail("installment_count_invalid", { count, min: MIN_INSTALLMENTS, max: MAX_INSTALLMENTS });
      }
      const items = installments(plan.id);
      const posted = items.filter((t) => !t.forecast);
      if (posted.some((t) => t.planNo! > count)) {
        fail("installment_plan_has_posted", { number: posted.find((t) => t.planNo! > count)!.planNo });
      }
      const postedNo = new Set(posted.map((t) => t.planNo!));
      const open: number[] = [];
      for (let n = 1; n <= count; n++) if (!postedNo.has(n)) open.push(n);
      const remaining = total - posted.reduce((s, t) => s + amountOf(t, plan.cardId), 0);
      if ((open.length === 0 && remaining !== 0) || (open.length > 0 && remaining < open.length)) {
        fail("installment_amount_invalid", { total });
      }
      const expense = expenseOf(plan.id, plan.cardId);
      items.filter((t) => t.forecast).forEach(remove);
      plan.count = count;
      plan.total = total;
      plan.ended = false;
      const dates = installmentDates(calendar(plan.cardId), plan.purchaseDate, count);
      if (open.length)
        splitTotal(remaining, open.length).forEach((amount, i) =>
          build(plan, open[i], dates[open[i] - 1], amount, expense, true),
        );
      refreshDescriptions(plan);
      return ok(undefined);
    },

    Edit: (input: {
      planId: number;
      number: number;
      scope: string;
      amount: number | null;
      tagIds: number[] | null;
      payeeId?: number | null;
      payeeName?: string;
    }) => {
      const plan = findPlan(input.planId);
      const items = installments(plan.id);
      const chosen = items.filter(
        (t) => t.planNo === input.number || (input.scope === "following" && t.planNo! >= input.number && t.forecast),
      );
      if (input.amount !== null && input.amount <= 0) fail("installment_amount_invalid", { amount: input.amount });
      const tagIds = input.tagIds === null ? null : d.checkTags(input.tagIds);
      const payeeId = d.resolvePayee(input);
      for (const t of chosen) {
        if (!t.forecast) fail("installment_plan_has_posted", { number: t.planNo });
      }
      if (!chosen.length) fail("installment_plan_invalid_selection", { plan_id: plan.id, number: input.number });
      for (const t of chosen) {
        if (input.amount !== null) {
          t.splits[0].raw = input.amount;
          cardSplit(t, plan.cardId).raw = -input.amount;
        }
        if (tagIds !== null) t.splits[0].tagIds = [...tagIds];
        if (payeeId !== undefined) t.payeeId = payeeId;
      }
      if (input.scope === "following") {
        if (tagIds !== null) plan.tagIds = [...tagIds];
        if (payeeId !== undefined) plan.payeeId = payeeId;
      }
      if (input.amount !== null) plan.total = installments(plan.id).reduce((s, t) => s + amountOf(t, plan.cardId), 0);
      return ok(undefined);
    },

    Group: (input: { transactionIds: number[]; count: number; total: number; createRemaining: boolean }) => {
      if (input.transactionIds.length < 2)
        fail("installment_plan_invalid_selection", { selected: input.transactionIds.length });
      return ok(group(input, false));
    },

    Detach: (txId: number) => {
      const t =
        [...d.posted(), ...d.forecasts()].find((x) => x.id === txId) ??
        fail("transaction_not_found", { transaction_id: txId });
      if (!t.planId) fail("installment_plan_invalid_selection", { transaction_id: txId });
      const plan = findPlan(t.planId);
      t.planId = undefined;
      t.planNo = undefined;
      const left = installments(plan.id).sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id);
      if (!left.length) {
        planTxs(plan.id).forEach((x) => {
          x.planId = undefined;
          x.planNo = undefined;
        });
        planList().splice(planList().indexOf(plan), 1);
        return ok(0);
      }
      left.forEach((x, i) => (x.planNo = i + 1));
      plan.count = left.length;
      plan.total = left.reduce((s, x) => s + amountOf(x, plan.cardId), 0);
      refreshDescriptions(plan);
      return ok(plan.id);
    },
  };

  /** Plan started from the installment marker of a newly imported line. */
  function startFromLine(txId: number): number {
    return group({ transactionIds: [txId], count: 0, total: 0, createRemaining: true }, true);
  }

  /** The plans of a card that are not ended, with the dates the bank already billed installments on. */
  function cardPlans(cardId: number) {
    return planList()
      .filter((p) => p.cardId === cardId && !p.ended)
      .map((p) => ({
        id: p.id,
        description: p.description,
        payeeName: p.payeeId ? d.payeeName(p.payeeId) : "",
        count: p.count,
        billedOn: installments(p.id)
          .filter((t) => !t.forecast)
          .map((t) => t.date),
      }));
  }

  /** A discount an import recorded: a credit on the card against the plan's Expenses account. */
  function postDiscount(
    batchId: number,
    planId: number,
    line: { date: string; time: string; amount: number; description: string },
  ) {
    const plan = findPlan(planId);
    if (line.amount <= 0) fail("installment_plan_invalid_selection", { plan_id: planId });
    const tx: MockTx = {
      id: d.newTxId(),
      date: line.date,
      time: line.time,
      description: line.description,
      notes: "",
      payeeId: plan.payeeId,
      planId: plan.id,
      planNo: 0,
      importBatchId: batchId,
      splits: [
        d.mkSplit(plan.cardId, line.amount),
        d.mkSplit(expenseOf(plan.id, plan.cardId), -line.amount, plan.tagIds),
      ],
    };
    d.apply(tx, 1);
    d.posted().push(tx);
    return { id: tx.id, payeeId: plan.payeeId, tagIds: [...plan.tagIds] };
  }

  /** Whether the undo removes a plan the import created: only forecast installments would be left. */
  function removable(planId: number, deleted: Set<number>): boolean {
    if (!planList().some((p) => p.id === planId)) return false;
    return planTxs(planId).every((t) => deleted.has(t.id) || (t.forecast && (t.planNo ?? 0) > 0));
  }

  /** Removes a created plan with its forecasts when nothing real is left; true when it did. */
  function dropIfOnlyForecasts(planId: number): boolean {
    if (!removable(planId, new Set())) return false;
    planTxs(planId).forEach(remove);
    const list = planList();
    list.splice(
      list.findIndex((p) => p.id === planId),
      1,
    );
    return true;
  }

  return {
    InstallmentService,
    refOf,
    cardClosing,
    cardPeriod,
    startFromLine,
    cardPlans,
    postDiscount,
    removable,
    dropIfOnlyForecasts,
  };
}
