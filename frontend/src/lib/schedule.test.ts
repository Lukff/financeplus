import { describe, expect, it } from "vitest";
import { between, type Rule } from "./recurrence";
import { describeRule, emptyForm, formFromRule, joinNames, parseDays, ruleFromForm, weekdayDate, type RuleForm } from "./schedule";

describe("schedule form and words", () => {
  it("builds a monthly rule and says it in words", () => {
    const f = emptyForm("2026-04-05");
    const rule = ruleFromForm(f)!;
    expect(rule.day).toEqual({ kind: "list", days: [5] });
    expect(describeRule(rule, "next")).toBe("todo dia 5, no próximo dia útil");
    expect(between(rule, "2026-04-04", "2026-06-30")).toEqual(["2026-04-05", "2026-05-05", "2026-06-05"]);
  });

  it("builds the guided patterns", () => {
    const base = emptyForm("2026-04-05");
    expect(describeRule(ruleFromForm({ ...base, pattern: "lastday" })!, "none")).toBe("todo último dia do mês");
    expect(describeRule(ruleFromForm({ ...base, pattern: "interval", unit: "days", every: 30 })!, "none")).toBe("a cada 30 dias");
    expect(describeRule(ruleFromForm({ ...base, pattern: "interval", unit: "weeks", every: 2 })!, "none")).toBe("a cada 2 semanas");
    expect(describeRule(ruleFromForm({ ...base, pattern: "interval", unit: "months", every: 3 })!, "none")).toBe("todo dia 5, a cada 3 meses");
    expect(describeRule(ruleFromForm({ ...base, pattern: "weekdays", weekdays: [3, 5] })!, "none")).toBe("toda terça-feira e quinta-feira");
    expect(describeRule(ruleFromForm({ ...base, pattern: "nth", weekdays: [2], nth: -1 })!, "none")).toBe("toda última segunda-feira do mês");
    expect(describeRule(ruleFromForm({ ...base, pattern: "monthday", days: "10, 25", months: [2, 4] })!, "previous")).toBe(
      "todo dia 10 e 25 em fevereiro e abril, no dia útil anterior",
    );
  });

  it("is incomplete until the fields make sense", () => {
    const base = emptyForm("2026-04-05");
    expect(ruleFromForm({ ...base, days: "" })).toBeNull();
    expect(ruleFromForm({ ...base, days: "32" })).toBeNull();
    expect(ruleFromForm({ ...base, pattern: "weekdays", weekdays: [] })).toBeNull();
    expect(ruleFromForm({ ...base, end: "date", until: "" })).toBeNull();
    expect(parseDays("5, 20")).toEqual([5, 20]);
    expect(parseDays("0")).toBeNull();
  });

  it("carries the end condition and reads a rule back into the form", () => {
    const base = emptyForm("2026-04-05");
    const rule = ruleFromForm({ ...base, end: "count", count: 6 })!;
    expect(rule.count).toBe(6);
    const back = formFromRule(rule, "2026-04-05");
    expect(back.pattern).toBe("monthday");
    expect(back.end).toBe("count");
    expect(back.count).toBe(6);
    expect(formFromRule(ruleFromForm({ ...base, pattern: "interval", unit: "weeks", every: 2 })!, "2026-04-05")).toMatchObject({ pattern: "interval", unit: "weeks", every: 2 });
  });
});

describe('the "Repete" sentence and the rule', () => {
  const base = emptyForm("2026-04-05");
  // Every mode of the sentence: the form the dialog fills in, the rule it must give, and what the dialog shows back.
  const table: { name: string; form: Partial<RuleForm>; rule: Rule; back: Partial<RuleForm> }[] = [
    {
      name: "todo mês, no dia 5",
      form: {},
      rule: { day: { kind: "list", days: [5] }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "monthday", days: "5" },
    },
    {
      name: "todo mês, nos dias 10 e 25",
      form: { days: "10, 25" },
      rule: { day: { kind: "list", days: [10, 25] }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "monthday", days: "10, 25" },
    },
    {
      name: "no último dia do mês",
      form: { pattern: "lastday" },
      rule: { day: { kind: "list", days: [-1] }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "lastday" },
    },
    {
      name: "a cada 30 dias",
      form: { pattern: "interval", unit: "days", every: 30 },
      rule: { day: { kind: "interval", every: 30, anchor: "2026-04-05" }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "interval", unit: "days", every: 30 },
    },
    {
      name: "a cada 2 semanas",
      form: { pattern: "interval", unit: "weeks", every: 2 },
      rule: { day: { kind: "interval", every: 14, anchor: "2026-04-05" }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "interval", unit: "weeks", every: 2 },
    },
    {
      name: "a cada 3 meses",
      form: { pattern: "interval", unit: "months", every: 3 },
      rule: { day: { kind: "list", days: [5] }, month: { kind: "interval", every: 3, anchor: "2026-04-05" }, start: "2026-04-05" },
      back: { pattern: "interval", unit: "months", every: 3 },
    },
    {
      name: "nos dias da semana (terça e quinta)",
      form: { pattern: "weekdays", weekdays: [5, 3] },
      rule: { day: { kind: "weekdays", weekdays: [3, 5] }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "weekdays", weekdays: [3, 5] },
    },
    {
      name: "num dia da semana do mês (última segunda)",
      form: { pattern: "nth", weekdays: [2], nth: -1 },
      rule: { day: { kind: "nth_weekdays", weekdays: [2], nth: [-1] }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "nth", weekdays: [2], nth: -1 },
    },
    {
      name: "num dia da semana do mês (2ª quarta e quinta)",
      form: { pattern: "nth", weekdays: [4, 5], nth: 2 },
      rule: { day: { kind: "nth_weekdays", weekdays: [4, 5], nth: [2] }, month: { kind: "all" }, start: "2026-04-05" },
      back: { pattern: "nth", weekdays: [4, 5], nth: 2 },
    },
    {
      name: "with the months filter and an end",
      form: { days: "10", months: [4, 2], end: "count", count: 6 },
      rule: { day: { kind: "list", days: [10] }, month: { kind: "list", months: [2, 4] }, start: "2026-04-05", count: 6 },
      back: { pattern: "monthday", days: "10", months: [2, 4], end: "count", count: 6 },
    },
    {
      name: "last day until a date",
      form: { pattern: "lastday", end: "date", until: "2026-12-31" },
      rule: { day: { kind: "list", days: [-1] }, month: { kind: "all" }, start: "2026-04-05", until: "2026-12-31" },
      back: { pattern: "lastday", end: "date", until: "2026-12-31" },
    },
  ];

  for (const row of table) {
    it(`${row.name}: sentence -> Rule -> sentence`, () => {
      const rule = ruleFromForm({ ...base, ...row.form })!;
      expect(rule).toEqual(row.rule);
      expect(formFromRule(rule, "2026-04-05")).toMatchObject(row.back);
      // Opening the schedule again and saving gives the very same rule.
      expect(ruleFromForm(formFromRule(rule, "2026-04-05"))).toEqual(rule);
    });
  }

  it("shows the next dates with the weekday", () => {
    expect(weekdayDate("2026-11-11")).toBe("qua 11/11");
    expect(weekdayDate("2026-12-04")).toBe("sex 04/12");
  });

  it("names what is missing as a sentence", () => {
    expect(joinNames(["nome", "valor"])).toBe("nome e valor");
    expect(joinNames(["nome", "valor", "repete"])).toBe("nome, valor e repete");
  });
});
