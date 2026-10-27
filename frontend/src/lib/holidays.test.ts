import { describe, expect, it } from "vitest";
import { easter, national } from "./holidays";

describe("national holidays", () => {
  it("computes Easter for known years", () => {
    const known: Record<number, string> = {
      2020: "2020-04-12", 2024: "2024-03-31", 2026: "2026-04-05", 2027: "2027-03-28", 2030: "2030-04-21", 2035: "2035-03-25",
    };
    for (const [year, date] of Object.entries(known)) expect(easter(Number(year))).toBe(date);
  });

  it("lists the national holidays of 2026 by date, Carnival marked optional", () => {
    const list = national(2026);
    expect(list.map((h) => h.date)).toEqual([
      "2026-01-01", "2026-02-16", "2026-02-17", "2026-04-03", "2026-04-21", "2026-05-01", "2026-06-04", "2026-09-07",
      "2026-10-12", "2026-11-02", "2026-11-15", "2026-11-20", "2026-12-25",
    ]);
    expect(list.filter((h) => h.optional).map((h) => h.key)).toEqual(["carnival_monday", "carnival_tuesday"]);
  });

  it("has Consciência Negra from 2024 only", () => {
    expect(national(2023).some((h) => h.key === "black_awareness")).toBe(false);
    expect(national(2024).some((h) => h.key === "black_awareness")).toBe(true);
  });
});

import { adjustDate, isBusinessDay } from "./holidays";

describe("business days", () => {
  const cal = { carnival: false, user: [] };
  it("skips weekends and holidays in a chain", () => {
    expect(isBusinessDay(cal, "2026-04-03")).toBe(false); // Good Friday
    expect(adjustDate(cal, "2026-04-03", "next")).toBe("2026-04-06");
    expect(adjustDate(cal, "2026-04-05", "previous")).toBe("2026-04-02");
    expect(adjustDate(cal, "2028-12-31", "next")).toBe("2029-01-02");
    expect(adjustDate(cal, "2026-04-04", "none")).toBe("2026-04-04");
  });
  it("counts Carnival only when the setting is on, and the user's holidays", () => {
    expect(isBusinessDay(cal, "2026-02-16")).toBe(true);
    expect(isBusinessDay({ carnival: true, user: [] }, "2026-02-16")).toBe(false);
    expect(isBusinessDay({ carnival: false, user: [{ date: "2020-07-09", yearly: true }] }, "2031-07-09")).toBe(false);
  });
});
