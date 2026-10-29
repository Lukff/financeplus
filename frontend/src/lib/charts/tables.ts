// The accessible tables of the charts, with the PT-BR column headers. The mapping itself is in
// chartData.ts (pure, unit tested); this only binds the messages.

import { m } from "$lib/paraglide/messages";
import { barListTable, categoryTable, type BarListItem, type ChartCategory, type ChartSeries, type ChartTable } from "./chartData";

/** The table of a ColumnChart or LineChart: months down, series across, a total when stacked. */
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

/** The table of a BarList: item, value and share of the total. */
export function rankedTable(items: BarListItem[], options: { total?: number; format?: (centavos: number) => string } = {}): ChartTable {
  const ranked = [...items].sort((a, b) => b.value - a.value);
  return barListTable(
    ranked,
    { label: m.chart_column_item(), value: m.chart_column_value(), share: m.chart_column_share() },
    options.total,
    options.format,
  );
}
