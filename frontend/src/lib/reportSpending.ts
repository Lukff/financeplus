// Money is integer centavos.

import { NEUTRAL_COLOR, tagSlotColor, tagToneColor } from "./charts/chartColors";
import type { BarListItem, ChartCategory, ChartSeries } from "./charts/chartData";

/** The tab's state kept in the URL next to the shared filter keys. Defaults are left out. */
export interface SpendingState {
  /** The tag whose children are shown; 0 is the top (the roots of the trees). */
  node: number;
  /** The root tags (trees) shown at the top; empty means every tree with spending. */
  trees: number[];
  /** Months of the over-time chart: 0 follows the filter's period; otherwise 6, 12 or 24. */
  months: SpendingMonths;
  /** "Mostrar limites": on by default; `limites=0` in the URL turns it off. */
  limits: boolean;
}

export type SpendingMonths = 0 | 6 | 12 | 24;
export const spendingMonthOptions: readonly SpendingMonths[] = [0, 6, 12, 24];

export const spendingKeys = ["no", "arvores", "meses", "limites"] as const;

export const defaultSpendingState: SpendingState = { node: 0, trees: [], months: 0, limits: true };

function ids(value: string | null): number[] {
  const out: number[] = [];
  for (const piece of (value ?? "").split(",")) {
    if (!/^[0-9]+$/.test(piece)) continue;
    const id = Number(piece);
    if (id > 0 && Number.isSafeInteger(id) && !out.includes(id)) out.push(id);
  }
  return out;
}

function queryOf(path: string): URLSearchParams {
  return new URLSearchParams(path.includes("?") ? path.slice(path.indexOf("?") + 1) : "");
}

/** Reads the tab's keys from a path; anything invalid falls back to the default. */
export function parseSpendingState(path: string): SpendingState {
  const params = queryOf(path);
  const node = ids(params.get("no"))[0] ?? 0;
  const months = spendingMonthOptions.find((o) => o !== 0 && String(o) === params.get("meses")) ?? 0;
  return { node, trees: ids(params.get("arvores")), months, limits: params.get("limites") !== "0" };
}

/** The path with the tab's keys replaced by `state` (defaults omitted); other keys keep their order. */
export function withSpendingState(path: string, state: SpendingState): string {
  const cut = path.includes("?") ? path.indexOf("?") : path.length;
  const params = queryOf(path);
  for (const key of spendingKeys) params.delete(key);
  if (state.node > 0) params.set("no", String(state.node));
  if (state.trees.length) params.set("arvores", state.trees.join(","));
  if (state.months !== 0) params.set("meses", String(state.months));
  if (!state.limits) params.set("limites", "0");
  const query = params.toString();
  return query ? `${path.slice(0, cut)}?${query}` : path.slice(0, cut);
}

/** Moves the tab's keys of `from` onto `to` (a path built by the shared filter), so a filter change keeps the node. */
export function carrySpendingState(from: string, to: string): string {
  return withSpendingState(to, parseSpendingState(from));
}

export interface FlatTag {
  id: number;
  parentId: number;
  name: string;
  hidden: boolean;
}

type TagTreeNode = {
  id: number;
  parentId: number;
  name: string;
  hidden: boolean;
  children?: readonly TagTreeNode[] | null;
};

export function flattenTags(tree: readonly TagTreeNode[]): FlatTag[] {
  const out: FlatTag[] = [];
  const visit = (nodes: readonly TagTreeNode[]) => {
    for (const n of nodes) {
      out.push({ id: n.id, parentId: n.parentId, name: n.name, hidden: n.hidden });
      visit(n.children ?? []);
    }
  };
  visit(tree);
  return out;
}

/** The chain from the top tree down to `nodeId` (inclusive); empty for the top or an unknown tag. */
export function breadcrumb(nodeId: number, tags: readonly FlatTag[]): FlatTag[] {
  const byId = new Map(tags.map((t) => [t.id, t]));
  const chain: FlatTag[] = [];
  let cursor = byId.get(nodeId);
  const seen = new Set<number>();
  while (cursor && !seen.has(cursor.id)) {
    seen.add(cursor.id);
    chain.unshift(cursor);
    cursor = cursor.parentId ? byId.get(cursor.parentId) : undefined;
  }
  return nodeId > 0 && byId.has(nodeId) ? chain : [];
}

export function effectiveNode(node: number, tags: readonly FlatTag[]): number {
  return node > 0 && tags.some((t) => t.id === node) ? node : 0;
}

const pad = (n: number) => String(n).padStart(2, "0");

/** The YYYY-MM-DD first day of the month `back` months before the one of `date`. */
function monthStartBack(date: string, back: number): string {
  const index = Number(date.slice(0, 4)) * 12 + (Number(date.slice(5, 7)) - 1) - back;
  return `${String(Math.floor(index / 12)).padStart(4, "0")}-${pad((index % 12) + 1)}-01`;
}

export function monthSpan(from: string, to: string): number {
  return (
    (Number(to.slice(0, 4)) - Number(from.slice(0, 4))) * 12 + Number(to.slice(5, 7)) - Number(from.slice(5, 7)) + 1
  );
}

/** The longest window the chart draws when it follows a long filter period. */
export const MAX_CHART_MONTHS = 36;

/**
 * The months the over-time chart covers. `months` 6/12/24 are the last N calendar months up to the
 * month of the filter's end; 0 follows the filter's period when it spans more than one month and is
 * the last 12 months otherwise (capped at 36 months, keeping the most recent).
 */
export function chartRange(
  filter: { from: string; to: string },
  months: SpendingMonths,
): { from: string; to: string; months: number } {
  const span = monthSpan(filter.from, filter.to);
  if (months === 0 && span > 1 && span <= MAX_CHART_MONTHS) return { from: filter.from, to: filter.to, months: span };
  const count = months !== 0 ? months : span > MAX_CHART_MONTHS ? MAX_CHART_MONTHS : 12;
  return { from: monthStartBack(filter.to, count - 1), to: filter.to, months: count };
}

import { parseLocale, type AppLocale } from "./locale";
import { getLocale } from "./paraglide/runtime";

const monthNames = {
  "pt-BR": new Intl.DateTimeFormat("pt-BR", { month: "short", timeZone: "UTC" }),
  en: new Intl.DateTimeFormat("en", { month: "short", timeZone: "UTC" }),
} satisfies Record<AppLocale, Intl.DateTimeFormat>;

/** "2026-10" -> "out" (or "out/26" when the chart spans years), localized. */
export function monthLabel(key: string, withYear: boolean): string {
  const name = monthNames[parseLocale(getLocale())]
    .format(new Date(Date.UTC(Number(key.slice(0, 4)), Number(key.slice(5, 7)) - 1, 1)))
    .replace(".", "");
  return withYear ? `${name}/${key.slice(2, 4)}` : name;
}

/** Row of SpendingByTag (reports.TagRow). */
export interface TagRowData {
  tagId: number;
  name: string;
  hidden: boolean;
  hasChildren: boolean;
  amount: number;
  count: number;
}

export interface TagBreakdownData {
  parentId: number;
  rows: TagRowData[];
  direct: TagRowData;
  untagged: TagRowData;
  total: number;
  count: number;
  /** At the top only: what two rows have in common. */
  shared?: { tagA: number; tagB: number; amount: number }[] | null;
}

export interface TagSeriesData {
  tagId: number;
  name: string;
  hidden: boolean;
  hasChildren: boolean;
  amounts: number[];
  total: number;
  count: number;
}

export interface TagMonthlyData {
  parentId: number;
  months: string[];
  series: TagSeriesData[];
  direct: TagSeriesData;
  untagged: TagSeriesData;
  totals: number[];
  total: number;
  count: number;
}

/** Keys of the buckets that are not a child tag. Child tags are `tag:<id>`. */
export const DIRECT_KEY = "direct";
export const UNTAGGED_KEY = "untagged";
export const OTHERS_KEY = "others";
export const tagKey = (id: number) => `tag:${id}`;

export function tagIdOfKey(key: string): number | null {
  return key.startsWith("tag:") ? Number(key.slice(4)) || null : null;
}

/** Top series that get a slot of their own in the stacked chart; the rest merge into "Outras tags". */
export const MAX_SERIES = 7;

/**
 * Where a tag sits in its tree (root id and slot), or null when unknown. Colors come from here, never
 * from the rank: the ranking decides the order only.
 */
export type TreeInfo = (tagId: number) => { rootId: number; slot: number } | null;

/**
 * The colors of the children of one level. At the top each tree takes its own slot color; inside a
 * node the children (and "Direto") take tones of the node's slot color, in rank order. An unknown tag
 * is neutral.
 */
function levelColors(parentId: number, ids: readonly number[], extra: number, info: TreeInfo | undefined): string[] {
  if (parentId === 0) return ids.map((id) => tagSlotColor(info?.(id)?.slot));
  const slot = info?.(parentId)?.slot;
  return ids.map((_, i) => tagToneColor(slot, i, ids.length + extra));
}

export interface Labels {
  direct: (name: string) => string;
  untagged: string;
  others: string;
  hidden: (name: string) => string;
}

const nameOf = (name: string, hidden: boolean, labels: Labels) => (hidden ? labels.hidden(name) : name);

/**
 * The bars of one level: the children ranked, then "Direto em <tag>" (inside a node) or "Sem tags"
 * (at the top) when they have spending. Colors follow the rank, the same as the stacked chart.
 */
export function barItems(
  data: TagBreakdownData,
  labels: Labels,
  onlyRoots?: readonly number[],
  info?: TreeInfo,
): BarListItem[] {
  const rows =
    onlyRoots && onlyRoots.length && data.parentId === 0
      ? data.rows.filter((r) => onlyRoots.includes(r.tagId))
      : data.rows;
  const hasDirect = data.parentId !== 0 && data.direct.count > 0;
  const colors = levelColors(
    data.parentId,
    rows.map((r) => r.tagId),
    hasDirect ? 1 : 0,
    info,
  );
  const items: BarListItem[] = rows.map((r, i) => ({
    key: tagKey(r.tagId),
    label: nameOf(r.name, r.hidden, labels),
    value: r.amount,
    color: colors[i],
  }));
  if (hasDirect) {
    items.push({
      key: DIRECT_KEY,
      label: labels.direct(data.direct.name),
      value: data.direct.amount,
      color: tagToneColor(info?.(data.parentId)?.slot, rows.length, rows.length + 1),
    });
  }
  if (data.parentId === 0 && data.untagged.count > 0) {
    items.push({ key: UNTAGGED_KEY, label: labels.untagged, value: data.untagged.amount, color: NEUTRAL_COLOR });
  }
  return items;
}

/** What each other tag has in common with `tagId`, by tag id; tags that share nothing are absent. */
export function sharedWith(data: TagBreakdownData, tagId: number): Map<number, number> {
  const out = new Map<number, number>();
  for (const { tagA, tagB, amount } of data.shared ?? []) {
    if (amount === 0) continue;
    if (tagA === tagId) out.set(tagB, amount);
    else if (tagB === tagId) out.set(tagA, amount);
  }
  return out;
}

/** The sum of the bars (children, direct, untagged). Equals the total except across trees. */
export function barsSum(items: readonly BarListItem[]): number {
  return items.reduce((acc, i) => acc + i.value, 0);
}

/** How many trees (top-level groups) the bars show; the overlap notice needs two or more. */
export function treesShown(data: TagBreakdownData, onlyRoots?: readonly number[]): number {
  if (data.parentId !== 0) return 1;
  return onlyRoots && onlyRoots.length ? data.rows.filter((r) => onlyRoots.includes(r.tagId)).length : data.rows.length;
}

/** The stacked chart of one level: one series per bar (seven at most, the rest merged), by month. */
export function stackedData(
  data: TagMonthlyData,
  labels: Labels,
  options: { onlyRoots?: readonly number[]; info?: TreeInfo } = {},
): { categories: ChartCategory[]; series: ChartSeries[] } {
  const only = options.onlyRoots && options.onlyRoots.length && data.parentId === 0 ? options.onlyRoots : null;
  const kids = only ? data.series.filter((s) => only.includes(s.tagId)) : data.series;
  const series: ChartSeries[] = [];
  const values: Record<string, number[]> = {};
  const add = (key: string, label: string, color: string, amounts: number[]) => {
    series.push({ key, label, color });
    values[key] = amounts;
  };
  const shown = kids.slice(0, MAX_SERIES);
  const hasDirect = data.parentId !== 0 && data.direct.count > 0;
  const colors = levelColors(
    data.parentId,
    shown.map((s) => s.tagId),
    hasDirect ? 1 : 0,
    options.info,
  );
  shown.forEach((s, i) => add(tagKey(s.tagId), nameOf(s.name, s.hidden, labels), colors[i], s.amounts));
  const rest = kids.slice(MAX_SERIES);
  if (rest.length)
    add(
      OTHERS_KEY,
      labels.others,
      NEUTRAL_COLOR,
      data.months.map((_, i) => rest.reduce((acc, s) => acc + s.amounts[i], 0)),
    );
  if (hasDirect)
    add(
      DIRECT_KEY,
      labels.direct(data.direct.name),
      tagToneColor(options.info?.(data.parentId)?.slot, shown.length, shown.length + 1),
      data.direct.amounts,
    );
  if (data.parentId === 0 && data.untagged.count > 0)
    add(UNTAGGED_KEY, labels.untagged, NEUTRAL_COLOR, data.untagged.amounts);
  const years = new Set(data.months.map((m) => m.slice(0, 4))).size > 1;
  const categories: ChartCategory[] = data.months.map((key, i) => ({
    key,
    label: monthLabel(key, years),
    values: Object.fromEntries(series.map((s) => [s.key, values[s.key][i] ?? 0])),
  }));
  return { categories, series };
}
