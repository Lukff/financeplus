// Pure helpers of the Home summary, kept apart from Svelte so they are cheap to unit test.

import type { HomeSummaryView } from "$bindings";

/** A ledger with no real account to show: Home invites the user to create one. */
export function hasNoAccounts(summary: Pick<HomeSummaryView, "assets" | "liabilities">): boolean {
  return (summary.assets ?? []).length === 0 && (summary.liabilities ?? []).length === 0;
}

/** How the month result reads: a surplus, a shortfall, or neither. */
export function resultTone(result: number): "positive" | "negative" | "flat" {
  return result > 0 ? "positive" : result < 0 ? "negative" : "flat";
}
