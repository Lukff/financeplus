import { describe, expect, it } from "vitest";
import {
  cardsNeedingPayer,
  cashFlowCategories,
  cashFlowPath,
  groupPending,
  parseHorizon,
  payersList,
  pendingLink,
  toggleAccount,
  type CashFlowCard,
  type CashFlowPending,
} from "./cashFlow";

describe("horizon and accounts in the URL", () => {
  it("reads horizonte, only 3, 6 or 12", () => {
    expect(parseHorizon("/relatorios?aba=caixa&horizonte=12")).toBe(12);
    expect(parseHorizon("/relatorios?aba=caixa&horizonte=5")).toBeNull();
    expect(parseHorizon("/relatorios?aba=caixa")).toBeNull();
  });

  it("writes the tab, the accounts and a non-default horizon", () => {
    expect(cashFlowPath([], 6)).toBe("/relatorios?aba=caixa");
    expect(cashFlowPath([3, 4], 12)).toBe("/relatorios?aba=caixa&contas=3%2C4&horizonte=12");
  });
});

describe("toggleAccount", () => {
  it("unchecks from the default (all), re-checking everything goes back to the default", () => {
    expect(toggleAccount([], [1, 2, 3], 2)).toEqual([1, 3]);
    expect(toggleAccount([1, 3], [1, 2, 3], 2)).toEqual([]);
  });
  it("never leaves nothing selected", () => {
    expect(toggleAccount([1], [1, 2], 1)).toEqual([1]);
  });
});

describe("chart and links", () => {
  it("labels the first point Hoje and the others day/month", () => {
    const cats = cashFlowCategories(
      [
        { date: "2026-10-15", balance: 10, kind: "start" },
        { date: "2026-10-20", balance: 5, kind: "event" },
      ],
      "2026-10-15",
      "Hoje",
    );
    expect(cats.map((c) => c.label)).toEqual(["Hoje", "20/10"]);
    expect(cats[1].values.balance).toBe(5);
  });

  const base: CashFlowPending = {
    kind: "no_amount",
    date: "",
    description: "",
    accountId: 7,
    accountName: "",
    transactionId: 1,
    scheduleId: 0,
    installmentPlanId: 0,
    cardAccountId: 0,
    month: "",
    amount: null,
  };
  it("sends a pending item to the schedule, the statements or the register", () => {
    expect(pendingLink({ ...base, scheduleId: 4 })).toBe("/planejar");
    expect(pendingLink({ ...base, kind: "statement_overdue", cardAccountId: 9 })).toBe("/contas/9?aba=faturas");
    expect(pendingLink(base)).toBe("/contas/7");
  });

  it("groups the occurrences of one schedule into one row with the count and the date range", () => {
    const luz = (date: string, transactionId: number): CashFlowPending => ({
      ...base,
      scheduleId: 4,
      description: "Conta de luz",
      date,
      transactionId,
    });
    const groups = groupPending([
      luz("2026-12-20", 12),
      luz("2026-11-20", 11),
      { ...base, scheduleId: 5, description: "Internet", date: "2026-11-10", transactionId: 20 },
      luz("2027-04-20", 16),
      { ...base, kind: "overdue", scheduleId: 4, description: "Conta de luz", date: "2026-10-20", transactionId: 10 },
    ]);
    expect(groups.map((g) => [g.kind, g.name, g.count, g.from, g.to])).toEqual([
      ["no_amount", "Conta de luz", 3, "2026-11-20", "2027-04-20"],
      ["no_amount", "Internet", 1, "2026-11-10", "2026-11-10"],
      ["overdue", "Conta de luz", 1, "2026-10-20", "2026-10-20"],
    ]);
    expect(groups[0].first.transactionId).toBe(11);
  });

  it("keeps entries without a schedule apart", () => {
    const a = { ...base, description: "A", transactionId: 1 };
    const stmt = (month: string): CashFlowPending => ({
      ...base,
      kind: "statement_overdue",
      accountName: "Visa",
      cardAccountId: 9,
      month,
      transactionId: 0,
    });
    const groups = groupPending([a, { ...a, transactionId: 2 }, stmt("2026-09"), stmt("2026-10")]);
    expect(groups.map((g) => g.count)).toEqual([1, 1, 1, 1]);
    expect(groups[2].name).toBe("Visa");
  });

  it("asks only for cards without a payer that were not answered", () => {
    const card = (accountId: number, needsPayerAccount: boolean) => ({ accountId, needsPayerAccount }) as CashFlowCard;
    expect(
      cardsNeedingPayer([card(1, true), card(2, true), card(3, false)], { 2: 10 }).map((c) => c.accountId),
    ).toEqual([1]);
    expect(payersList({ 2: 10 })).toEqual([{ cardAccountId: 2, accountId: 10 }]);
  });
});
