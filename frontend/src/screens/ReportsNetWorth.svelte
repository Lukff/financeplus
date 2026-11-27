<script lang="ts">
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Minus from "@lucide/svelte/icons/minus";
  import { ReportService } from "$bindings";
  import CardHeader from "$lib/components/CardHeader.svelte";
  import Metric from "$lib/components/Metric.svelte";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ColumnChart from "$lib/charts/ColumnChart.svelte";
  import LineChart from "$lib/charts/LineChart.svelte";
  import { tagColor } from "$lib/charts/chartColors";
  import type { ChartCategory, ChartSeries } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatMonthShort } from "$lib/format";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import {
    currentValueLabel,
    isEmptySeries,
    netWorthServiceFilter,
    netWorthVariations,
    type NetWorthPoint,
    type Variation,
  } from "$lib/netWorth";
  import { m } from "$lib/paraglide/messages";
  import type { ReportFilterState } from "$lib/reportFilter";

  interface Props {
    filter: ReportFilterState;
    /** Today as YYYY-MM-DD: the point of the current month is labeled "Hoje". */
    today: string;
  }

  let { filter, today }: Props = $props();

  type View = "net" | "split";
  let view = $state<View>("net");

  const serviceFilter = $derived(netWorthServiceFilter(filter));

  let points = $state.raw<NetWorthPoint[]>([]);
  let missingRates = $state.raw<string[]>([]);
  let loading = $state(true);
  let loadError = $state("");
  let request = 0;

  $effect(() => {
    void ledgerActivity.changes;
    const wanted = serviceFilter;
    const mine = ++request;
    loading = true;
    ReportService.NetWorth(wanted).then(
      (series) => {
        if (mine !== request) return;
        points = series?.points ?? [];
        missingRates = series?.missingRateCurrencies ?? [];
        loadError = "";
        loading = false;
      },
      (error) => {
        if (mine !== request) return;
        loadError = errorMessage(error);
        points = [];
        missingRates = [];
        loading = false;
      },
    );
  });

  const label = (p: NetWorthPoint) =>
    p.date === today ? m.reports_networth_today() : formatMonthShort(`${p.month}-01`);

  const netSeries: ChartSeries[] = [{ key: "net", label: m.reports_networth_series_net(), color: tagColor(1) }];
  const splitSeries: ChartSeries[] = [
    { key: "assets", label: m.reports_networth_series_assets(), color: tagColor(3) },
    { key: "liabilities", label: m.reports_networth_series_liabilities(), color: tagColor(2) },
  ];
  const tableSeries: ChartSeries[] = [
    { key: "assets", label: m.reports_networth_series_assets(), color: tagColor(3) },
    { key: "liabilities", label: m.reports_networth_series_liabilities(), color: tagColor(2) },
    { key: "net", label: m.reports_networth_series_net(), color: tagColor(1) },
  ];

  const categories = $derived<ChartCategory[]>(
    points.map((p) => ({
      key: p.month,
      label: label(p),
      values: { net: p.net, assets: p.assets, liabilities: p.liabilities },
    })),
  );
  const empty = $derived(!loadError && isEmptySeries(points));
  const variations = $derived(netWorthVariations(points));
  const current = $derived(points.length ? points[points.length - 1] : null);
  const period = $derived(
    points.length > 1
      ? m.reports_networth_period({
          from: formatMonthShort(`${points[0].month}-01`),
          to: formatMonthShort(`${points[points.length - 1].month}-01`),
        })
      : undefined,
  );
  const shownSeries = $derived(view === "net" ? netSeries : splitSeries);

  const directionText = (v: Variation) =>
    v.direction === "up"
      ? m.reports_networth_up({ amount: formatBRL(Math.abs(v.amount)) })
      : v.direction === "down"
        ? m.reports_networth_down({ amount: formatBRL(Math.abs(v.amount)) })
        : m.reports_networth_flat();
</script>

<div class="wrap" data-testid="networth">
  <div class="bar">
    <div class="fp-segment" role="group" aria-label={m.reports_networth_view_label()} data-testid="networth-view">
      <button type="button" aria-pressed={view === "net"} onclick={() => (view = "net")}
        >{m.reports_networth_view_net()}</button
      >
      <button type="button" aria-pressed={view === "split"} onclick={() => (view = "split")}
        >{m.reports_networth_view_split()}</button
      >
    </div>
  </div>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.reports_networth_load_failed()} {loadError}</p>
  {:else}
    {#if current && !loading && !empty}
      <div class="summary" data-testid="networth-summary">
        <CardHeader style="flex-basis: 100%" title={m.reports_networth_title()} />
        <Metric
          label={currentValueLabel(current.date, today)}
          value={current.net}
          size="lg"
          valueTestid="networth-current"
          labelTestid="networth-current-label"
        />
        {#if variations.month && variations.period}
          {@render change(m.reports_networth_vs_previous(), variations.month, "networth-vs-previous")}
          {@render change(m.reports_networth_vs_start(), variations.period, "networth-vs-start")}
        {/if}
      </div>
    {/if}

    <ChartCard
      title={view === "net" ? m.reports_networth_card_net() : m.reports_networth_card_split()}
      {period}
      table={columnsTable(categories, tableSeries)}
      legend={shownSeries}
      {loading}
      {empty}
      emptyTitle={m.reports_networth_empty_title()}
      emptyText={m.reports_networth_empty_text()}
    >
      {#if view === "net"}
        <LineChart {categories} series={netSeries} area zeroBased={false} ariaLabel={m.reports_networth_card_net()} />
      {:else}
        <ColumnChart {categories} series={splitSeries} ariaLabel={m.reports_networth_card_split()} />
      {/if}
    </ChartCard>
    <p class="fp-muted note">{m.reports_networth_note()}</p>
    {#if missingRates.length}
      <p class="fp-hint">{m.reports_missing_rate_note({ currencies: missingRates.join(", ") })}</p>
    {/if}
  {/if}
</div>

{#snippet change(title: string, v: Variation, testid: string)}
  <Metric label={title} data-testid={testid}>
    <span class={["fp-delta", v.direction === "up" && "fp-delta--up-good", v.direction === "down" && "fp-delta--bad"]}>
      {#if v.direction === "up"}<ArrowUp
          class="fp-ico fp-ico--sm"
          aria-hidden="true"
        />{:else if v.direction === "down"}<ArrowDown class="fp-ico fp-ico--sm" aria-hidden="true" />{:else}<Minus
          class="fp-ico fp-ico--sm"
          aria-hidden="true"
        />{/if}
      <span aria-hidden="true">{formatBRL(v.amount, { sign: true })}</span>
      <span class="fp-sr">{directionText(v)}</span>
    </span>
  </Metric>
{/snippet}

<style>
  .wrap {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    width: 100%;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--space-3);
  }
  .summary {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-2) var(--space-6);
  }
  .note {
    margin: 0;
  }
</style>
