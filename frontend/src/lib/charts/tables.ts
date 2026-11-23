import { m } from "$lib/paraglide/messages";
import {
  barListTable,
  categoryTable,
  type BarListItem,
  type ChartCategory,
  type ChartSeries,
  type ChartTable,
} from "./chartData";

export function columnsTable(
  categories: ChartCategory[],
  series: ChartSeries[],
  options: { total?: boolean; categoryLabel?: string; format?: (centavos: number) => string } = {},
): ChartTable {
  return categoryTable(categories, series, options.categoryLabel ?? m.chart_column_month(), {
    totalLabel: options.total ? m.chart_total() : undefined,
    format: options.format,
  });
}

export function rankedTable(
  items: BarListItem[],
  options: { total?: number; format?: (centavos: number) => string } = {},
): ChartTable {
  const ranked = [...items].sort((a, b) => b.value - a.value);
  return barListTable(
    ranked,
    { label: m.chart_column_item(), value: m.chart_column_value(), share: m.chart_column_share() },
    options.total,
    options.format,
  );
}
