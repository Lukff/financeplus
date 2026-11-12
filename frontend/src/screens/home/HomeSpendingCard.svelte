<script lang="ts">
  // "Gastos do mês" on the Home: the groups (top-level tags) that weigh the most this month, as
  // ranked bars, with a link to Relatórios > Gastos.
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import { ReportService } from "$bindings";
  import BarList from "$lib/charts/BarList.svelte";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatMonthLong } from "$lib/format";
  import { spendingLink, spendingWindow } from "$lib/homeDashboard";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { tagState } from "$lib/tags.svelte";
  import { treeInfoLookup } from "$lib/tags";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { barItems, treesShown, type Labels, type TagBreakdownData } from "$lib/reportSpending";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import HomeCard from "./HomeCard.svelte";

  const today = todayISO();
  const TOP = 5;
  const loader = new CardLoader<TagBreakdownData>();

  $effect(() => {
    void quickEntry.saved;
    if (!tagState.loaded) tagState.refresh().catch(() => {});
    loader.run(async () => (await ReportService.SpendingByTag(spendingWindow(today), "expense", 0)) as unknown as TagBreakdownData);
  });

  const labels: Labels = {
    direct: (name) => m.reports_spending_direct({ name }),
    untagged: m.reports_spending_untagged(),
    others: m.reports_spending_others(),
    hidden: (name) => m.reports_spending_hidden({ name }),
  };

  const info = $derived(treeInfoLookup(tagState.tree));
  const items = $derived(loader.data ? [...barItems(loader.data, labels, undefined, info)].sort((a, b) => b.value - a.value).slice(0, TOP) : []);
  const showOverlap = $derived(!!loader.data && treesShown(loader.data) > 1);
</script>

<HomeCard
  title={m.home_dash_card_spending()}
  testid="home-card-spending"
  loading={loader.loading}
  error={loader.error}
  linkHref={items.length ? spendingLink(today) : undefined}
  linkLabel={m.home_dash_spending_link()}
>
  {#if items.length === 0}
    <EmptyState icon={ChartColumn} tone="neutral" title={m.home_dash_spending_empty_title()} text={m.home_dash_spending_empty_text()} />
  {:else}
    <span class="fp-card-label">{formatMonthLong(`${today.slice(0, 7)}-01`)}</span>
    <BarList {items} total={loader.data?.total} ariaLabel={m.home_dash_card_spending()} />
    {#if showOverlap}<p class="fp-muted note">{m.reports_spending_overlap()}</p>{/if}
  {/if}
</HomeCard>

<style>
  .note {
    margin: 0;
    font-size: 12px;
  }
</style>
