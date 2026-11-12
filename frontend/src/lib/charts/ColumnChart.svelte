<script lang="ts">
  // Months (or any categories) on x, amounts on y; several series grouped side by side or stacked.
  import { BarChart } from "layerchart";
  import { m } from "$lib/paraglide/messages";
  import { formatBRL } from "$lib/format";
  import ChartFrame from "./ChartFrame.svelte";
  import ChartTooltip from "./ChartTooltip.svelte";
  import { categoryTooltip, formatAxisReaisValue, nextIndex, plotRows, type ChartCategory, type ChartSelection, type ChartSeries } from "./chartData";

  interface Props {
    categories: ChartCategory[];
    series: ChartSeries[];
    layout?: "grouped" | "stacked";
    /** Called when a column is clicked (with its series) or the focused category gets Enter or Space. */
    onselect?: (selection: ChartSelection) => void;
    /** Amount formatter for the tooltip, centavos in. */
    format?: (centavos: number) => string;
    /** Names the chart for assistive technology. */
    ariaLabel: string;
    height?: number;
  }

  let { categories, series, layout = "grouped", onselect, format = (c) => formatBRL(c), ariaLabel, height = 260 }: Props = $props();

  const rows = $derived(plotRows(categories, series));
  const stacked = $derived(layout === "stacked");

  let context: any = $state();
  let active: number | null = $state(null);

  function describe(datum: any) {
    const category = categories.find((c) => c.key === datum?.key);
    return category ? categoryTooltip(category, series, { format, totalLabel: stacked ? m.chart_total() : undefined }) : null;
  }

  const readout = $derived.by(() => {
    const category = active == null ? undefined : categories[active];
    if (!category) return "";
    const content = categoryTooltip(category, series, { format, totalLabel: stacked ? m.chart_total() : undefined });
    return `${content.title}: ${content.rows.map((r) => `${r.label} ${r.value}`).join(", ")}`;
  });

  function show(index: number | null) {
    active = index;
    if (index == null) context?.tooltip.hide();
    else context?.tooltip.show({ data: rows[index] });
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "Escape") return show(null);
    if ((event.key === "Enter" || event.key === " ") && active != null && onselect) {
      event.preventDefault();
      return onselect({ key: categories[active].key });
    }
    const target = nextIndex(event.key, active, categories.length);
    if (target == null) return;
    event.preventDefault();
    show(target);
  }
</script>

<ChartFrame {ariaLabel} {height} hint={m.chart_keyboard_hint()} {readout} {onkeydown} onblur={() => show(null)}>
  <BarChart
    bind:context
    data={rows}
    x="label"
    series={series.map((s) => ({ key: s.key, label: s.label, color: s.color }))}
    seriesLayout={stacked ? "stack" : "group"}
    bandPadding={0.35}
    groupPadding={0.08}
    padding={{ left: 44, bottom: 24, top: 8, right: 8 }}
    legend={false}
    grid={{ x: false }}
    props={{
      yAxis: { format: formatAxisReaisValue, ticks: 4 },
      // With 12 or 24 months the labels ("dez/2025") are wider than their column and print on top of
      // each other: keep the first and last and drop the ones that would overlap.
      xAxis: { tickOcclusion: { padding: 16, priority: "start-end" } },
      bars: { radius: 4 },
    }}
    onBarClick={(_e: MouseEvent, detail: any) => onselect?.({ key: String(detail.data.key), seriesKey: detail.series?.key })}
  >
    {#snippet tooltip({ context: tooltipContext })}
      <ChartTooltip context={tooltipContext} {describe} />
    {/snippet}
  </BarChart>
</ChartFrame>
