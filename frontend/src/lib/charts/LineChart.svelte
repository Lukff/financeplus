<script lang="ts">
  import { AreaChart, LineChart as LayerLineChart } from "layerchart";
  import { m } from "$lib/paraglide/messages";
  import { formatBRL } from "$lib/format";
  import ChartFrame from "./ChartFrame.svelte";
  import ChartTooltip from "./ChartTooltip.svelte";
  import { stepAfter } from "./stepCurve";
  import {
    categoryTooltip,
    formatAxisReaisValue,
    nextIndex,
    plotRows,
    type ChartCategory,
    type ChartSelection,
    type ChartSeries,
  } from "./chartData";

  interface Props {
    /** The points on the x axis (months, dates) with the value of each series, in centavos. */
    categories: ChartCategory[];
    series: ChartSeries[];
    area?: boolean;
    /** Hold each value until the next point instead of sloping between them. */
    step?: boolean;
    /** A horizontal reference line, in centavos, with its text label. */
    threshold?: { value: number; label: string };
    /** Marks one category on the first series with a dot and a short label (the chart's lowest point, say). */
    mark?: { key: string; label: string };
    onselect?: (selection: ChartSelection) => void;
    format?: (centavos: number) => string;
    ariaLabel: string;
    height?: number;
    /** `height` is the least: the chart takes the room left in its card. */
    fill?: boolean;
    /** The y axis always includes zero (default). False: it follows the data with some padding. */
    zeroBased?: boolean;
  }

  let {
    categories,
    series,
    area = false,
    step = false,
    threshold,
    mark,
    onselect,
    format = (c) => formatBRL(c),
    ariaLabel,
    height = 260,
    fill = false,
    zeroBased = true,
  }: Props = $props();

  const rows = $derived(plotRows(categories, series));
  const lcSeries = $derived(series.map((s) => ({ key: s.key, label: s.label, color: s.color })));
  const markRow = $derived(mark ? rows.find((r) => r.key === mark.key) : undefined);
  const annotations = $derived([
    ...(threshold
      ? [
          {
            type: "line" as const,
            y: threshold.value / 100,
            label: threshold.label,
            labelPlacement: "top-left" as const,
            props: { line: { class: "fp-threshold" }, label: { class: "fp-threshold-label" } },
          },
        ]
      : []),
    ...(mark && markRow && series[0]
      ? [
          {
            type: "point" as const,
            x: markRow.label,
            y: Number(markRow[series[0].key]),
            r: 5,
            label: mark.label,
            labelPlacement: "left" as const,
            props: { circle: { class: "fp-mark" }, label: { class: "fp-mark-label" } },
          },
        ]
      : []),
  ]);
  // Without a visible series the threshold would stretch the scale alone; keep it inside the domain.
  const yDomain = $derived.by(() => {
    const values = rows.flatMap((r) => series.map((s) => Number(r[s.key])));
    if (threshold) values.push(threshold.value / 100);
    if (!values.length) return undefined;
    if (!zeroBased) {
      // Automatic domain: the data's own range with padding, so a small change over a large total
      // is not flattened against zero.
      const min = Math.min(...values);
      const max = Math.max(...values);
      const pad = max > min ? (max - min) * 0.15 : Math.max(Math.abs(max) * 0.1, 10);
      return [min - pad, max + pad] as [number, number];
    }
    const low = Math.min(0, ...values);
    const high = Math.max(0, ...values);
    // Room below the lowest point, so the x labels do not sit on a threshold or a negative value.
    return [low < 0 ? low - (high - low) * 0.12 : low, high] as [number, number];
  });
  const common = $derived({
    data: rows,
    x: "label",
    series: lcSeries,
    yDomain,
    yNice: true,
    padding: { left: 44, bottom: 28, top: 12, right: 12 },
    legend: false,
    annotations,
    props: {
      yAxis: { format: formatAxisReaisValue, ticks: 4 },
      // One label per data point (cash flow has dozens) would print on top of each other: keep the
      // first and last and drop the ones that would overlap.
      xAxis: { tickOcclusion: { padding: 16, priority: "start-end" as const } },
      spline: step ? { curve: stepAfter } : undefined,
      // With a data-driven domain the area must stop at the bottom of the domain, not at zero: zero
      // lies outside the plot and the fill would spill below the chart (seen in the real window).
      area: {
        ...(step ? { curve: stepAfter } : {}),
        ...(!zeroBased && yDomain ? { y0: () => yDomain[0] } : {}),
      },
    },
  });

  let context: any = $state();
  let active: number | null = $state(null);

  function describe(datum: any) {
    const category = categories.find((c) => c.key === datum?.key);
    return category ? categoryTooltip(category, series, { format }) : null;
  }

  const readout = $derived.by(() => {
    const category = active == null ? undefined : categories[active];
    if (!category) return "";
    const content = categoryTooltip(category, series, { format });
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

  function pointClick(_e: MouseEvent, detail: any) {
    const key = detail?.data?.data?.key ?? detail?.data?.key;
    if (key != null) onselect?.({ key: String(key), seriesKey: detail?.series?.key });
  }
</script>

<ChartFrame {ariaLabel} {height} {fill} hint={m.chart_keyboard_hint()} {readout} {onkeydown} onblur={() => show(null)}>
  {#if area}
    <AreaChart bind:context {...common} onPointClick={pointClick}>
      {#snippet tooltip({ context: tooltipContext })}
        <ChartTooltip context={tooltipContext} {describe} />
      {/snippet}
    </AreaChart>
  {:else}
    <LayerLineChart bind:context {...common} onPointClick={pointClick}>
      {#snippet tooltip({ context: tooltipContext })}
        <ChartTooltip context={tooltipContext} {describe} />
      {/snippet}
    </LayerLineChart>
  {/if}
</ChartFrame>
