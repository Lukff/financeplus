// Pure helpers of the report filters: period shortcuts, the URL query and the ReportService
// filter. No Svelte here so they are cheap to unit test. Dates are calendar days (YYYY-MM-DD),
// never touched by a time zone.

export const REPORTS_PATH = "/relatorios";

export type ReportTab = "gastos" | "comparar" | "patrimonio" | "caixa";
export const reportTabs: readonly ReportTab[] = ["gastos", "comparar", "patrimonio", "caixa"];
export const defaultReportTab: ReportTab = "gastos";

export type ReportPeriod = "este-mes" | "mes-passado" | "3-meses" | "6-meses" | "12-meses" | "24-meses" | "tudo" | "este-ano" | "personalizado";
export const reportPeriods: readonly ReportPeriod[] = ["este-mes", "mes-passado", "3-meses", "6-meses", "12-meses", "24-meses", "tudo", "este-ano", "personalizado"];

/**
 * Periods only the net worth tab offers: 24 months and "tudo" (from the first movement, an empty
 * `from`). Saved filter sets cannot hold them, like a custom range.
 */
export const netWorthOnlyPeriods: readonly ReportPeriod[] = ["24-meses", "tudo"];
export const defaultReportPeriod: ReportPeriod = "12-meses";

/** What the filter bar edits. `from` and `to` are always a valid, ordered range. */
export interface ReportFilterState {
  period: ReportPeriod;
  from: string;
  to: string;
  tagIds: number[];
  accountIds: number[];
  includeUntagged: boolean;
}

/** The ReportService filter (services.ReportFilter). */
export interface ServiceReportFilter {
  from: string;
  to: string;
  tagIds: number[];
  accountIds: number[];
  includeUntagged: boolean;
}

const pad = (n: number) => String(n).padStart(2, "0");
const iso = (y: number, m: number, d: number) => `${String(y).padStart(4, "0")}-${pad(m)}-${pad(d)}`;

/** Days in a month (month 1-12), leap years included. */
export function daysInMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

/** Whether `value` is a real calendar day written YYYY-MM-DD. */
export function isValidDate(value: string | null | undefined): value is string {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value ?? "");
  if (!match) return false;
  const [y, m, d] = [Number(match[1]), Number(match[2]), Number(match[3])];
  return y >= 1 && m >= 1 && m <= 12 && d >= 1 && d <= daysInMonth(y, m);
}

function parts(date: string): [number, number, number] {
  return [Number(date.slice(0, 4)), Number(date.slice(5, 7)), Number(date.slice(8, 10))];
}

/** First day of the month that is `back` months before the one of `today` (year changes handled). */
function monthStart(today: string, back: number): string {
  const [y, m] = parts(today);
  const index = y * 12 + (m - 1) - back;
  return iso(Math.floor(index / 12), (index % 12) + 1, 1);
}

function monthEnd(today: string, back: number): string {
  const start = monthStart(today, back);
  const [y, m] = parts(start);
  return iso(y, m, daysInMonth(y, m));
}

/**
 * The range of a shortcut. Ranges are whole calendar months, since the reports group by month:
 * "últimos N meses" is the current month plus the N-1 before it, "este ano" runs from January to
 * the end of the current month, "tudo" has no start (the first movement of the ledger).
 * "personalizado" has no range of its own (null).
 */
export function periodRange(period: ReportPeriod, today: string): { from: string; to: string } | null {
  switch (period) {
    case "este-mes":
      return { from: monthStart(today, 0), to: monthEnd(today, 0) };
    case "mes-passado":
      return { from: monthStart(today, 1), to: monthEnd(today, 1) };
    case "3-meses":
      return { from: monthStart(today, 2), to: monthEnd(today, 0) };
    case "6-meses":
      return { from: monthStart(today, 5), to: monthEnd(today, 0) };
    case "12-meses":
      return { from: monthStart(today, 11), to: monthEnd(today, 0) };
    case "24-meses":
      return { from: monthStart(today, 23), to: monthEnd(today, 0) };
    case "tudo":
      return { from: "", to: monthEnd(today, 0) };
    case "este-ano":
      return { from: iso(parts(today)[0], 1, 1), to: monthEnd(today, 0) };
    case "personalizado":
      return null;
  }
}

/** The filter a report opens with: the last 12 months, nothing else. */
export function defaultFilter(today: string): ReportFilterState {
  const range = periodRange(defaultReportPeriod, today)!;
  return { period: defaultReportPeriod, ...range, tagIds: [], accountIds: [], includeUntagged: false };
}

/** The state after choosing a period; a custom one keeps the range already on screen. */
export function withPeriod(filter: ReportFilterState, period: ReportPeriod, today: string): ReportFilterState {
  const range = periodRange(period, today);
  return range ? { ...filter, period, ...range } : { ...filter, period };
}

/** The state after typing a custom range; null when it is not a valid, ordered range. */
export function withCustomRange(filter: ReportFilterState, from: string, to: string): ReportFilterState | null {
  if (!isValidDate(from) || !isValidDate(to) || from > to) return null;
  return { ...filter, period: "personalizado", from, to };
}

/** Whether the filter differs from the default one (what "Limpar filtros" would change). */
export function isFiltered(filter: ReportFilterState, today: string): boolean {
  const base = defaultFilter(today);
  return (
    filter.period !== base.period ||
    filter.from !== base.from ||
    filter.to !== base.to ||
    filter.tagIds.length > 0 ||
    filter.accountIds.length > 0 ||
    filter.includeUntagged
  );
}

/**
 * The query string (without "?") of a tab and a filter. Defaults are left out, a shortcut period
 * is stored by name (the dates follow today) and only a custom one carries `de` and `ate`.
 */
export function toQuery(tab: ReportTab, filter: ReportFilterState): string {
  const params = new URLSearchParams();
  if (tab !== defaultReportTab) params.set("aba", tab);
  if (filter.period !== defaultReportPeriod) params.set("periodo", filter.period);
  if (filter.period === "personalizado") {
    params.set("de", filter.from);
    params.set("ate", filter.to);
  }
  if (filter.tagIds.length) params.set("tags", filter.tagIds.join(","));
  if (filter.accountIds.length) params.set("contas", filter.accountIds.join(","));
  if (filter.includeUntagged) params.set("sem-tags", "1");
  return params.toString();
}

/** The hash path of the reports screen for a tab and a filter. */
export function reportsPath(tab: ReportTab, filter: ReportFilterState): string {
  const query = toQuery(tab, filter);
  return query ? `${REPORTS_PATH}?${query}` : REPORTS_PATH;
}

function parseIds(value: string | null): number[] {
  if (!value) return [];
  const ids: number[] = [];
  for (const piece of value.split(",")) {
    if (!/^[0-9]+$/.test(piece)) continue;
    const id = Number(piece);
    if (id > 0 && Number.isSafeInteger(id) && !ids.includes(id)) ids.push(id);
  }
  return ids;
}

/**
 * Reads a path (or just its query) back. Anything unknown or invalid falls back to the default of
 * that field: an unknown tab or period, a bad or reversed custom range, ids that are not numbers.
 */
export function parseReportPath(path: string, today: string): { tab: ReportTab; filter: ReportFilterState } {
  const query = path.includes("?") ? path.slice(path.indexOf("?") + 1) : path.startsWith(REPORTS_PATH) ? "" : path;
  const params = new URLSearchParams(query);
  const tabParam = params.get("aba");
  const tab = reportTabs.find((t) => t === tabParam) ?? defaultReportTab;

  let filter = defaultFilter(today);
  const periodParam = params.get("periodo");
  let period = reportPeriods.find((p) => p === periodParam);
  if (period && netWorthOnlyPeriods.includes(period) && tab !== "patrimonio") period = undefined;
  // The net worth tab used to have its own `meses` range; an old link maps onto the shared period.
  if (!periodParam && tab === "patrimonio" && !params.has("de") && !params.has("ate")) {
    period = periodOfMeses(params.get("meses")) ?? period;
  }
  if (period === "personalizado") {
    filter = withCustomRange(filter, params.get("de") ?? "", params.get("ate") ?? "") ?? filter;
  } else if (period) {
    filter = withPeriod(filter, period, today);
  } else if (!periodParam && params.has("de") && params.has("ate")) {
    // A bare range (a link written by hand) is a custom period.
    filter = withCustomRange(filter, params.get("de") ?? "", params.get("ate") ?? "") ?? filter;
  }
  filter = { ...filter, tagIds: parseIds(params.get("tags")), accountIds: parseIds(params.get("contas")), includeUntagged: params.get("sem-tags") === "1" };
  return { tab, filter };
}

/** The period an old net worth `meses` value (6, 12, 24, todos) stands for; null for anything else. */
export function periodOfMeses(value: string | null): ReportPeriod | null {
  return value === "6" ? "6-meses" : value === "12" ? "12-meses" : value === "24" ? "24-meses" : value === "todos" ? "tudo" : null;
}

/** Whether a tab filters by tags (the net worth tab does not). */
export function tabUsesTags(tab: ReportTab): boolean {
  return tab !== "patrimonio";
}

/** The ReportService filter. Tags (and the "Sem tags" switch) are dropped when the tab ignores them. */
export function toServiceFilter(filter: ReportFilterState, options: { tags?: boolean } = {}): ServiceReportFilter {
  const tags = options.tags ?? true;
  return {
    from: filter.from,
    to: filter.to,
    tagIds: tags ? [...filter.tagIds] : [],
    accountIds: [...filter.accountIds],
    includeUntagged: tags && filter.includeUntagged,
  };
}
