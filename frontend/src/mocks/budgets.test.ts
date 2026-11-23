import { describe, expect, it } from "vitest";
import { budgetsUsingAccount, budgetsUsingTag, createBudgetBackend, effective } from "./budgets";

let ledger: string | null = "a";
const svc = createBudgetBackend({
  ledgerId: () => ledger,
  tagIds: async () => [1, 2, 3],
  accountIds: async () => [10, 11, 12],
}).service;

const code = async (run: () => Promise<unknown>) => {
  try {
    await run();
    return "ok";
  } catch (e) {
    return (e as { cause: { code: string } }).cause.code;
  }
};

describe("mock BudgetService", () => {
  it("refuses like Go does", async () => {
    expect(await code(() => svc.Create({ tagId: 1, amount: 0 }))).toBe("budget_amount_invalid");
    expect(await code(() => svc.Create({ tagId: 1, amount: -1 }))).toBe("budget_amount_invalid");
    expect(await code(() => svc.Create({ tagId: 99, amount: 5 }))).toBe("budget_tag_invalid");
    expect(await code(() => svc.Create({ tagId: 1, amount: 5, accountIds: [99] }))).toBe("budget_account_invalid");
    expect(await code(() => svc.Create({ month: "2026-13", tagId: 1, amount: 5 }))).toBe("budget_month_invalid");
    expect(await code(() => svc.ListMonth("x"))).toBe("budget_month_invalid");
    expect(await code(() => svc.Delete(9999))).toBe("budget_not_found");
  });

  it("applies the overlap rule per tag and month value", async () => {
    await svc.Create({ tagId: 1, amount: 100, accountIds: [10] });
    expect(await code(() => svc.Create({ tagId: 1, amount: 100, accountIds: [10, 11] }))).toBe("budget_duplicate");
    expect(await code(() => svc.Create({ tagId: 1, amount: 100 }))).toBe("budget_duplicate");
    expect(await code(() => svc.Create({ tagId: 1, amount: 100, accountIds: [11] }))).toBe("ok");
    expect(await code(() => svc.Create({ tagId: 2, amount: 100 }))).toBe("ok"); // another tag
    expect(await code(() => svc.Create({ month: "2026-10", tagId: 1, amount: 100 }))).toBe("ok"); // exception
    expect(budgetsUsingTag("a", 1)).toBe(3);
    expect(budgetsUsingAccount("a", 10)).toBe(1);
    expect(budgetsUsingTag("other", 1)).toBe(0);
  });

  it("resolves exceptions as a whole and falls back when they are deleted", async () => {
    ledger = "b";
    const d1 = await svc.Create({ tagId: 1, amount: 100, accountIds: [10] });
    await svc.Create({ tagId: 1, amount: 200, accountIds: [11] });
    await svc.Create({ tagId: 2, amount: 300 });
    expect((await svc.ListMonth("2026-05")).map((r) => r.fromDefault)).toEqual([true, true, true]);
    const ex = await svc.CreateException(d1, "2026-05");
    expect(ex.ids).toHaveLength(2);
    expect(
      (await svc.ListMonth("2026-05"))
        .filter((r) => r.tagId === 1)
        .every((r) => !r.fromDefault && r.month === "2026-05"),
    ).toBe(true);
    expect((await svc.ListMonth("2026-04")).every((r) => r.fromDefault)).toBe(true);
    expect(await code(() => svc.CreateException(d1, "2026-05"))).toBe("budget_exception_exists");
    expect(await code(() => svc.CreateException(ex.id, "2026-06"))).toBe("budget_not_default");
    await svc.Update(ex.id, { tagId: 1, amount: 999, accountIds: [10] });
    expect((await svc.ListMonth("2026-05")).find((r) => r.id === ex.id)?.amount).toBe(999);
    for (const id of ex.ids) await svc.Delete(id);
    expect((await svc.ListMonth("2026-05")).every((r) => r.fromDefault)).toBe(true);
  });

  it("keeps ledgers apart", async () => {
    ledger = "c";
    expect(await svc.ListMonth("2026-05")).toEqual([]);
  });

  it("effective() matches the Go rule", () => {
    const all = [
      { id: 1, month: "", tagId: 1, amount: 1, accountIds: [] },
      { id: 2, month: "2026-05", tagId: 1, amount: 2, accountIds: [] },
      { id: 3, month: "", tagId: 2, amount: 3, accountIds: [] },
    ];
    expect(effective(all, "2026-05").map((r) => r.id)).toEqual([2, 3]);
    expect(effective(all, "2026-06").map((r) => r.id)).toEqual([1, 3]);
  });
});
