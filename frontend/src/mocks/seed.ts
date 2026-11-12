// E2E test seed (T11). Mock bindings only: this file is reached from src/mocks/services.ts, which
// the build aliases in just when VITE_MOCK_BINDINGS=1, so it never exists in the production bundle.
//
// A test sets `window.__mockSeed` (Playwright: `page.addInitScript`, see `seedLedger` in
// frontend/e2e/helpers.ts) before the page loads. The first time a ledger is opened the mock
// applies it through the same service methods the dialogs call, so the seed obeys the same rules
// (balance, one tag per tree, name checks). Use it for the SETUP of a test; a test whose subject
// is creating an account, a tag or an entry still goes through the dialogs.

export interface SeedAccount {
  name: string;
  /** An account kind of AccountService.Create; checking by default. */
  kind?: string;
  /** Opening balance in centavos (natural sign), dated today. */
  opening?: number;
  closingDay?: number;
  dueDay?: number;
}

export interface SeedTag {
  name: string;
  /** The parent tag's name; omitted for a tree root. */
  parent?: string;
}

export interface SeedEntry {
  /** expense by default ("Gastei"). */
  kind?: "expense" | "income" | "transfer";
  /** Centavos, positive. */
  amount: number;
  description: string;
  /** The real account the money leaves (expense, transfer) or enters (income); the first seeded account by default. */
  account?: string;
  /** Transfer only: the account that receives it. */
  to?: string;
  tags?: string[];
  /** YYYY-MM-DD; today by default. */
  date?: string;
}

export interface MockSeed {
  accounts?: SeedAccount[];
  tags?: SeedTag[];
  /** Created in the given order, after the accounts and tags. */
  entries?: SeedEntry[];
}

interface Services {
  accounts: () => { id: number; name: string }[];
  tags: () => { id: number; name: string }[];
  createAccount: (input: unknown) => Promise<unknown>;
  createTag: (input: { parentId: number; name: string; colorSlot: number }) => Promise<unknown>;
  createEntry: (input: unknown) => Promise<unknown>;
}

/** The group (placeholder parent) the dialogs name for each kind, like the account_group_* messages. */
const GROUPS: Record<string, string> = {
  checking: "Bancos", savings: "Bancos", cash: "Dinheiro", credit_card: "Cartões de crédito",
  investment: "Investimentos", loan: "Empréstimos", receivable: "A receber",
};

function today(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** Applies the seed a test left in `globalThis.__mockSeed`, once. Called when a ledger is opened. */
export async function applySeed(svc: Services): Promise<void> {
  const g = globalThis as { __mockSeed?: MockSeed; __mockSeedApplied?: boolean };
  if (!g.__mockSeed || g.__mockSeedApplied) return;
  g.__mockSeedApplied = true;
  const seed = g.__mockSeed;
  const named = (list: { id: number; name: string }[], name: string, what: string) =>
    list.find((x) => x.name === name)?.id ?? (() => { throw new Error(`seed: unknown ${what} "${name}"`); })();

  for (const a of seed.accounts ?? []) {
    const kind = a.kind ?? "checking";
    await svc.createAccount({
      name: a.name, kind, parentId: 0,
      groupName: GROUPS[kind] ?? "",
      closingDay: a.closingDay ?? 0, dueDay: a.dueDay ?? 0,
      openingBalance: a.opening ?? 0, openingDate: today(),
      openingDescription: "Saldo inicial", openingAccountName: "Saldos iniciais",
    });
  }
  for (const t of seed.tags ?? []) {
    await svc.createTag({ parentId: t.parent ? named(svc.tags(), t.parent, "parent tag") : 0, name: t.name, colorSlot: 0 });
  }
  const first = seed.accounts?.[0]?.name;
  for (const e of seed.entries ?? []) {
    const kind = e.kind ?? "expense";
    const account = e.account ?? first;
    const real = account ? named(svc.accounts(), account, "account") : 0;
    const to = e.to ? named(svc.accounts(), e.to, "account") : 0;
    await svc.createEntry({
      kind, amount: e.amount, description: e.description, notes: "", date: e.date ?? today(), time: "",
      fromId: kind === "income" ? 0 : real, toId: kind === "income" ? real : kind === "transfer" ? to : 0,
      tagIds: kind === "transfer" ? null : (e.tags ?? []).map((n) => named(svc.tags(), n, "tag")),
    });
  }
}
