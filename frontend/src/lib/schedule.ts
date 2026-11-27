import { isMDY, parseLocale, type AppLocale } from "./locale";
import { m } from "$lib/paraglide/messages";
import { getLocale } from "$lib/paraglide/runtime";
import type { Rule } from "./recurrence";

export type Adjust = "none" | "previous" | "next";
export type AmountState = "fixed" | "estimated" | "unknown";

const weekdayFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { weekday: "long", timeZone: "UTC" }),
  en: new Intl.DateTimeFormat("en", { weekday: "long", timeZone: "UTC" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const monthFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { month: "long", timeZone: "UTC" }),
  en: new Intl.DateTimeFormat("en", { month: "long", timeZone: "UTC" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

const activeLocale = (): AppLocale => parseLocale(getLocale());

/** "terça-feira" (pt-BR) or "Tuesday" (en) for weekday 3 (1 = Sunday, as in the rules). */
export function weekdayName(n: number): string {
  return weekdayFmt[activeLocale()].format(new Date(Date.UTC(2023, 0, n))); // 2023-01-01 is a Sunday
}

export function monthName(n: number): string {
  return monthFmt[activeLocale()].format(new Date(Date.UTC(2023, n - 1, 1)));
}

function list(items: string[]): string {
  if (items.length <= 1) return items.join("");
  return `${items.slice(0, -1).join(", ")} ${m.sched_rule_and()} ${items[items.length - 1]}`;
}

function dayLabel(d: number): string {
  if (d === -1) return m.sched_rule_last_day();
  if (d === -2) return m.sched_rule_second_to_last_day();
  if (d < 0) return m.sched_rule_days_before_end({ n: String(-d) });
  return String(d);
}

function nthLabel(n: number): string {
  if (n === -1) return m.sched_rule_nth_last();
  if (n === -2) return m.sched_rule_nth_second_to_last();
  return m.sched_rule_nth_n({ n: String(n) });
}

export function describeRule(rule: Rule, adjust: Adjust): string {
  const d = rule.day;
  const mo = rule.month;
  let text: string;
  switch (d.kind) {
    case "any":
      text = m.sched_rule_every_day();
      break;
    case "list": {
      const days = d.days ?? [];
      text =
        days.length === 1 && days[0] < 0
          ? m.sched_rule_every_month_day({ day: dayLabel(days[0]) })
          : m.sched_rule_every_day_number({ days: list(days.map(dayLabel)) });
      break;
    }
    case "interval": {
      const n = d.every ?? 1;
      text =
        n % 7 === 0 ? m.sched_rule_every_n_weeks({ n: String(n / 7) }) : m.sched_rule_every_n_days({ n: String(n) });
      break;
    }
    case "weekdays":
      text = m.sched_rule_weekdays({ days: list((d.weekdays ?? []).map(weekdayName)) });
      break;
    case "nth_weekdays":
      text = m.sched_rule_nth_weekday({
        nth: list((d.nth ?? []).map(nthLabel)),
        weekday: list((d.weekdays ?? []).map(weekdayName)),
      });
      break;
    default:
      text = "";
  }
  if (mo.kind === "list") text += ` ${m.sched_rule_in_months({ months: list((mo.months ?? []).map(monthName)) })}`;
  if (mo.kind === "interval") text += `, ${m.sched_rule_every_n_months({ n: String(mo.every ?? 1) })}`;
  if (adjust === "next") text += `, ${m.sched_adjust_next_short()}`;
  if (adjust === "previous") text += `, ${m.sched_adjust_previous_short()}`;
  return text;
}

export type Pattern = "monthday" | "lastday" | "interval" | "weekdays" | "nth";

export interface RuleForm {
  pattern: Pattern;
  /** monthday: the days of the month, "5" or "5, 20". */
  days: string;
  /** interval: every N units. */
  every: number;
  unit: "days" | "weeks" | "months";
  /** weekdays and nth: the weekdays (1 = Sunday). */
  weekdays: number[];
  /** nth: 1..4, or -1 for the last. */
  nth: number;
  /** Only in these months (empty: every month). Not for "interval". */
  months: number[];
  /** First date it may fall on, YYYY-MM-DD. */
  start: string;
  end: "never" | "date" | "count";
  until: string;
  count: number;
}

export function emptyForm(start: string): RuleForm {
  return {
    pattern: "monthday",
    days: String(Number(start.slice(8, 10))),
    every: 1,
    unit: "months",
    weekdays: [2],
    nth: 1,
    months: [],
    start,
    end: "never",
    until: "",
    count: 12,
  };
}

export function parseDays(text: string): number[] | null {
  const parts = text.split(/[,\s]+/).filter(Boolean);
  if (parts.length === 0) return null;
  const out = parts.map(Number);
  return out.every((n) => Number.isInteger(n) && n >= 1 && n <= 31) ? out : null;
}

/** Builds the rule for the form; null while the form is incomplete. */
export function ruleFromForm(f: RuleForm): Rule | null {
  const rule: Rule = { day: { kind: "any" }, month: { kind: "all" }, start: f.start };
  switch (f.pattern) {
    case "monthday": {
      const days = parseDays(f.days);
      if (!days) return null;
      rule.day = { kind: "list", days };
      break;
    }
    case "lastday":
      rule.day = { kind: "list", days: [-1] };
      break;
    case "interval": {
      if (!(f.every >= 1)) return null;
      if (f.unit === "months") {
        // Every N months on the day of the start date.
        rule.day = { kind: "list", days: [Number(f.start.slice(8, 10))] };
        rule.month = { kind: "interval", every: f.every, anchor: f.start };
      } else {
        rule.day = { kind: "interval", every: f.unit === "weeks" ? f.every * 7 : f.every, anchor: f.start };
      }
      break;
    }
    case "weekdays":
      if (f.weekdays.length === 0) return null;
      rule.day = { kind: "weekdays", weekdays: [...f.weekdays].sort() };
      break;
    case "nth":
      if (f.weekdays.length === 0) return null;
      rule.day = { kind: "nth_weekdays", weekdays: [...f.weekdays].sort(), nth: [f.nth] };
      break;
  }
  if (
    (f.months.length > 0 && f.pattern !== "interval" && f.pattern !== "weekdays") ||
    (f.months.length > 0 && f.pattern === "weekdays")
  ) {
    rule.month = { kind: "list", months: [...f.months].sort((a, b) => a - b) };
  }
  if (f.end === "date" && f.until) rule.until = f.until;
  if (f.end === "count" && f.count >= 1) rule.count = f.count;
  if (f.end === "date" && !f.until) return null;
  return rule;
}

/** The form a rule came from, as far as the guided form can show it (for editing a schedule). */
export function formFromRule(rule: Rule, fallbackStart: string): RuleForm {
  const f = emptyForm(rule.start || fallbackStart);
  const d = rule.day;
  if (d.kind === "list" && d.days?.length === 1 && d.days[0] === -1) f.pattern = "lastday";
  else if (d.kind === "list" && rule.month.kind === "interval") {
    f.pattern = "interval";
    f.unit = "months";
    f.every = rule.month.every ?? 1;
  } else if (d.kind === "list") {
    f.pattern = "monthday";
    f.days = (d.days ?? []).join(", ");
  } else if (d.kind === "interval") {
    f.pattern = "interval";
    const n = d.every ?? 1;
    f.unit = n % 7 === 0 ? "weeks" : "days";
    f.every = f.unit === "weeks" ? n / 7 : n;
  } else if (d.kind === "weekdays") {
    f.pattern = "weekdays";
    f.weekdays = [...(d.weekdays ?? [])];
  } else if (d.kind === "nth_weekdays") {
    f.pattern = "nth";
    f.weekdays = [...(d.weekdays ?? [])];
    f.nth = d.nth?.[0] ?? 1;
  }
  if (rule.month.kind === "list") f.months = [...(rule.month.months ?? [])];
  if (rule.until) {
    f.end = "date";
    f.until = rule.until;
  } else if (rule.count) {
    f.end = "count";
    f.count = rule.count;
  }
  return f;
}

export const RECURRENCE_MODES: Pattern[] = ["monthday", "lastday", "interval", "weekdays", "nth"];

const shortWeekdayFmt = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { weekday: "short", timeZone: "UTC" }),
  en: new Intl.DateTimeFormat("en", { weekday: "short", timeZone: "UTC" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

/** "2026-11-11" -> "qua 11/11" (pt-BR) or "Wed 11/11" (en): the weekday and the day (no year). */
export function weekdayDate(iso: string): string {
  const loc = activeLocale();
  const [y, mo, d] = iso.split("-").map(Number);
  const weekday = shortWeekdayFmt[loc].format(new Date(Date.UTC(y, mo - 1, d))).replace(".", "");
  const dd = String(d).padStart(2, "0");
  const mm = String(mo).padStart(2, "0");
  return `${weekday} ${isMDY(loc) ? `${mm}/${dd}` : `${dd}/${mm}`}`;
}

export function joinNames(items: string[]): string {
  if (items.length <= 1) return items.join("");
  return `${items.slice(0, -1).join(", ")} ${m.sched_rule_and()} ${items[items.length - 1]}`;
}
