<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { ReportService } from "$bindings";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import LineChart from "$lib/charts/LineChart.svelte";
  import { tagColor } from "$lib/charts/chartColors";
  import type { ChartCategory, ChartSeries } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatMonthShort, formatMonthAbbrev } from "$lib/format";
  import { netWorthLink, netWorthWindow } from "$lib/homeDashboard";
  import { isEmptySeries, type NetWorthPoint } from "$lib/netWorth";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import HomeCard from "./HomeCard.svelte";

  const today = todayISO();
  const loader = new CardLoader<NetWorthPoint[]>();

  $effect(() => {
    void ledgerActivity.changes;
    loader.run(async () => ((await ReportService.NetWorth(netWorthWindow(today, 6)))?.points ?? []) as NetWorthPoint[]);
  });

  const series: ChartSeries[] = [{ key: "net", label: m.reports_networth_series_net(), color: tagColor(1) }];
  const points = $derived(loader.data ?? []);
  const label = (p: NetWorthPoint, withYear: boolean) =>
    p.date === today
      ? m.reports_networth_today()
      : withYear
        ? formatMonthShort(`${p.month}-01`)
        : formatMonthAbbrev(`${p.month}-01`);
  // The compact chart labels only the month so six labels fit; the table keeps the year.
  const toCategories = (withYear: boolean): ChartCategory[] =>
    points.map((p) => ({ key: p.month, label: label(p, withYear), values: { net: p.net } }));
  const categories = $derived(toCategories(false));
  const tableCategories = $derived(toCategories(true));
  const empty = $derived(isEmptySeries(points));
</script>

{#if loader.error}
  <HomeCard title={m.home_dash_card_networth()} testid="home-card-networth" error={loader.error} />
{:else}
  <ChartCard
    title={m.home_dash_card_networth()}
    testid="home-card-networth"
    period={m.home_dash_networth_period()}
    table={columnsTable(tableCategories, series)}
    loading={loader.loading}
    {empty}
    emptyTitle={m.reports_networth_empty_title()}
    emptyText={m.reports_networth_empty_text()}
  >
    <LineChart {categories} {series} area fill height={170} ariaLabel={m.home_dash_card_networth()} />
    {#snippet footer()}
      <a class="fp-btn fp-btn--soft" href={`#${netWorthLink(today)}`}>{m.home_dash_networth_link()}</a>
    {/snippet}
  </ChartCard>
{/if}
