import { describe, expect, it } from "vitest";
import { detect, type Txn } from "./detect";

const monthly = (
  payeeId: number,
  day: number,
  amounts: number[],
  startMonth: number,
  kind: "expense" | "income" = "expense",
): Txn[] =>
  amounts.map((amount, i) => ({
    id: payeeId * 100 + i,
    date: `2026-${String(startMonth + i).padStart(2, "0")}-${String(day).padStart(2, "0")}`,
    amount,
    payeeId,
    description: "x",
    kind,
    fromId: 1,
    toId: 9,
  }));

describe("recurrence detection (mock port of the Go detection)", () => {
  it("finds a stable monthly subscription", () => {
    const [s] = detect(monthly(1, 12, [3990, 3990, 3990, 3990], 1), "2026-04-20", [], new Set());
    expect(s.interval).toBe("monthly");
    expect(s.amountState).toBe("fixed");
    expect(s.amount).toBe(3990);
    expect(s.next).toBe("2026-05-12");
    expect(s.rule.day).toEqual({ kind: "list", days: [12] });
  });

  it("suggests a variable bill as an estimate with the average", () => {
    const [s] = detect(monthly(2, 10, [9870, 11230, 8450, 10110, 12090], 1), "2026-06-12", [], new Set());
    expect(s.amountState).toBe("estimated");
    expect(s.amount).toBe(10350);
  });

  it("reads a salary that moves to business days", () => {
    const txns: Txn[] = ["2026-01-05", "2026-02-06", "2026-03-05", "2026-04-06"].map((date, i) => ({
      id: i + 1,
      date,
      amount: 500000,
      payeeId: 3,
      description: "Salário",
      kind: "income",
      fromId: 7,
      toId: 1,
    }));
    const [s] = detect(txns, "2026-04-20", [], new Set());
    expect(s.rule.day).toEqual({ kind: "list", days: [5] });
    expect(s.adjust).toBe("next");
  });

  it("leaves out erratic series, ended ones, too few, covered and dismissed", () => {
    const erratic: Txn[] = ["2026-01-03", "2026-01-19", "2026-03-02", "2026-03-05"].map((date, i) => ({
      id: i + 1,
      date,
      amount: 1000 * (i + 1),
      payeeId: 6,
      description: "x",
      kind: "expense",
      fromId: 1,
      toId: 9,
    }));
    expect(detect(erratic, "2026-04-01", [], new Set())).toEqual([]);
    expect(detect(monthly(8, 12, [3990, 3990, 3990], 1), "2026-09-20", [], new Set())).toEqual([]);
    expect(detect(monthly(9, 12, [3990, 3990], 1), "2026-03-20", [], new Set())).toEqual([]);
    const txns = [...monthly(1, 12, [3990, 3990, 3990, 3990], 1), ...monthly(2, 10, [1000, 1000, 1000], 2)];
    expect(
      detect(txns, "2026-04-20", [{ payeeId: 1, description: "", kind: "expense" }], new Set()).map((s) => s.payeeId),
    ).toEqual([2]);
    const first = detect(txns, "2026-04-20", [], new Set());
    expect(detect(txns, "2026-04-20", [], new Set([first[0].key])).map((s) => s.payeeId)).not.toContain(
      first[0].payeeId,
    );
  });

  it("finds weekly, yearly and month-end series", () => {
    const weekly: Txn[] = ["2026-03-03", "2026-03-10", "2026-03-17", "2026-03-24"].map((date, i) => ({
      id: i + 1,
      date,
      amount: 20000,
      payeeId: 4,
      description: "x",
      kind: "expense",
      fromId: 1,
      toId: 9,
    }));
    expect(detect(weekly, "2026-03-28", [], new Set())[0]).toMatchObject({ interval: "weekly", next: "2026-03-31" });
    const yearly: Txn[] = ["2023-08-14", "2024-08-15", "2025-08-13"].map((date, i) => ({
      id: i + 1,
      date,
      amount: 45000,
      payeeId: 5,
      description: "x",
      kind: "expense",
      fromId: 1,
      toId: 9,
    }));
    expect(detect(yearly, "2026-03-01", [], new Set())[0]).toMatchObject({ interval: "yearly", next: "2026-08-14" });
    const monthEnd: Txn[] = ["2026-01-31", "2026-02-28", "2026-03-31"].map((date, i) => ({
      id: i + 1,
      date,
      amount: 100000,
      payeeId: 10,
      description: "x",
      kind: "income",
      fromId: 7,
      toId: 1,
    }));
    expect(detect(monthEnd, "2026-04-10", [], new Set())[0]).toMatchObject({ next: "2026-04-30" });
  });
});
