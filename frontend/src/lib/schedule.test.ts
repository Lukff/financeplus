import { describe, expect, it } from "vitest";
import { between } from "./recurrence";
import { describeRule, emptyForm, formFromRule, parseDays, ruleFromForm } from "./schedule";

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
