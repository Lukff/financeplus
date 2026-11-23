// The recurrence rules of internal/schedule, ported for the mock bindings (the real app computes the
// dates in Go). Same semantics as finances-core: weekdays 1 = Sunday ... 7 = Saturday, negative days
// count from the end of the month, days that do not exist in a month are skipped.

export type DayKind = "any" | "list" | "interval" | "weekdays" | "nth_weekdays";
export type MonthKind = "all" | "list" | "interval";

export interface DayPart {
  kind: DayKind;
  days?: number[] | null;
  every?: number;
  weekdays?: number[] | null;
  nth?: number[] | null;
  anchor?: string;
}

export interface MonthPart {
  kind: MonthKind;
  months?: number[] | null;
  every?: number;
  anchor?: string;
}

export interface Rule {
  day: DayPart;
  month: MonthPart;
  start?: string;
  until?: string;
  count?: number;
}

const pad = (n: number) => String(n).padStart(2, "0");
const iso = (d: Date) => `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
const parse = (s: string) => {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d));
};
const daysIn = (y: number, m: number) => new Date(Date.UTC(y, m, 0)).getUTCDate();
const monthIndex = (y: number, m: number) => y * 12 + m - 1;

export function addDaysIso(date: string, n: number): string {
  const d = parse(date);
  d.setUTCDate(d.getUTCDate() + n);
  return iso(d);
}

function daysOfMonth(rule: Rule, y: number, m: number): number[] {
  const dim = daysIn(y, m);
  const out: number[] = [];
  const wd = (d: number) => new Date(Date.UTC(y, m - 1, d)).getUTCDay() + 1;
  switch (rule.day.kind) {
    case "any":
      for (let d = 1; d <= dim; d++) out.push(d);
      break;
    case "list":
      for (let d of rule.day.days ?? []) {
        if (d < 0) d = dim + 1 + d;
        if (d >= 1 && d <= dim) out.push(d);
      }
      break;
    case "weekdays": {
      const want = new Set(rule.day.weekdays ?? []);
      for (let d = 1; d <= dim; d++) if (want.has(wd(d))) out.push(d);
      break;
    }
    case "nth_weekdays":
      for (const w of rule.day.weekdays ?? []) {
        const occ: number[] = [];
        for (let d = 1; d <= dim; d++) if (wd(d) === w) occ.push(d);
        for (const n of rule.day.nth ?? []) {
          const i = n < 0 ? occ.length + n : n - 1;
          if (i >= 0 && i < occ.length) out.push(occ[i]);
        }
      }
      break;
  }
  return out;
}

function generate(rule: Rule, lo: string, hi: string): string[] {
  if (hi <= lo) return [];
  if (rule.day.kind === "interval") {
    const anchor = parse(rule.day.anchor || lo);
    const n = rule.day.every ?? 1;
    const diff = Math.round((parse(lo).getTime() - anchor.getTime()) / 86_400_000);
    const k = Math.floor(diff / n) + 1;
    const out: string[] = [];
    for (
      let d = new Date(anchor.getTime() + k * n * 86_400_000);
      iso(d) <= hi;
      d = new Date(d.getTime() + n * 86_400_000)
    )
      out.push(iso(d));
    return out;
  }
  const a = parse(rule.month.anchor || lo);
  const gridStart = monthIndex(a.getUTCFullYear(), a.getUTCMonth() + 1);
  const months = new Set(rule.month.months ?? []);
  const lod = parse(lo);
  const hid = parse(hi);
  const out = new Set<string>();
  for (
    let idx = monthIndex(lod.getUTCFullYear(), lod.getUTCMonth() + 1);
    idx <= monthIndex(hid.getUTCFullYear(), hid.getUTCMonth() + 1);
    idx++
  ) {
    const y = Math.floor(idx / 12);
    const m = (idx % 12) + 1;
    if (rule.month.kind === "list" && !months.has(m)) continue;
    if (
      rule.month.kind === "interval" &&
      (((idx - gridStart) % (rule.month.every ?? 1)) + (rule.month.every ?? 1)) % (rule.month.every ?? 1) !== 0
    )
      continue;
    for (const d of daysOfMonth(rule, y, m)) {
      const date = `${y}-${pad(m)}-${pad(d)}`;
      if (date > lo && date <= hi) out.add(date);
    }
  }
  return [...out].sort();
}

/** The dates the rule gives that are after `after` and up to `through`, ascending (the end condition applies). */
export function between(rule: Rule, after: string, through: string): string[] {
  let lo = after;
  let hi = through;
  if (rule.until && rule.until < hi) hi = rule.until;
  let r = rule;
  if (rule.start) {
    if (rule.day.kind === "interval" && !rule.day.anchor) r = { ...r, day: { ...r.day, anchor: rule.start } };
    if (rule.month.kind === "interval" && !rule.month.anchor) r = { ...r, month: { ...r.month, anchor: rule.start } };
    const first = addDaysIso(rule.start, -1);
    if (rule.count && rule.count > 0) {
      const all = generate(r, first, hi).slice(0, rule.count);
      return all.filter((d) => d > after);
    }
    if (first > lo) lo = first;
  }
  return generate(r, lo, hi).filter((d) => d > after);
}

/** Whether the rule validates like the Go engine does (the messages come from the service, not from here). */
export function ruleError(rule: Rule): { code: string; field?: string } | null {
  const ints = (v: number[] | null | undefined, lo: number, hi: number, zero = true) =>
    !!v && v.length > 0 && v.every((n) => Number.isInteger(n) && n >= lo && n <= hi && (zero || n !== 0));
  const d = rule.day;
  if (d.kind === "list" && !ints(d.days, -31, 31, false)) return { code: "rule_invalid", field: "day" };
  if (d.kind === "interval" && !((d.every ?? 0) >= 1)) return { code: "rule_invalid", field: "day" };
  if (d.kind === "weekdays" && !ints(d.weekdays, 1, 7)) return { code: "rule_invalid", field: "day" };
  if (d.kind === "nth_weekdays" && (!ints(d.weekdays, 1, 7) || !ints(d.nth, -4, 4, false)))
    return { code: "rule_invalid", field: "day" };
  if (!["any", "list", "interval", "weekdays", "nth_weekdays"].includes(d.kind))
    return { code: "rule_invalid", field: "day" };
  const m = rule.month;
  if (m.kind === "list" && !ints(m.months, 1, 12)) return { code: "rule_invalid", field: "month" };
  if (m.kind === "interval" && !((m.every ?? 0) >= 1)) return { code: "rule_invalid", field: "month" };
  if (!["all", "list", "interval"].includes(m.kind)) return { code: "rule_invalid", field: "month" };
  if (d.kind === "interval" && m.kind !== "all") return { code: "rule_unsupported_combination" };
  if (rule.count && rule.count > 0 && !rule.start) return { code: "rule_invalid", field: "end" };
  return null;
}
