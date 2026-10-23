// Pure helpers of the "A revisar" list (M2-S9), kept apart from Svelte so they are cheap to unit test.

import type { ReviewAssignment, ReviewEntry, ReviewQuery } from "$bindings";

/** The filters of the list; zero and empty values do not filter. */
export interface ReviewFilters {
  accountId: number;
  batchId: number;
  /** YYYY-MM-DD, inclusive. */
  from: string;
  to: string;
}

export const emptyFilters: ReviewFilters = { accountId: 0, batchId: 0, from: "", to: "" };

/** Rows loaded per request; "Mostrar mais" asks for the next page. */
export const PAGE_SIZE = 100;

export const REVIEW_QUERY = "revisar";

/** The hash path of the list, optionally with filters (`?aba=revisar&conta=3&importacao=2&de=…&ate=…`). */
export function reviewPath(filters: Partial<ReviewFilters> = {}): string {
  const params = new URLSearchParams({ aba: REVIEW_QUERY });
  if (filters.accountId) params.set("conta", String(filters.accountId));
  if (filters.batchId) params.set("importacao", String(filters.batchId));
  if (filters.from) params.set("de", filters.from);
  if (filters.to) params.set("ate", filters.to);
  return `/importar?${params}`;
}

/** The filters a list path carries; empty ones for anything else. */
export function filtersFromPath(path: string): ReviewFilters {
  const params = new URLSearchParams(path.split("?")[1] ?? "");
  const id = (value: string | null) => (value !== null && /^[0-9]+$/.test(value) && Number(value) > 0 ? Number(value) : 0);
  const date = (value: string | null) => (value !== null && /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : "");
  return { accountId: id(params.get("conta")), batchId: id(params.get("importacao")), from: date(params.get("de")), to: date(params.get("ate")) };
}

/** Whether any filter narrows the list. */
export const isFiltered = (f: ReviewFilters): boolean => f.accountId > 0 || f.batchId > 0 || f.from !== "" || f.to !== "";

/** The request for a page of the list. */
export function queryFor(f: ReviewFilters, limit: number, offset: number): ReviewQuery {
  return {
    accountId: f.accountId || null,
    importBatchId: f.batchId || null,
    dateFrom: f.from,
    dateTo: f.to,
    limit,
    offset,
  };
}

/** The suggestions of the selected rows, one assignment each, for "Usar as sugestões". */
export function assignmentsFor(entries: readonly ReviewEntry[], selected: ReadonlySet<number>): ReviewAssignment[] {
  const out: ReviewAssignment[] = [];
  for (const e of entries) {
    if (selected.has(e.transactionId) && e.suggestion) out.push({ transactionId: e.transactionId, tagIds: [e.suggestion.tag.id] });
  }
  return out;
}

/** The sum of the selected rows' amounts (money out is negative). */
export function selectedTotal(entries: readonly Pick<ReviewEntry, "transactionId" | "amount">[], selected: ReadonlySet<number>): number {
  return entries.reduce((sum, e) => (selected.has(e.transactionId) ? sum + e.amount : sum), 0);
}
