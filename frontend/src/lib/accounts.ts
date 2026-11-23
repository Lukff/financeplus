import type { LucideIcon } from "@lucide/svelte";
import Banknote from "@lucide/svelte/icons/banknote";
import Briefcase from "@lucide/svelte/icons/briefcase";
import CreditCard from "@lucide/svelte/icons/credit-card";
import Folder from "@lucide/svelte/icons/folder";
import HandCoins from "@lucide/svelte/icons/hand-coins";
import Landmark from "@lucide/svelte/icons/landmark";
import PiggyBank from "@lucide/svelte/icons/piggy-bank";
import Receipt from "@lucide/svelte/icons/receipt";
import TrendingUp from "@lucide/svelte/icons/trending-up";
import type { AccountView } from "$bindings";
import { m } from "$lib/paraglide/messages";

export type AccountType = "asset" | "liability" | "income" | "expense" | "equity";

export interface Kind {
  id: string;
  type: AccountType;
  icon: LucideIcon;
  label: () => string;
  /** One-word label for the compact type picker; the full label stays the accessible name. */
  short: () => string;
}

/** What the user says an account is. The Go core turns it into type, subtype and place. */
export const kinds: readonly Kind[] = [
  {
    id: "checking",
    type: "asset",
    icon: Landmark,
    label: () => m.account_kind_checking(),
    short: () => m.account_kind_short_checking(),
  },
  {
    id: "savings",
    type: "asset",
    icon: PiggyBank,
    label: () => m.account_kind_savings(),
    short: () => m.account_kind_short_savings(),
  },
  {
    id: "cash",
    type: "asset",
    icon: Banknote,
    label: () => m.account_kind_cash(),
    short: () => m.account_kind_short_cash(),
  },
  {
    id: "credit_card",
    type: "liability",
    icon: CreditCard,
    label: () => m.account_kind_credit_card(),
    short: () => m.account_kind_short_credit_card(),
  },
  {
    id: "investment",
    type: "asset",
    icon: TrendingUp,
    label: () => m.account_kind_investment(),
    short: () => m.account_kind_short_investment(),
  },
  {
    id: "loan",
    type: "liability",
    icon: HandCoins,
    label: () => m.account_kind_loan(),
    short: () => m.account_kind_short_loan(),
  },
  {
    id: "receivable",
    type: "asset",
    icon: Receipt,
    label: () => m.account_kind_receivable(),
    short: () => m.account_kind_short_receivable(),
  },
  {
    id: "income_source",
    type: "income",
    icon: Briefcase,
    label: () => m.account_kind_income_source(),
    short: () => m.account_kind_short_income_source(),
  },
];

const groupNames: Record<string, () => string> = {
  bank: () => m.account_group_bank(),
  cash: () => m.account_group_cash(),
  credit_card: () => m.account_group_credit_card(),
  investment: () => m.account_group_investment(),
  loan: () => m.account_group_loan(),
  receivable: () => m.account_group_receivable(),
};

/** Name for a group the app creates on demand, in the user's language. */
export function groupName(key: string): string {
  return groupNames[key]?.() ?? key;
}

const icons: Record<string, LucideIcon> = {
  bank: Landmark,
  savings: PiggyBank,
  cash: Banknote,
  credit_card: CreditCard,
  investment: TrendingUp,
  loan: HandCoins,
  receivable: Receipt,
  income_source: Briefcase,
};

export function accountIcon(account: Pick<AccountView, "subtype" | "placeholder">): LucideIcon {
  return (!account.placeholder && icons[account.subtype]) || Folder;
}

/** Plain-language name of a root account, by type. Technical names stay in the advanced mode. */
export function rootLabel(type: string): string {
  switch (type) {
    case "asset":
      return m.accounts_have();
    case "liability":
      return m.accounts_owe();
    case "income":
      return m.accounts_income();
    case "expense":
      return m.accounts_expense();
    default:
      return m.accounts_equity();
  }
}

/** The accounting term for a root, shown only in the advanced mode. */
export function rootTerm(type: string): string {
  switch (type) {
    case "asset":
      return m.accounts_term_asset();
    case "liability":
      return m.accounts_term_liability();
    case "income":
      return m.accounts_term_income();
    case "expense":
      return m.accounts_term_expense();
    default:
      return m.accounts_term_equity();
  }
}

/** What to call an account in lists: roots get their plain-language label, others their own name. */
export function displayName(account: AccountView): string {
  return account.root ? rootLabel(account.type) : account.name;
}

/** "O que eu tenho › Bancos › Nubank": the account's place in the tree. */
export function pathLabel(accounts: readonly AccountView[], id: number): string {
  const byId = new Map(accounts.map((a) => [a.id, a]));
  const parts: string[] = [];
  for (let a = byId.get(id); a; a = byId.get(a.parentId)) parts.unshift(displayName(a));
  return parts.join(" › ");
}

/** The ids of an account and everything below it. */
export function subtreeIds(accounts: readonly AccountView[], id: number): Set<number> {
  const ids = new Set([id]);
  for (const a of accounts) {
    if (ids.has(a.parentId)) ids.add(a.id);
  }
  // The list is in tree order (parents before children), so one pass above is enough.
  return ids;
}
