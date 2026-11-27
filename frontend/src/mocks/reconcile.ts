import type { MockAccount, MockTx } from "./model";

export interface ReconcileDeps {
  accounts: () => MockAccount[];
  txs: () => MockTx[];
  byId: (list: MockAccount[], id: number) => MockAccount;
  byTime: (a: MockTx, b: MockTx) => number;
  payeeName: (payeeId: number) => string;
  naturalSign: (type: string, raw: number) => number;
  fail: (code: string, params?: Record<string, unknown>) => never;
  ok: <T>(value: T) => Promise<T>;
}

const DATE = /^\d{4}-\d{2}-\d{2}$/;

export function createReconcileBackend(deps: ReconcileDeps) {
  const { accounts, txs, byId, byTime, payeeName, naturalSign, fail, ok } = deps;

  function reconcilable(accountId: number, date: string) {
    const account = byId(accounts(), accountId);
    if (account.type !== "asset" && account.type !== "liability")
      fail("reconcile_account_type", { account_id: accountId, type: account.type });
    if (!DATE.test(date)) fail("invalid_date", { date });
    return account;
  }

  function candidatesOf(account: MockAccount, date: string) {
    return txs()
      .filter((t) => t.date <= date)
      .sort(byTime)
      .flatMap((t) =>
        t.splits.filter((s) => s.accountId === account.id && s.reconcile !== "reconciled").map((s) => ({ t, s })),
      );
  }

  function reconciledBalance(account: MockAccount) {
    return naturalSign(
      account.type,
      txs()
        .flatMap((t) => t.splits)
        .filter((s) => s.accountId === account.id && s.reconcile === "reconciled")
        .reduce((sum, s) => sum + s.raw, 0),
    );
  }

  return {
    Start: (accountId: number, statementDate: string, statementBalance: number) => {
      const account = reconcilable(accountId, statementDate);
      const reconciled = reconciledBalance(account);
      const dates = txs()
        .flatMap((t) => t.splits)
        .filter((s) => s.accountId === accountId && s.reconcile === "reconciled")
        .map((s) => s.reconcileDate ?? "");
      const candidates = candidatesOf(account, statementDate).map(({ t, s }) => ({
        splitId: s.id,
        transactionId: t.id,
        date: t.date,
        time: t.time,
        description: t.description,
        payeeName: payeeName(t.payeeId),
        amount: naturalSign(account.type, s.raw),
        cleared: s.reconcile === "cleared",
      }));
      const clearedTotal = candidates.filter((c) => c.cleared).reduce((sum, c) => sum + c.amount, 0);
      return ok({
        accountId,
        statementDate,
        statementBalance,
        reconciledBalance: reconciled,
        lastReconcileDate: dates.sort().pop() ?? "",
        candidates,
        clearedTotal,
        difference: statementBalance - (reconciled + clearedTotal),
      });
    },

    Finish: (accountId: number, statementDate: string, statementBalance: number, markedSplitIds: number[]) => {
      const account = reconcilable(accountId, statementDate);
      const ids = [...new Set(markedSplitIds ?? [])];
      const byIdMap = new Map(candidatesOf(account, statementDate).map(({ s }) => [s.id, s]));
      let marked = 0;
      for (const id of ids) {
        const split = byIdMap.get(id);
        if (!split) return fail("reconcile_invalid_split", { split_id: id });
        marked += naturalSign(account.type, split.raw);
      }
      const reconciled = reconciledBalance(account);
      const difference = statementBalance - (reconciled + marked);
      if (difference !== 0) {
        fail("reconcile_difference", {
          difference,
          statement_balance: statementBalance,
          reconciled_balance: reconciled,
          marked_total: marked,
        });
      }
      for (const id of ids) {
        const split = byIdMap.get(id)!;
        split.reconcile = "reconciled";
        split.reconcileDate = statementDate;
      }
      return ok({ reconciled: ids.length, reconciledBalance: reconciled + marked });
    },

    SetCleared: (accountId: number, transactionIds: number[], cleared: boolean, confirmReconciled: boolean) => {
      byId(accounts(), accountId);
      const state = cleared ? "cleared" : "none";
      const wanted = new Set(transactionIds ?? []);
      const own = txs()
        .filter((t) => wanted.has(t.id))
        .flatMap((t) => t.splits.filter((s) => s.accountId === accountId).map((s) => ({ t, s })));
      const reconciled = own.filter(({ s }) => s.reconcile === "reconciled");
      if (reconciled.length > 0 && !confirmReconciled) {
        fail("reconciled_split", {
          split_ids: reconciled.map(({ s }) => s.id),
          transaction_ids: [...new Set(reconciled.map(({ t }) => t.id))],
        });
      }
      const todo = own.filter(({ s }) => s.reconcile !== state);
      for (const { s } of todo) {
        s.reconcile = state;
        s.reconcileDate = "";
      }
      return ok(todo.length);
    },
  };
}
