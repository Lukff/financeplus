// Money is integer centavos everywhere; the charts plot whole reais.

import { formatBRL } from "$lib/format";
import { parseLocale, type AppLocale } from "$lib/locale";
import { getLocale } from "$lib/paraglide/runtime";

const MINUS = "−"; // U+2212, never a hyphen

const wholeReais = {
  "pt-BR": new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 0 }),
  en: new Intl.NumberFormat("en", { maximumFractionDigits: 0 }),
} satisfies Record<AppLocale, Intl.NumberFormat>;

const percent = {
  "pt-BR": new Intl.NumberFormat("pt-BR", { style: "percent", maximumFractionDigits: 1 }),
  en: new Intl.NumberFormat("en", { style: "percent", maximumFractionDigits: 1 }),
} satisfies Record<AppLocale, Intl.NumberFormat>;

const activeLocale = (): AppLocale => parseLocale(getLocale());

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

export interface ChartTable {
  /** Column headers; the first names the row labels. */
  columns: string[];
  rows: { key: string; label: string; cells: string[] }[];
}

export interface TooltipRow {
  key: string;
  label: string;
  value: string;
  /** A CSS variable from chartColors. */
  color?: string;
}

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
    rows.push({
      key: "__total",
      label: options.totalLabel,
      value: format(sumValues(series.map((s) => category.values[s.key] ?? 0))),
    });
  }
  return { title: category.label, rows };
}

/** An axis tick in whole reais: 125000 centavos -> "1.250" (pt-BR) or "1,250" (en); negatives use U+2212. */
export function formatAxisReais(centavos: number): string {
  const reais = Math.round(centavos / 100);
  if (reais === 0) return "0";
  return `${reais < 0 ? MINUS : ""}${wholeReais[activeLocale()].format(Math.abs(reais))}`;
}

/** An axis tick given in reais (what LayerChart plots), same format as `formatAxisReais`. */
export function formatAxisReaisValue(reais: number): string {
  return formatAxisReais(reais * 100);
}

/** A share of a total as a percentage with at most one decimal: 0.1234 -> "12,3%" (pt-BR) or "12.3%" (en). */
export function formatShare(value: number, total: number): string {
  const fmt = percent[activeLocale()];
  if (!(total > 0) || !Number.isFinite(value)) return fmt.format(0);
  return fmt.format(Math.max(0, value) / total);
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

export function hasData(categories: ChartCategory[], series: ChartSeries[]): boolean {
  return categories.some((c) => series.some((s) => (c.values[s.key] ?? 0) !== 0));
}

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
