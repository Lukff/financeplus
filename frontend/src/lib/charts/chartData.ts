// Pure data helpers shared by the chart components: number formatting, the flat rows LayerChart
// plots, the table every chart exposes for people who cannot (or prefer not to) read the graphic,
// and keyboard navigation. Money is integer centavos everywhere; the charts plot whole reais.

import { formatBRL } from "$lib/format";

const MINUS = "−"; // U+2212, never a hyphen

const wholeReais = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 0 });
const percent = new Intl.NumberFormat("pt-BR", { style: "percent", maximumFractionDigits: 1 });

/** One colored series of a chart. `color` is a CSS variable from `chartColors`. */
export interface ChartSeries {
  key: string;
  label: string;
  color: string;
}

/** One category of the horizontal axis (a month, usually) with the value of each series, in centavos. */
export interface ChartCategory {
  key: string;
  label: string;
  values: Record<string, number>;
}

/** One ranked item of a BarList. `value` is in centavos. */
export interface BarListItem {
  key: string;
  label: string;
  value: number;
  /** A CSS variable from `chartColors`; defaults to the first categorical slot. */
  color?: string;
}

/** What a chart reports when the user picks something (click, Enter or Space). */
export interface ChartSelection {
  /** The category (column, point) or item that was picked. */
  key: string;
  /** The series, when the picked mark belongs to one. */
  seriesKey?: string;
}

/** The accessible table version of a chart's data. Cells are already formatted text. */
export interface ChartTable {
  /** Column headers; the first names the row labels. */
  columns: string[];
  rows: { key: string; label: string; cells: string[] }[];
}

/** One row of the shared tooltip: a series (or item) and its formatted amount. */
export interface TooltipRow {
  key: string;
  label: string;
  value: string;
  /** A CSS variable from chartColors. */
  color?: string;
}

/** What the shared tooltip shows: a title (the month) and one row per series. */
export interface TooltipContent {
  title: string;
  rows: TooltipRow[];
}

/**
 * The tooltip content of one category: its label and the amount of each series, plus the total
 * when asked and there is more than one series.
 */
export function categoryTooltip(
  category: ChartCategory,
  series: ChartSeries[],
  options: { totalLabel?: string; format?: (centavos: number) => string } = {},
): TooltipContent {
  const format = options.format ?? ((c: number) => formatBRL(c));
  const rows: TooltipRow[] = series.map((s) => ({
    key: s.key,
    label: s.label,
    value: format(category.values[s.key] ?? 0),
    color: s.color,
  }));
  if (options.totalLabel && series.length > 1) {
    rows.push({ key: "__total", label: options.totalLabel, value: format(sumValues(series.map((s) => category.values[s.key] ?? 0))) });
  }
  return { title: category.label, rows };
}

/** An axis tick in whole reais: 125000 centavos -> "1.250"; negatives use U+2212. */
export function formatAxisReais(centavos: number): string {
  const reais = Math.round(centavos / 100);
  if (reais === 0) return "0";
  return `${reais < 0 ? MINUS : ""}${wholeReais.format(Math.abs(reais))}`;
}

/** An axis tick given in reais (what LayerChart plots), same format as `formatAxisReais`. */
export function formatAxisReaisValue(reais: number): string {
  return formatAxisReais(reais * 100);
}

/** A share of a total as a percentage with at most one decimal: 0.1234 -> "12,3%". */
export function formatShare(value: number, total: number): string {
  if (!(total > 0) || !Number.isFinite(value)) return percent.format(0);
  return percent.format(Math.max(0, value) / total);
}

/** Sum of the positive and negative parts together, for totals in tables and tooltips. */
export function sumValues(values: number[]): number {
  return values.reduce((acc, v) => acc + v, 0);
}

/**
 * The flat rows LayerChart plots: `{ key, label, <seriesKey>: reais, ... }`. Values are converted to
 * reais so the axis picks round ticks in the unit people read; a missing value is 0.
 */
export function plotRows(categories: ChartCategory[], series: ChartSeries[]): Record<string, string | number>[] {
  return categories.map((c) => {
    const row: Record<string, string | number> = { key: c.key, label: c.label };
    for (const s of series) row[s.key] = (c.values[s.key] ?? 0) / 100;
    return row;
  });
}

/** Whether any category holds a nonzero value, used to decide on the empty state. */
export function hasData(categories: ChartCategory[], series: ChartSeries[]): boolean {
  return categories.some((c) => series.some((s) => (c.values[s.key] ?? 0) !== 0));
}

/** The table of a category chart (columns, lines): one row per category, one column per series. */
export function categoryTable(
  categories: ChartCategory[],
  series: ChartSeries[],
  categoryLabel: string,
  options: { totalLabel?: string; format?: (centavos: number) => string } = {},
): ChartTable {
  const format = options.format ?? ((c: number) => formatBRL(c));
  const withTotal = !!options.totalLabel && series.length > 1;
  return {
    columns: [categoryLabel, ...series.map((s) => s.label), ...(withTotal ? [options.totalLabel!] : [])],
    rows: categories.map((c) => {
      const values = series.map((s) => c.values[s.key] ?? 0);
      return {
        key: c.key,
        label: c.label,
        cells: [...values.map((v) => format(v)), ...(withTotal ? [format(sumValues(values))] : [])],
      };
    }),
  };
}

/** The table of a BarList: value and share of the total. */
export function barListTable(
  items: BarListItem[],
  columns: { label: string; value: string; share: string },
  total: number = sumValues(items.map((i) => i.value)),
  format: (centavos: number) => string = (c) => formatBRL(c),
): ChartTable {
  return {
    columns: [columns.label, columns.value, columns.share],
    rows: items.map((i) => ({ key: i.key, label: i.label, cells: [format(i.value), formatShare(i.value, total)] })),
  };
}

/**
 * The index a navigation key moves to inside a list of `length` items, or null when the key is not
 * a navigation key. Arrow keys step (and stop at the ends), Home and End jump. With nothing active
 * yet (`current` null) a forward key lands on the first item and a backward key on the last.
 */
export function nextIndex(key: string, current: number | null, length: number): number | null {
  if (length <= 0) return null;
  const last = length - 1;
  switch (key) {
    case "ArrowRight":
    case "ArrowDown":
      return current == null ? 0 : Math.min(last, current + 1);
    case "ArrowLeft":
    case "ArrowUp":
      return current == null ? last : Math.max(0, current - 1);
    case "Home":
      return 0;
    case "End":
      return last;
    default:
      return null;
  }
}
