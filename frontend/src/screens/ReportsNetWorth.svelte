<script lang="ts">
  // The "Patrimônio" tab of Relatórios (M5-S7): net worth month by month, with the variation under
  // the title, an assets/debts view and the same data as a table. Go owns the numbers; this only
  // draws them.
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Landmark from "@lucide/svelte/icons/landmark";
  import Minus from "@lucide/svelte/icons/minus";
  import { ReportService } from "$bindings";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ColumnChart from "$lib/charts/ColumnChart.svelte";
  import LineChart from "$lib/charts/LineChart.svelte";
  import { tagColor } from "$lib/charts/chartColors";
  import type { ChartCategory, ChartSeries } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatMonthShort } from "$lib/format";
  import {
    activeMonths,
    isEmptySeries,
    netWorthMonthsOptions,
    netWorthPath,
    netWorthServiceFilter,
    netWorthVariations,
    parseMonths,
    type NetWorthMonths,
    type NetWorthPoint,
    type Variation,
  } from "$lib/netWorth";
  import { m } from "$lib/paraglide/messages";
  import type { ReportFilterState } from "$lib/reportFilter";
  import { router } from "$lib/router.svelte";

  interface Props {
    filter: ReportFilterState;
    /** Today as YYYY-MM-DD: the point of the current month is labeled "Hoje". */
    today: string;
  }

  let { filter, today }: Props = $props();

  type View = "net" | "split";
  let view = $state<View>("net");

  const meses = $derived(parseMonths(router.path));
  const active = $derived(activeMonths(filter, meses));
  const serviceFilter = $derived(netWorthServiceFilter(filter, meses));

  let points = $state.raw<NetWorthPoint[]>([]);
  let loading = $state(true);
  let loadError = $state("");
  let request = 0;

  $effect(() => {
    const wanted = serviceFilter;
    const mine = ++request;
    loading = true;
    ReportService.NetWorth(wanted).then(
      (series) => {
        if (mine !== request) return;
        points = series?.points ?? [];
        loadError = "";
        loading = false;
      },
      (error) => {
        if (mine !== request) return;
        loadError = errorMessage(error);
        points = [];
        loading = false;
      },
    );
  });

  const optionLabel = (option: NetWorthMonths) =>
    option === 6 ? m.reports_networth_months_6() : option === 12 ? m.reports_networth_months_12() : option === 24 ? m.reports_networth_months_24() : m.reports_networth_months_all();

  function chooseMonths(option: NetWorthMonths) {
    router.replace(netWorthPath(filter, option));
  }

  const label = (p: NetWorthPoint) => (p.date === today ? m.reports_networth_today() : formatMonthShort(`${p.month}-01`));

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
    points.map((p) => ({ key: p.month, label: label(p), values: { net: p.net, assets: p.assets, liabilities: p.liabilities } })),
  );
  const empty = $derived(!loadError && isEmptySeries(points));
  const variations = $derived(netWorthVariations(points));
  const current = $derived(points.length ? points[points.length - 1] : null);
  const period = $derived(
    points.length > 1 ? m.reports_networth_period({ from: formatMonthShort(`${points[0].month}-01`), to: formatMonthShort(`${points[points.length - 1].month}-01`) }) : undefined,
  );
  const shownSeries = $derived(view === "net" ? netSeries : splitSeries);

  const directionText = (v: Variation) =>
    v.direction === "up" ? m.reports_networth_up({ amount: formatBRL(Math.abs(v.amount)) }) : v.direction === "down" ? m.reports_networth_down({ amount: formatBRL(Math.abs(v.amount)) }) : m.reports_networth_flat();
</script>

<div class="wrap" data-testid="networth">
  <div class="bar">
    <div class="fp-segment" role="group" aria-label={m.reports_networth_months_label()} data-testid="networth-months">
      {#each netWorthMonthsOptions as option (option)}
        <button type="button" aria-pressed={active === option} onclick={() => chooseMonths(option)}>{optionLabel(option)}</button>
      {/each}
    </div>
    <div class="fp-segment" role="group" aria-label={m.reports_networth_view_label()} data-testid="networth-view">
      <button type="button" aria-pressed={view === "net"} onclick={() => (view = "net")}>{m.reports_networth_view_net()}</button>
      <button type="button" aria-pressed={view === "split"} onclick={() => (view = "split")}>{m.reports_networth_view_split()}</button>
    </div>
  </div>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.reports_networth_load_failed()} {loadError}</p>
  {:else}
    {#if current && !loading && !empty}
      <div class="summary" data-testid="networth-summary">
        <h2 class="fp-card-title title">{m.reports_networth_title()}</h2>
        <div>
          <span class="fp-card-label">{m.reports_networth_now()}</span>
          <span class="fp-amount fp-amount--lg" data-testid="networth-current">{formatBRL(current.net)}</span>
        </div>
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
        <LineChart {categories} series={netSeries} area ariaLabel={m.reports_networth_card_net()} />
      {:else}
        <ColumnChart {categories} series={splitSeries} ariaLabel={m.reports_networth_card_split()} />
      {/if}
    </ChartCard>
    <p class="fp-muted note">{m.reports_networth_note()}</p>
  {/if}
</div>

{#snippet change(title: string, v: Variation, testid: string)}
  <div data-testid={testid}>
    <span class="fp-card-label">{title}</span>
    <span class={["fp-delta", v.direction === "up" && "fp-delta--up-good", v.direction === "down" && "fp-delta--bad"]}>
      {#if v.direction === "up"}<ArrowUp class="fp-ico fp-ico--sm" aria-hidden="true" />{:else if v.direction === "down"}<ArrowDown class="fp-ico fp-ico--sm" aria-hidden="true" />{:else}<Minus class="fp-ico fp-ico--sm" aria-hidden="true" />{/if}
      <span aria-hidden="true">{formatBRL(v.amount, { sign: true })}</span>
      <span class="fp-sr">{directionText(v)}</span>
    </span>
  </div>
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
    justify-content: space-between;
    gap: var(--space-3);
  }
  .summary {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-2) var(--space-6);
  }
  .title {
    flex-basis: 100%;
    margin: 0;
  }
  .summary > div {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    align-items: flex-start;
  }
  .note {
    margin: 0;
  }
</style>
