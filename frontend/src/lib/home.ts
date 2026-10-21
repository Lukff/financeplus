// Pure helpers of the Home summary, kept apart from Svelte so they are cheap to unit test.

import type { HomeAccountView, HomeSummaryView } from "$bindings";
import { registerPath } from "./register";

/** Where the "Sem categoria" card leads; null when there is nothing to categorize. */
export function uncategorizedLink(summary: Pick<HomeSummaryView, "uncategorizedCount" | "uncategorizedAccountId">): string | null {
  if (summary.uncategorizedCount <= 0 || summary.uncategorizedAccountId <= 0) return null;
  return registerPath(summary.uncategorizedAccountId, { uncategorized: true });
}

/** The real account with the most uncategorized entries, looked up in the summary's lists. */
export function uncategorizedAccount(summary: Pick<HomeSummaryView, "assets" | "liabilities" | "uncategorizedAccountId">): HomeAccountView | undefined {
  return [...(summary.assets ?? []), ...(summary.liabilities ?? [])].find((a) => a.id === summary.uncategorizedAccountId);
}

/** A ledger with no real account to show: Home invites the user to create one. */
export function hasNoAccounts(summary: Pick<HomeSummaryView, "assets" | "liabilities">): boolean {
  return (summary.assets ?? []).length === 0 && (summary.liabilities ?? []).length === 0;
}

/** How the month result reads: a surplus, a shortfall, or neither. */
export function resultTone(result: number): "positive" | "negative" | "flat" {
  return result > 0 ? "positive" : result < 0 ? "negative" : "flat";
}
