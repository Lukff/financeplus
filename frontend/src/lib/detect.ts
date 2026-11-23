// The recurrence detection of internal/schedule/detect.go, ported for the mock bindings (the real app
// runs it in Go): groups of posted charges that repeat weekly, monthly or yearly with a few days of
// tolerance and amounts that agree (or vary, then as an estimate).

import { foldName } from "./payees";
import { addDaysIso, between, type Rule } from "./recurrence";

export interface Txn {
  id: number;
  date: string;
  amount: number;
  payeeId: number;
  description: string;
  kind: "expense" | "income";
  fromId: number;
  toId: number;
}

export interface Covered {
  payeeId: number;
  description: string;
  kind: string;
}

export interface Suggestion {
  key: string;
  payeeId: number;
  description: string;
  kind: string;
  fromId: number;
  toId: number;
  interval: "weekly" | "monthly" | "yearly";
  amountState: "fixed" | "estimated";
  amount: number;
  rule: Rule;
  adjust: "none" | "next" | "previous";
  next: string;
  confidence: "high" | "medium" | "low";
  transactionIds: number[];
}

const parse = (s: string) => {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d));
};
const dim = (t: Date) => new Date(Date.UTC(t.getUTCFullYear(), t.getUTCMonth() + 1, 0)).getUTCDate();
const monthIdx = (t: Date) => t.getUTCFullYear() * 12 + t.getUTCMonth();
const gapDays = (a: Date, b: Date) => Math.round((b.getTime() - a.getTime()) / 86_400_000);
const lowerMedian = (v: number[]) => [...v].sort((a, b) => a - b)[Math.floor((v.length - 1) / 2)];

function keyOf(t: { payeeId: number; description: string; kind: string }): string {
  return t.payeeId ? `p${t.payeeId}|${t.kind}` : `d${foldName(t.description)}|${t.kind}`;
}

function monthlyRule(d: Date[], tol: number): { rule: Rule; adjust: "none" | "next" | "previous" } | null {
  const days = d.map((t) => t.getUTCDate());
  if (d.every((t) => t.getUTCDate() === dim(t))) {
    return { rule: { day: { kind: "list", days: [-1] }, month: { kind: "all" } }, adjust: "none" };
  }
  const nominal = lowerMedian(days);
  let fits = true;
  let forward = 0;
  let backward = 0;
  for (const t of d) {
    const expected = Math.min(nominal, dim(t));
    const diff = t.getUTCDate() - expected;
    if (Math.abs(diff) > tol) {
      fits = false;
      break;
    }
    if (diff > 0) forward++;
    else if (diff < 0) backward++;
  }
  if (fits) {
    const adjust = forward > 0 && backward === 0 ? "next" : backward > 0 && forward === 0 ? "previous" : "none";
    return { rule: { day: { kind: "list", days: [nominal] }, month: { kind: "all" } }, adjust };
  }
  const wd = d[0].getUTCDay() + 1;
  const nth = Math.floor((d[0].getUTCDate() - 1) / 7) + 1;
  if (d.every((t) => t.getUTCDay() + 1 === wd && Math.floor((t.getUTCDate() - 1) / 7) + 1 === nth)) {
    return {
      rule: { day: { kind: "nth_weekdays", weekdays: [wd], nth: [nth] }, month: { kind: "all" } },
      adjust: "none",
    };
  }
  return null;
}

function amountOf(list: Txn[]): { state: "fixed" | "estimated"; amount: number } {
  const median = lowerMedian(list.map((t) => t.amount));
  const stable = list.every((t) => Math.abs(t.amount - median) * 100 <= median * 3);
  if (stable) return { state: "fixed", amount: median };
  const sum = list.reduce((s, t) => s + t.amount, 0);
  return { state: "estimated", amount: Math.floor((sum + list.length / 2) / list.length) };
}

export function detect(
  txns: Txn[],
  today: string,
  covered: Covered[],
  dismissed: Set<string>,
  tolerance = 4,
): Suggestion[] {
  const todayDate = parse(today);
  const coveredKeys = new Set(covered.map(keyOf));
  const groups = new Map<string, Txn[]>();
  for (const t of txns) {
    if (!t.date || t.amount <= 0) continue;
    const k = keyOf(t);
    groups.set(k, [...(groups.get(k) ?? []), t]);
  }
  const out: Suggestion[] = [];
  for (const [k, group] of groups) {
    if (group.length < 3 || coveredKeys.has(k)) continue;
    const list = [...group].sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id);
    const d = list.map((t) => parse(t.date));
    const last = list[list.length - 1];
    const lag = gapDays(d[d.length - 1], todayDate);
    const gaps = d.slice(1).map((x, i) => gapDays(d[i], x));
    let interval: Suggestion["interval"];
    let rule: Rule;
    let adjust: Suggestion["adjust"] = "none";
    if (gaps.every((g) => g >= 6 && g <= 8)) {
      if (lag > 14) continue;
      interval = "weekly";
      const counts = new Map<number, number>();
      d.forEach((x) => counts.set(x.getUTCDay() + 1, (counts.get(x.getUTCDay() + 1) ?? 0) + 1));
      const best = [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0][0];
      rule = { day: { kind: "weekdays", weekdays: [best] }, month: { kind: "all" } };
    } else if (d.slice(1).every((x, i) => monthIdx(x) - monthIdx(d[i]) === 1)) {
      if (lag > 45) continue;
      const m = monthlyRule(d, tolerance);
      if (!m) continue;
      interval = "monthly";
      rule = m.rule;
      adjust = m.adjust;
    } else if (gaps.every((g) => Math.abs(g - 365) <= tolerance)) {
      if (lag > 400) continue;
      interval = "yearly";
      const months = new Map<number, number>();
      d.forEach((x) => months.set(x.getUTCMonth() + 1, (months.get(x.getUTCMonth() + 1) ?? 0) + 1));
      const month = [...months.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0][0];
      rule = {
        day: { kind: "list", days: [lowerMedian(d.map((x) => x.getUTCDate()))] },
        month: { kind: "list", months: [month] },
      };
    } else continue;
    const half = { weekly: 3, monthly: 15, yearly: 180 }[interval];
    const lastDate = list[list.length - 1].date;
    const after = addDaysIso(lastDate, half);
    const [y, mo, day] = lastDate.split("-").map(Number);
    const next = between(rule, after, new Date(Date.UTC(y + 2, mo - 1, day)).toISOString().slice(0, 10))[0];
    if (!next) continue;
    const { state, amount } = amountOf(list);
    const confidence = list.length >= 6 && state === "fixed" ? "high" : list.length >= 4 ? "medium" : "low";
    const key = `${k}|${interval}`;
    if (dismissed.has(key)) continue;
    out.push({
      key,
      payeeId: last.payeeId,
      description: last.description.trim(),
      kind: last.kind,
      fromId: last.fromId,
      toId: last.toId,
      interval,
      amountState: state,
      amount,
      rule,
      adjust,
      next,
      confidence,
      transactionIds: list.map((t) => t.id),
    });
  }
  const rank = { high: 0, medium: 1, low: 2 };
  return out.sort(
    (a, b) => rank[a.confidence] - rank[b.confidence] || a.next.localeCompare(b.next) || a.key.localeCompare(b.key),
  );
}
