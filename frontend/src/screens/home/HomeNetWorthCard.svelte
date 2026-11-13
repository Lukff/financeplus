<script lang="ts">
  // "Patrimônio" on the Home: the last 6 months of net worth as a compact line, with the same data
  // as a table (ChartCard) and a link to Relatórios > Patrimônio.
  import { ReportService } from "$bindings";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import LineChart from "$lib/charts/LineChart.svelte";
  import { tagColor } from "$lib/charts/chartColors";
  import type { ChartCategory, ChartSeries } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatMonthShort } from "$lib/format";
  import { netWorthLink, netWorthWindow } from "$lib/homeDashboard";
  import { isEmptySeries, type NetWorthPoint } from "$lib/netWorth";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import HomeCard from "./HomeCard.svelte";

  const today = todayISO();
  const loader = new CardLoader<NetWorthPoint[]>();

  $effect(() => {
    void quickEntry.saved;
    loader.run(async () => ((await ReportService.NetWorth(netWorthWindow(today, 6)))?.points ?? []) as NetWorthPoint[]);
  });

  const series: ChartSeries[] = [{ key: "net", label: m.reports_networth_series_net(), color: tagColor(1) }];
  const points = $derived(loader.data ?? []);
  const label = (p: NetWorthPoint, withYear: boolean) =>
    p.date === today ? m.reports_networth_today() : withYear ? formatMonthShort(`${p.month}-01`) : formatMonthShort(`${p.month}-01`).split("/")[0];
  // The compact chart labels only the month so six labels fit; the table keeps the year.
  const toCategories = (withYear: boolean): ChartCategory[] => points.map((p) => ({ key: p.month, label: label(p, withYear), values: { net: p.net } }));
  const categories = $derived(toCategories(false));
  const tableCategories = $derived(toCategories(true));
  const empty = $derived(isEmptySeries(points));
</script>

{#if loader.error}
  <HomeCard title={m.home_dash_card_networth()} testid="home-card-networth" error={loader.error} />
{:else}
  <div class="wrap" data-testid="home-card-networth">
    <ChartCard
      title={m.home_dash_card_networth()}
      period={m.home_dash_networth_period()}
      table={columnsTable(tableCategories, series)}
      loading={loader.loading}
      {empty}
      emptyTitle={m.reports_networth_empty_title()}
      emptyText={m.reports_networth_empty_text()}
    >
      <LineChart {categories} {series} area height={170} ariaLabel={m.home_dash_card_networth()} />
      <a class="fp-btn fp-btn--soft link" href={`#${netWorthLink(today)}`}>{m.home_dash_networth_link()}</a>
    </ChartCard>
  </div>
{/if}

<style>
  /* Same height as the other dashboard cards (HomeCard), with the link at the bottom. */
  .wrap {
    display: flex;
    flex-direction: column;
    min-width: 0;
    height: var(--home-card-height, 420px);
  }
  .wrap > :global(section) {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
  .link {
    margin-top: auto;
    align-self: flex-start;
    display: inline-flex;
    text-decoration: none;
  }
</style>
