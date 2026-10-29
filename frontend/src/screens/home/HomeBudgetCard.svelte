<script lang="ts">
  // "Orçamento" on the Home: how many budgets of this month are within, near or over their limit
  // (the same count as the Orçamentos screen), the three that used the most as bars, and a link.
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import OctagonAlert from "@lucide/svelte/icons/octagon-alert";
  import Target from "@lucide/svelte/icons/target";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { BudgetService } from "$bindings";
  import { barWidth, budgetsPath, type BudgetProgress } from "$lib/budgets";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatBRL, formatMonthLong } from "$lib/format";
  import { budgetCounts, mostUsed } from "$lib/homeDashboard";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { router } from "$lib/router.svelte";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import HomeCard from "./HomeCard.svelte";

  const month = todayISO().slice(0, 7);
  const loader = new CardLoader<BudgetProgress>();

  $effect(() => {
    void quickEntry.saved;
    loader.run(async () => (await BudgetService.Progress(month)) as BudgetProgress);
    tagState.refresh().catch(() => {});
  });

  const items = $derived(loader.data?.items ?? []);
  const counts = $derived(budgetCounts(items));
  const top = $derived(mostUsed(items, 3));
  const tagName = (id: number) => findTag(tagState.tree, id)?.name ?? "";
  const stateIcon = { within: CircleCheck, near: TriangleAlert, over: OctagonAlert } as const;
</script>

<HomeCard
  title={m.home_dash_card_budget()}
  testid="home-card-budget"
  loading={loader.loading}
  error={loader.error}
  linkHref={items.length ? budgetsPath(month) : undefined}
  linkLabel={m.home_dash_budget_link()}
>
  {#if items.length === 0}
    <EmptyState
      icon={Target}
      title={m.home_dash_budget_empty_title()}
      text={m.home_dash_budget_empty_text()}
      actions={[{ label: m.home_dash_budget_empty_action(), variant: "primary", onclick: () => router.go(budgetsPath(month)) }]}
    />
  {:else}
    <span class="fp-card-label">{formatMonthLong(`${month}-01`)}</span>
    <ul class="counts" aria-label={m.home_dash_budget_counts()}>
      <li class="fp-badge fp-badge--positive" data-testid="home-budget-within">
        <CircleCheck class="fp-ico" aria-hidden="true" />{m.home_dash_budget_within({ count: counts.within })}
      </li>
      <li class="fp-badge fp-badge--warning" data-testid="home-budget-near">
        <TriangleAlert class="fp-ico" aria-hidden="true" />{m.home_dash_budget_near({ count: counts.near })}
      </li>
      <li class={["fp-badge", counts.over > 0 && "fp-badge--negative"]} data-testid="home-budget-over">
        <OctagonAlert class="fp-ico" aria-hidden="true" />{counts.over === 0 ? m.home_dash_budget_over_none() : counts.over === 1 ? m.home_dash_budget_over_one() : m.home_dash_budget_over_many({ count: counts.over })}
      </li>
    </ul>
    <ul class="rows">
      {#each top as item (item.id)}
        {@const Icon = stateIcon[item.state]}
        <li data-testid="home-budget-row" data-state={item.state}>
          <span class="head">
            <span class="name">{tagName(item.tagId)}</span>
            <span class="fp-tnum figures">
              <Icon class="fp-ico fp-ico--sm" aria-hidden="true" />
              {m.home_dash_budget_row({ spent: formatBRL(item.realized), limit: formatBRL(item.planned), percent: item.percent })}
            </span>
          </span>
          <span
            class={["bar", `bar--${item.state}`]}
            role="progressbar"
            aria-label={m.budget_progress_bar_label({ tag: tagName(item.tagId), percent: item.percent })}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.min(100, item.percent)}
          >
            <span class="fill" style:width="{barWidth(item)}%"></span>
          </span>
        </li>
      {/each}
    </ul>
  {/if}
</HomeCard>

<style>
  .counts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .rows {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .rows li {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 2px var(--space-3);
  }
  .name {
    font-size: 13px;
    font-weight: 700;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .figures {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: var(--ink-muted);
  }
  .bar {
    display: block;
    height: 8px;
    border-radius: 999px;
    background: var(--surface-sunken);
    overflow: hidden;
  }
  .fill {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: var(--positive);
  }
  .bar--near .fill {
    background: var(--warning);
  }
  .bar--over .fill {
    background: var(--negative);
  }
</style>
