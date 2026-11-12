// Pure helpers of the "Comparar tags" report: the tab's own URL state (the chosen tags), the shaping
// of the service result into chart, table and overlap rows. No Svelte here so they are cheap to
// unit test. Money is integer centavos.

import { tagSlotColor, tagToneColor } from "./charts/chartColors";
import type { ChartCategory, ChartSeries } from "./charts/chartData";
import { monthLabel } from "./reportSpending";

/** The bounds of a comparison (internal/reports CompareMinTags, CompareMaxTags). */
export const COMPARE_MIN = 2;
export const COMPARE_MAX = 8;

/** Query key owned by this tab: the compared tag ids, comma separated, in the order picked. */
export const compareKey = "comparar";

function queryOf(path: string): URLSearchParams {
  return new URLSearchParams(path.includes("?") ? path.slice(path.indexOf("?") + 1) : "");
}

/** The compared tag ids of a path: positive integers, no repeats, at most COMPARE_MAX. */
export function parseCompare(path: string): number[] {
  const out: number[] = [];
  for (const piece of (queryOf(path).get(compareKey) ?? "").split(",")) {
    if (!/^[0-9]+$/.test(piece)) continue;
    const id = Number(piece);
    if (id > 0 && Number.isSafeInteger(id) && !out.includes(id)) out.push(id);
  }
  return out.slice(0, COMPARE_MAX);
}

/** The path with the tab's key replaced by `ids` (left out when empty); other keys keep their order. */
export function withCompare(path: string, ids: readonly number[]): string {
  const cut = path.includes("?") ? path.indexOf("?") : path.length;
  const params = queryOf(path);
  params.delete(compareKey);
  if (ids.length) params.set(compareKey, ids.slice(0, COMPARE_MAX).join(","));
  const query = params.toString();
  return query ? `${path.slice(0, cut)}?${query}` : path.slice(0, cut);
}

/** Moves the tab's key of `from` onto `to` (a path built by the shared filter). */
export function carryCompare(from: string, to: string): string {
  return withCompare(to, parseCompare(from));
}

/** The ids that still exist (the URL may carry a deleted tag), in the same order. */
export function existingIds(ids: readonly number[], known: readonly { id: number }[]): number[] {
  return ids.filter((id) => known.some((t) => t.id === id));
}

/** Whether the selection is enough to compare. */
export const canCompare = (ids: readonly number[]) => ids.length >= COMPARE_MIN && ids.length <= COMPARE_MAX;

// --- shaping the service result ---------------------------------------------------------------

/** reports.CompareSeries. */
export interface CompareSeriesData {
  tagId: number;
  name: string;
  hidden: boolean;
  amounts: number[];
  total: number;
  count: number;
}

/** reports.ComparePair. */
export interface ComparePairData {
  tagA: number;
  tagB: number;
  both: number;
  bothCount: number;
  nested: boolean;
}

/** reports.TagComparison. */
export interface TagComparisonData {
  months: string[];
  series: CompareSeriesData[];
  pairs: ComparePairData[];
  total: number;
  count: number;
}

export const compareSeriesKey = (id: number) => `tag:${id}`;

/** The tag id behind a chart series key. */
export function compareIdOfKey(key: string): number | null {
  return key.startsWith("tag:") ? Number(key.slice(4)) || null : null;
}

/**
 * The color of each compared tag, in selection order. A tag alone in its tree takes the tree's slot
 * color (the same as its chip); tags of one tree take tones of that color (the first keeps the slot
 * color). `info` says where a tag sits (root id and slot); an unknown tag is neutral.
 */
export function compareColors(ids: readonly number[], info: (id: number) => { rootId: number; slot: number } | null): string[] {
  const perTree = new Map<number, number>();
  for (const id of ids) {
    const root = info(id)?.rootId;
    if (root !== undefined) perTree.set(root, (perTree.get(root) ?? 0) + 1);
  }
  const seen = new Map<number, number>();
  return ids.map((id) => {
    const at = info(id);
    if (!at) return tagSlotColor(null);
    const n = seen.get(at.rootId) ?? 0;
    seen.set(at.rootId, n + 1);
    return tagToneColor(at.slot, n, perTree.get(at.rootId) ?? 1);
  });
}

export interface CompareLabels {
  hidden: (name: string) => string;
}

const nameOf = (s: { name: string; hidden: boolean }, labels: CompareLabels) => (s.hidden ? labels.hidden(s.name) : s.name);

/** The grouped chart: months across, one series (and color) per chosen tag. */
export function compareChart(
  data: TagComparisonData,
  labels: CompareLabels,
  info: (id: number) => { rootId: number; slot: number } | null,
): { categories: ChartCategory[]; series: ChartSeries[] } {
  const colors = compareColors(data.series.map((s) => s.tagId), info);
  const series: ChartSeries[] = data.series.map((s, i) => ({ key: compareSeriesKey(s.tagId), label: nameOf(s, labels), color: colors[i] }));
  const years = new Set(data.months.map((m) => m.slice(0, 4))).size > 1;
  const categories: ChartCategory[] = data.months.map((key, i) => ({
    key,
    label: monthLabel(key, years),
    values: Object.fromEntries(data.series.map((s) => [compareSeriesKey(s.tagId), s.amounts[i] ?? 0])),
  }));
  return { categories, series };
}

/** What a row of the "em comum" section shows: both tags' names, the shared figure, the nested flag. */
export interface PairRow {
  key: string;
  a: string;
  b: string;
  tagA: number;
  tagB: number;
  both: number;
  bothCount: number;
  nested: boolean;
  /** For a nested pair, the name of the tag that contains the other (the ancestor). */
  container?: string;
  contained?: string;
}

/**
 * The pairs worth showing: those that share something, plus every nested pair (one contains the
 * other even when a period has nothing in it). Biggest shared figure first, ties in selection order.
 * `ancestorOf(a, b)` says whether tag a is an ancestor of tag b.
 */
export function pairRows(data: TagComparisonData, labels: CompareLabels, ancestorOf: (a: number, b: number) => boolean): PairRow[] {
  const byId = new Map(data.series.map((s) => [s.tagId, s]));
  const rows: PairRow[] = [];
  data.pairs.forEach((p, i) => {
    if (p.bothCount === 0 && !p.nested) return;
    const a = byId.get(p.tagA);
    const b = byId.get(p.tagB);
    if (!a || !b) return;
    const row: PairRow = { key: `${p.tagA}-${p.tagB}`, a: nameOf(a, labels), b: nameOf(b, labels), tagA: p.tagA, tagB: p.tagB, both: p.both, bothCount: p.bothCount, nested: p.nested };
    if (p.nested) {
      const aContains = ancestorOf(p.tagA, p.tagB);
      row.container = aContains ? row.a : row.b;
      row.contained = aContains ? row.b : row.a;
    }
    rows.push(Object.assign(row, { order: i }));
  });
  return rows.sort((x, y) => y.both - x.both || (x as any).order - (y as any).order);
}

/** Whether the selection has any pair sharing splits (decides the plain "nothing in common" line). */
export const hasOverlap = (data: TagComparisonData) => data.pairs.some((p) => p.bothCount > 0);

/** Whether tag `anc` is an ancestor of tag `id` in the flat tag list. */
export function isAncestor(tags: readonly { id: number; parentId: number }[], anc: number, id: number): boolean {
  const byId = new Map(tags.map((t) => [t.id, t]));
  const seen = new Set<number>();
  for (let t = byId.get(id); t && t.parentId && !seen.has(t.id); t = byId.get(t.parentId)) {
    seen.add(t.id);
    if (t.parentId === anc) return true;
  }
  return false;
}

/** The ids of the tags a spending report shows, ready for a `comparar=` link: at most COMPARE_MAX. */
export function linkIds(ids: readonly number[]): number[] {
  return ids.slice(0, COMPARE_MAX);
}
