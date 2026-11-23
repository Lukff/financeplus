<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { formatMonthShort } from "$lib/format";
  import BarList from "$lib/charts/BarList.svelte";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ColumnChart from "$lib/charts/ColumnChart.svelte";
  import LineChart from "$lib/charts/LineChart.svelte";
  import { divergingColor, sequentialStep, tagColor } from "$lib/charts/chartColors";
  import type { BarListItem, ChartCategory, ChartSeries } from "$lib/charts/chartData";
  import { columnsTable, rankedTable } from "$lib/charts/tables";

  const MONTHS = ["2026-05-01", "2026-06-01", "2026-07-01", "2026-08-01", "2026-09-01", "2026-10-01"];
  const monthKeys = MONTHS.map((d) => d.slice(0, 7));
  const monthLabels = MONTHS.map((d) => formatMonthShort(d).split("/")[0]);

  const incomeExpense: ChartSeries[] = [
    { key: "in", label: m.dev_series_income(), color: tagColor(3) },
    { key: "out", label: m.dev_series_expense(), color: tagColor(2) },
  ];
  const incomeValues = [520000, 520000, 548000, 520000, 611000, 520000];
  const expenseValues = [431000, 468000, 390000, 502000, 447000, 415000];
  const incomeExpenseData: ChartCategory[] = monthKeys.map((key, i) => ({
    key,
    label: monthLabels[i],
    values: { in: incomeValues[i], out: expenseValues[i] },
  }));

  const tagSeries: ChartSeries[] = [
    { key: "market", label: m.dev_tag_market(), color: tagColor(1) },
    { key: "transport", label: m.dev_tag_transport(), color: tagColor(2) },
    { key: "leisure", label: m.dev_tag_leisure(), color: tagColor(3) },
    { key: "health", label: m.dev_tag_health(), color: tagColor(4) },
  ];
  const tagValues: Record<string, number[]> = {
    market: [152000, 160000, 148000, 171000, 158000, 149000],
    transport: [62000, 58000, 71000, 64000, 60000, 66000],
    leisure: [88000, 120000, 64000, 140000, 96000, 82000],
    health: [20000, 35000, 12000, 44000, 28000, 19000],
  };
  const stackedData: ChartCategory[] = monthKeys.map((key, i) => ({
    key,
    label: monthLabels[i],
    values: Object.fromEntries(tagSeries.map((s) => [s.key, tagValues[s.key][i]])),
  }));

  const rankItems: BarListItem[] = tagSeries.map((s, i) => ({
    key: s.key,
    label: s.label,
    value: tagValues[s.key].reduce((a, b) => a + b, 0),
    color: tagColor(i + 1),
  }));

  const balanceSeries: ChartSeries[] = [{ key: "balance", label: m.dev_series_balance(), color: tagColor(1) }];
  const balanceValues = [310000, 355000, 402000, 188000, 120000, -45000];
  const balanceData: ChartCategory[] = monthKeys.map((key, i) => ({
    key,
    label: monthLabels[i],
    values: { balance: balanceValues[i] },
  }));

  const scales = [
    ...Array.from({ length: 7 }, (_, i) => sequentialStep(i + 1)),
    ...[-3, -2, -1, 0, 1, 2, 3].map((v) => divergingColor(v, 3)),
  ];

  let picked = $state("");
</script>

<div class="grid">
  <ChartCard title={m.dev_chart_bars_title()} period={m.dev_chart_period()} table={rankedTable(rankItems)}>
    <BarList items={rankItems} onselect={(s) => (picked = s.key)} ariaLabel={m.dev_chart_bars_title()} />
  </ChartCard>

  <ChartCard
    title={m.dev_chart_columns_title()}
    period={m.dev_chart_period()}
    table={columnsTable(incomeExpenseData, incomeExpense)}
    legend={incomeExpense}
    onselect={(key) => (picked = key)}
  >
    <ColumnChart
      categories={incomeExpenseData}
      series={incomeExpense}
      ariaLabel={m.dev_chart_columns_title()}
      onselect={(s) => (picked = s.key)}
    />
  </ChartCard>

  <ChartCard
    title={m.dev_chart_stacked_title()}
    period={m.dev_chart_period()}
    table={columnsTable(stackedData, tagSeries, { total: true })}
    legend={tagSeries}
    onselect={(key) => (picked = key)}
  >
    <ColumnChart
      categories={stackedData}
      series={tagSeries}
      layout="stacked"
      ariaLabel={m.dev_chart_stacked_title()}
      onselect={(s) => (picked = s.key)}
    />
  </ChartCard>

  <ChartCard
    title={m.dev_chart_line_title()}
    period={m.dev_chart_period()}
    table={columnsTable(balanceData, balanceSeries)}
    legend={balanceSeries}
    onselect={(key) => (picked = key)}
  >
    <LineChart
      categories={balanceData}
      series={balanceSeries}
      area
      threshold={{ value: -50000, label: m.dev_threshold_label() }}
      mark={{ key: monthKeys[5], label: m.dev_mark_label() }}
      ariaLabel={m.dev_chart_line_title()}
      onselect={(s) => (picked = s.key)}
    />
  </ChartCard>

  <ChartCard
    title={m.dev_chart_step_title()}
    period={m.dev_chart_period()}
    table={columnsTable(balanceData, balanceSeries)}
  >
    <LineChart
      categories={balanceData}
      series={balanceSeries}
      step
      ariaLabel={m.dev_chart_step_title()}
      onselect={(s) => (picked = s.key)}
    />
  </ChartCard>

  <ChartCard title={m.dev_chart_empty_title()} table={{ columns: [], rows: [] }} empty>
    <span></span>
  </ChartCard>

  <ChartCard title={m.dev_chart_loading_title()} table={{ columns: [], rows: [] }} loading>
    <span></span>
  </ChartCard>

  <div class="fp-card scales" aria-hidden="true">
    {#each scales as color, i (i)}
      <span class="chip" style:background={color}></span>
    {/each}
  </div>

  <p class="fp-muted picked" role="status">{picked ? m.dev_chart_picked({ name: picked }) : ""}</p>
</div>

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));
    gap: var(--space-4);
  }
  .scales {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    align-content: flex-start;
  }
  .chip {
    width: 28px;
    height: 28px;
    border-radius: var(--radius-xs);
  }
  .picked {
    grid-column: 1 / -1;
    margin: 0;
    min-height: 1.4em;
  }
</style>
