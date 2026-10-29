<script lang="ts">
  // Planned vs. realized of one budget over the last 6, 12 or 24 months (M5-S4): a column chart
  // with the same data as a table, from BudgetService.History. Months without a budget of that tag
  // and accounts show planned zero.
  import { BudgetService } from "$bindings";
  import { DEFAULT_HISTORY, HISTORY_OPTIONS, type BudgetHistory } from "$lib/budgets";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ColumnChart from "$lib/charts/ColumnChart.svelte";
  import { NEUTRAL_COLOR, tagColor } from "$lib/charts/chartColors";
  import type { ChartCategory, ChartSeries } from "$lib/charts/chartData";
  import { columnsTable } from "$lib/charts/tables";
  import Dialog from "$lib/components/Dialog.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatMonthShort } from "$lib/format";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    open: boolean;
    /** The budget whose history is shown, and the name of its tag for the title. */
    budgetId: number | null;
    tagName: string;
  }

  let { open = $bindable(), budgetId, tagName }: Props = $props();

  const uid = $props.id();
  let months = $state<number>(DEFAULT_HISTORY);
  let history = $state.raw<BudgetHistory | null>(null);
  let loading = $state(false);
  let failure = $state("");

  $effect(() => {
    if (!open || budgetId === null) return;
    const id = budgetId;
    const length = months;
    loading = true;
    failure = "";
    BudgetService.History(id, length)
      .then((h) => {
        if (id === budgetId && length === months) history = h as BudgetHistory;
      })
      .catch((error) => (failure = errorMessage(error) || m.budget_progress_history_error()))
      .finally(() => (loading = false));
  });
  // A fresh open starts again at the default length.
  $effect(() => {
    if (open) months = DEFAULT_HISTORY;
    else history = null;
  });

  const series: ChartSeries[] = $derived([
    { key: "planned", label: m.budget_progress_history_planned(), color: NEUTRAL_COLOR },
    { key: "realized", label: m.budget_progress_history_realized(), color: tagColor(1) },
  ]);
  const categories = $derived<ChartCategory[]>(
    (history?.points ?? []).map((p) => ({
      key: p.month,
      label: formatMonthShort(`${p.month}-01`),
      values: { planned: p.planned, realized: p.realized },
    })),
  );
  const empty = $derived(!!history && history.points.every((p) => !p.budgeted && p.realized === 0));
</script>

<Dialog bind:open wide title={m.budget_progress_history_title({ tag: tagName })}>
  <div class="body" data-testid="budget-history">
    <div class="length">
      <label class="fp-label" for="history-months-{uid}">{m.budget_progress_history_length()}</label>
      <select id="history-months-{uid}" class="fp-input fp-control--sm" value={String(months)} onchange={(e) => (months = Number(e.currentTarget.value))}>
        {#each HISTORY_OPTIONS as option (option)}
          <option value={String(option)} selected={option === months}>{m.budget_progress_history_option({ n: option })}</option>
        {/each}
      </select>
    </div>

    {#if failure}
      <p class="fp-hint fp-hint--error" role="alert">{failure}</p>
    {:else}
      <ChartCard
        title={m.budget_progress_history_chart()}
        period={m.budget_progress_history_option({ n: months })}
        table={columnsTable(categories, series)}
        legend={series}
        {loading}
        {empty}
        emptyTitle={m.budget_progress_history_empty_title()}
        emptyText={m.budget_progress_history_empty_text()}
      >
        <ColumnChart {categories} {series} ariaLabel={m.budget_progress_history_chart()} />
      </ChartCard>
      <p class="fp-muted note">{m.budget_progress_history_note()}</p>
    {/if}
  </div>
</Dialog>

<style>
  .body {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .length {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .length select {
    width: auto;
  }
  .note {
    margin: 0;
    font-size: 12px;
  }
</style>
