// The pure part of the command bar's search mode: which typed text is an amount, and how accounts,
// tags and payees are matched. Entries are matched in Go (RegisterService.All).

import { scoreText } from "./commands";
import { parseLocale, type AppLocale } from "./locale";
import { getLocale } from "./paraglide/runtime";

/** Rows shown per group; "Ver todos" opens the rest. */
export const SEARCH_LIMIT = 5;

export interface Named {
  label: string;
}

export interface SearchGroup<T extends Named = Named> {
  items: T[];
  /** Matches left out by SEARCH_LIMIT. */
  more: number;
}

const AMOUNT_PT = /^(?:r\$)?\s*[-−]?\s*(\d{1,3}(?:\.\d{3})+|\d+)(?:,(\d{1,2}))?$/i;
const AMOUNT_EN = /^(?:r\$)?\s*[-−]?\s*(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{1,2}))?$/i;

/** Centavos when the text reads as an amount in the active locale; null otherwise. */
export function amountQuery(text: string, loc: AppLocale = parseLocale(getLocale())): number | null {
  const pattern = loc === "en" ? AMOUNT_EN : AMOUNT_PT;
  const match = pattern.exec(text.trim());
  if (!match) return null;
  const thousands = loc === "en" ? "," : ".";
  const cents = Number(match[1].replaceAll(thousands, "")) * 100 + Number((match[2] ?? "").padEnd(2, "0"));
  return cents > 0 && Number.isSafeInteger(cents) ? cents : null;
}

function match<T extends Named>(list: readonly T[], term: string): SearchGroup<T> {
  const found = list
    .map((item, i) => ({ item, i, s: scoreText(item.label, "", term) }))
    .filter((x) => x.s > 0)
    .sort((a, b) => b.s - a.s || a.i - b.i)
    .map((x) => x.item);
  return { items: found.slice(0, SEARCH_LIMIT), more: Math.max(0, found.length - SEARCH_LIMIT) };
}

/** Accounts, tags and payees whose name matches the typed text (every word starts a word of it). */
export function searchGroups<T extends Named>(
  lists: { accounts: readonly T[]; tags: readonly T[]; payees: readonly T[] },
  term: string,
) {
  return { accounts: match(lists.accounts, term), tags: match(lists.tags, term), payees: match(lists.payees, term) };
}
