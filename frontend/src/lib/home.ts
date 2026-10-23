// Pure helpers of the Home summary, kept apart from Svelte so they are cheap to unit test.

import type { HomeAccountView, HomeSummaryView } from "$bindings";
import { registerPath } from "./register";

/** Where the "Sem tags" card leads; null when there is nothing without tags. */
export function untaggedLink(summary: Pick<HomeSummaryView, "untaggedCount" | "untaggedAccountId">): string | null {
  if (summary.untaggedCount <= 0 || summary.untaggedAccountId <= 0) return null;
  return registerPath(summary.untaggedAccountId, { untagged: true });
}

/** The real account with the most entries without tags, looked up in the summary's lists. */
export function untaggedAccount(summary: Pick<HomeSummaryView, "assets" | "liabilities" | "untaggedAccountId">): HomeAccountView | undefined {
  return [...(summary.assets ?? []), ...(summary.liabilities ?? [])].find((a) => a.id === summary.untaggedAccountId);
}

/** A ledger with no real account to show: Home invites the user to create one. */
export function hasNoAccounts(summary: Pick<HomeSummaryView, "assets" | "liabilities">): boolean {
  return (summary.assets ?? []).length === 0 && (summary.liabilities ?? []).length === 0;
}

/** How the month result reads: a surplus, a shortfall, or neither. */
export function resultTone(result: number): "positive" | "negative" | "flat" {
  return result > 0 ? "positive" : result < 0 ? "negative" : "flat";
}
