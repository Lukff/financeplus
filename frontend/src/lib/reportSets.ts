// Pure helpers of the saved report filters (M5-S10): what a set stores, how it lands on the filter
// bar and when the bar still matches it. No Svelte and no bindings at runtime, so they are cheap to
// unit test. The service shapes mirror internal/reportsets.

import {
  netWorthOnlyPeriods,
  reportPeriods,
  withPeriod,
  type ReportFilterState,
  type ReportPeriod,
} from "./reportFilter";

/** A saved set as ReportFilterService returns it. `period` is "" when none is stored. */
export interface SavedReportSet {
  id: number;
  tab: string;
  name: string;
  period: string;
  tagIds: number[];
  accountIds: number[];
  isDefault: boolean;
}

/** What a save or an update sends (reportsets.Filter). */
export interface SetFilterInput {
  period: string;
  tagIds: number[];
  accountIds: number[];
}

/** The longest name of a set (reportsets.MaxNameLen). */
export const MAX_SET_NAME = 60;

/** The filter on screen as a save or update sends it. A custom range travels as "personalizado". */
export function toSetInput(filter: ReportFilterState, options: { tags?: boolean } = {}): SetFilterInput {
  const tags = options.tags ?? true;
  const period = periodWillNotBeSaved(filter) ? "personalizado" : filter.period;
  return { period, tagIds: tags ? [...filter.tagIds] : [], accountIds: [...filter.accountIds] };
}

/** Whether the period on screen is a custom range (or a net-worth-only one), which a set cannot hold. */
export function periodWillNotBeSaved(filter: ReportFilterState): boolean {
  return filter.period === "personalizado" || netWorthOnlyPeriods.includes(filter.period);
}

function shortcut(period: string): ReportPeriod | null {
  const found = reportPeriods.find((p) => p === period);
  return found && found !== "personalizado" && !netWorthOnlyPeriods.includes(found) ? found : null;
}

/**
 * The bar after applying a set: its tags and accounts replace the ones on screen, its period
 * shortcut replaces the period (a set without one leaves the period as it is) and "Sem tags" is
 * switched off, since a set does not store it.
 */
export function applySet(filter: ReportFilterState, set: SavedReportSet, today: string): ReportFilterState {
  const period = shortcut(set.period);
  const base = period ? withPeriod(filter, period, today) : filter;
  return { ...base, tagIds: [...set.tagIds], accountIds: [...set.accountIds], includeUntagged: false };
}

const sameIds = (a: readonly number[], b: readonly number[]) =>
  a.length === b.length && [...a].sort((x, y) => x - y).every((id, i) => id === [...b].sort((x, y) => x - y)[i]);

/** Whether the bar still shows exactly what applying the set produces (so the set is "active"). */
export function matchesSet(filter: ReportFilterState, set: SavedReportSet, today: string): boolean {
  const period = shortcut(set.period);
  if (period && filter.period !== period) return false;
  return !filter.includeUntagged && sameIds(filter.tagIds, set.tagIds) && sameIds(filter.accountIds, set.accountIds);
}

/** The default set of a tab, if any. */
export function defaultSet(sets: readonly SavedReportSet[]): SavedReportSet | undefined {
  return sets.find((s) => s.isDefault);
}

/** Whether a reports path already carries filters in its query (the default must not override them). */
export function urlHasFilters(path: string): boolean {
  const query = path.includes("?") ? path.slice(path.indexOf("?") + 1) : "";
  const params = new URLSearchParams(query);
  return ["periodo", "de", "ate", "tags", "contas", "sem-tags"].some((key) => params.has(key));
}
