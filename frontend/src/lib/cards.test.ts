import { describe, expect, it } from "vitest";
import { addDays, addMonths, closing, due, isStatementsPath, period, statementOf, statementsPath } from "./cards";

const cal = (closingDay: number, dueDay: number, actual = {}) => ({ closingDay, dueDay, actual });

describe("card cycle", () => {
  it("clamps the closing day to the month", () => {
    expect(closing(cal(31, 5), "2026-02")).toBe("2026-02-28");
    expect(closing(cal(31, 5), "2028-02")).toBe("2028-02-29");
    expect(closing(cal(31, 5), "2026-04")).toBe("2026-04-30");
    expect(closing(cal(10, 5), "2026-03")).toBe("2026-03-10");
  });

  it("puts a purchase on the closing day in the statement that closes that day", () => {
    const c = cal(10, 17);
    expect(statementOf(c, "2026-03-10")).toBe("2026-03");
    expect(statementOf(c, "2026-03-11")).toBe("2026-04");
    expect(statementOf(c, "2026-12-20")).toBe("2027-01");
    expect(statementOf(cal(31, 10), "2026-03-01")).toBe("2026-03");
    expect(statementOf(cal(31, 10), "2026-02-28")).toBe("2026-02");
  });

  it("builds periods that tile without gaps", () => {
    const c = cal(10, 17);
    expect(period(c, "2026-03")).toEqual({ start: "2026-02-11", end: "2026-03-10" });
    expect(period(c, "2026-01")).toEqual({ start: "2025-12-11", end: "2026-01-10" });
    expect(period(cal(31, 10), "2026-03")).toEqual({ start: "2026-03-01", end: "2026-03-31" });
  });

  it("finds the first due day after the closing", () => {
    expect(due(cal(10, 17), "2026-03")).toBe("2026-03-17");
    expect(due(cal(25, 5), "2026-03")).toBe("2026-04-05");
    expect(due(cal(10, 10), "2026-03")).toBe("2026-04-10");
    expect(due(cal(25, 5), "2026-12")).toBe("2027-01-05");
    expect(due(cal(10, 31), "2026-04")).toBe("2026-04-30");
  });

  it("lets stated dates win and shifts the neighbors", () => {
    const c = cal(10, 17, { "2026-03": { closing: "2026-03-12", due: "2026-03-22" } });
    expect(closing(c, "2026-03")).toBe("2026-03-12");
    expect(due(c, "2026-03")).toBe("2026-03-22");
    expect(period(c, "2026-04")).toEqual({ start: "2026-03-13", end: "2026-04-10" });
    expect(statementOf(c, "2026-03-12")).toBe("2026-03");
    expect(statementOf(c, "2026-03-13")).toBe("2026-04");
  });

  it("moves months and days across year changes", () => {
    expect(addMonths("2026-12", 1)).toBe("2027-01");
    expect(addMonths("2026-03", -15)).toBe("2024-12");
    expect(addDays("2026-02-28", 1)).toBe("2026-03-01");
  });

  it("has a statements path that round-trips", () => {
    expect(statementsPath(7)).toBe("/contas/7?aba=faturas");
    expect(isStatementsPath("/contas/7?aba=faturas")).toBe(true);
    expect(isStatementsPath("/contas/7")).toBe(false);
    expect(isStatementsPath("/contas/7?tag=3")).toBe(false);
  });
});
