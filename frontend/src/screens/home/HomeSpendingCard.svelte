<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import { BudgetService, ReportService } from "$bindings";
  import type { BudgetProgress } from "$lib/budgets";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { tagSlotColor } from "$lib/charts/chartColors";
  import { formatMonthLong } from "$lib/format";
  import { spendingLink, spendingWindow } from "$lib/homeDashboard";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { homeSpendingTrees } from "$lib/homeSpendingTrees.svelte";
  import { barItems, type Labels, type TagBreakdownData } from "$lib/reportSpending";
  import { hiddenRoots, homeSpending, limitsByTag } from "$lib/spendLimits";
  import { attentionCounts, spendStatus } from "$lib/spendRow";
  import { findTag, treeInfoLookup } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import SpendRow from "$lib/components/SpendRow.svelte";
  import HomeCard from "./HomeCard.svelte";

  const today = todayISO();
  const month = today.slice(0, 7);
  const loader = new CardLoader<{ breakdown: TagBreakdownData; progress: BudgetProgress }>();

  $effect(() => {
    void ledgerActivity.changes;
    if (!tagState.loaded) tagState.refresh().catch(logFailure);
    homeSpendingTrees.load().catch(logFailure);
    loader.run(async () => {
      const [breakdown, progress] = await Promise.all([
        ReportService.SpendingByTag(spendingWindow(today), "expense", 0),
        BudgetService.Progress(month),
      ]);
      return { breakdown: breakdown as unknown as TagBreakdownData, progress: progress as unknown as BudgetProgress };
    });
  });

  const labels: Labels = {
    direct: (name) => m.reports_spending_direct({ name }),
    untagged: m.reports_spending_untagged(),
    others: m.reports_spending_others(),
    hidden: (name) => m.reports_spending_hidden({ name }),
  };

  const info = $derived(treeInfoLookup(tagState.tree));
  const bars = $derived(loader.data ? barItems(loader.data.breakdown, labels, undefined, info) : []);
  const limits = $derived(limitsByTag(loader.data?.progress.items ?? []));
  const rows = $derived(
    homeSpending(
      bars,
      limits,
      (id) => findTag(tagState.tree, id)?.name ?? "",
      (id) => tagSlotColor(info(id)?.slot),
      undefined,
      hiddenRoots(tagState.tree, homeSpendingTrees.hidden),
    ),
  );
  const largest = $derived(Math.max(0, ...rows.plain.map((r) => r.value)));
  const counts = $derived(attentionCounts(rows.limited.map((r) => ({ status: spendStatus(r.value, r.limit, 0) }))));
  const total = $derived(loader.data?.breakdown.total ?? 0);
  const empty = $derived(rows.limited.length === 0 && rows.plain.length === 0);
</script>

<HomeCard
  title={m.home_dash_card_spending()}
  testid="home-card-spending"
  loading={loader.loading}
  error={loader.error}
  linkHref={empty ? undefined : spendingLink(today)}
  linkLabel={m.home_dash_spending_link()}
>
  {#if empty}
    <EmptyState
      icon={ChartColumn}
      tone="neutral"
      title={m.home_dash_spending_empty_title()}
      text={m.home_dash_spending_empty_text()}
    />
  {:else}
    <span class="fp-card-label">{m.home_dash_spending_month({ month: formatMonthLong(`${month}-01`) })}</span>
    <p class="summary" data-testid="home-spending-summary">
      <Amount value={total} class="total" aria-label={m.home_dash_spending_total()} />
      {#if counts.over}<span class="over"
          >{counts.over === 1
            ? m.home_dash_spending_over_one()
            : m.home_dash_spending_over_many({ count: String(counts.over) })}</span
        >{/if}
      {#if counts.near}<span class="near"
          >{counts.over ? "· " : ""}{m.home_dash_spending_near({ count: String(counts.near) })}</span
        >{/if}
    </p>
    {#if rows.limited.length}
      <ul class="rows" aria-label={m.home_dash_spending_limited()}>
        {#each rows.limited as r (r.key)}
          <li>
            <SpendRow
              label={r.label}
              value={r.value}
              limit={r.limit}
              {largest}
              color={r.color}
              testid="home-spend-row"
            />
          </li>
        {/each}
      </ul>
    {/if}
    {#if rows.limited.length && rows.plain.length}<hr class="divider" />{/if}
    {#if rows.plain.length}
      <ul class="rows" aria-label={m.home_dash_spending_others()}>
        {#each rows.plain as r (r.key)}
          <li><SpendRow label={r.label} value={r.value} {largest} color={r.color} testid="home-spend-row" /></li>
        {/each}
      </ul>
    {/if}
  {/if}
</HomeCard>

<style>
  .summary {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px var(--space-2);
    margin: 0;
    font-size: 0.75rem;
    font-weight: 700;
  }
  .summary :global(.total) {
    font-size: 1.375rem;
    line-height: 1.75rem;
    font-weight: 800;
  }
  .over {
    color: var(--negative);
  }
  .near {
    color: var(--warning);
  }
  .rows {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .divider {
    width: 100%;
    margin: 0;
    border: 0;
    border-top: 1px solid var(--border-subtle, var(--surface-sunken));
  }
</style>
