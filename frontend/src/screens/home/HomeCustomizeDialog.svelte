<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import { tick } from "svelte";
  import { BudgetService, HomeService } from "$bindings";
  import type { BudgetProgress } from "$lib/budgets";
  import { errorMessage } from "$lib/errors";
  import {
    HOME_CARDS,
    canMoveRow,
    defaultLayout,
    layoutFromRows,
    moveRow,
    rowsFromLayout,
    toggleRow,
    type CustomizeRow,
    type HomeCardId,
  } from "$lib/homeDashboard";
  import { homeSpendingTrees } from "$lib/homeSpendingTrees.svelte";
  import { m } from "$lib/paraglide/messages";
  import { todayISO } from "$lib/opening";
  import { hiddenRoots, limitsByTag, treesWithoutBudget } from "$lib/spendLimits";
  import { tagState } from "$lib/tags.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import Switch from "$lib/components/Switch.svelte";

  interface Props {
    open: boolean;
    layout: readonly string[];
    onsaved?: (layout: string[]) => void;
  }

  let { open = $bindable(), layout, onsaved }: Props = $props();

  let rows = $state<CustomizeRow[]>([]);
  let error = $state("");
  let list: HTMLUListElement | undefined = $state();

  let hidden = $state<number[]>([]);
  let budgeted = $state.raw<ReadonlyMap<number, unknown>>(new Map());

  $effect(() => {
    if (!open) return;
    rows = rowsFromLayout(layout);
    error = "";
    hidden = [...hiddenRoots(tagState.tree, homeSpendingTrees.hidden)];
    if (!tagState.loaded) tagState.refresh().catch(logFailure);
    BudgetService.Progress(todayISO().slice(0, 7)).then(
      (progress) => (budgeted = limitsByTag((progress as unknown as BudgetProgress).items ?? [])),
      () => (budgeted = new Map()),
    );
  });

  const trees = $derived(treesWithoutBudget(tagState.tree, budgeted as ReadonlyMap<number, never>));
  const setShown = (id: number, shown: boolean) => (hidden = shown ? hidden.filter((h) => h !== id) : [...hidden, id]);

  const titles: Record<HomeCardId, () => string> = {
    spending: m.home_dash_card_spending,
    networth: m.home_dash_card_networth,
    upcoming: m.home_dash_card_upcoming,
    cashflow: m.home_dash_card_cashflow,
  };
  const title = (id: HomeCardId) => titles[id]();
  const isDefault = $derived(rows.every((r, i) => r.visible && r.id === HOME_CARDS[i]));
  const none = $derived(layoutFromRows(rows).length === 0);

  async function move(id: HomeCardId, delta: -1 | 1) {
    rows = moveRow(rows, id, delta);
    await tick();
    // The moved row keeps the focus on the same direction button, or on the other one at an end.
    const mine = list?.querySelector<HTMLElement>(`[data-card="${id}"]`);
    const wanted = mine?.querySelector<HTMLButtonElement>(`[data-move="${delta < 0 ? "up" : "down"}"]`);
    (wanted && !wanted.disabled ? wanted : mine?.querySelector<HTMLButtonElement>("button:not(:disabled)"))?.focus();
  }

  async function save() {
    error = "";
    try {
      const saved = await HomeService.SetLayout(layoutFromRows(rows));
      // Hidden ids of trees that now have a budget stay stored: they apply again if the budget goes away.
      await homeSpendingTrees.save([
        ...new Set([...homeSpendingTrees.hidden.filter((id) => !trees.some((t) => t.id === id)), ...hidden]),
      ]);
      onsaved?.(saved ?? []);
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.home_dash_customize_title()}
  description={m.home_dash_customize_text()}
  confirmLabel={m.home_dash_save()}
  onconfirm={save}
>
  <ul class="rows" bind:this={list} aria-label={m.home_dash_customize_list()}>
    {#each rows as row (row.id)}
      <li data-card={row.id} class={["row", !row.visible && "off"]}>
        <label class="fp-check">
          <input
            type="checkbox"
            checked={row.visible}
            onchange={() => (rows = toggleRow(rows, row.id))}
            aria-label={m.home_dash_show({ name: title(row.id) })}
          />
          <span>{title(row.id)}</span>
        </label>
        <span class="moves">
          <IconButton
            icon={ArrowUp}
            size="sm"
            label={m.home_dash_move_up({ name: title(row.id) })}
            data-move="up"
            disabled={!canMoveRow(rows, row.id, -1)}
            onclick={() => move(row.id, -1)}
          />
          <IconButton
            icon={ArrowDown}
            size="sm"
            label={m.home_dash_move_down({ name: title(row.id) })}
            data-move="down"
            disabled={!canMoveRow(rows, row.id, 1)}
            onclick={() => move(row.id, 1)}
          />
        </span>
      </li>
    {/each}
  </ul>
  {#if trees.length}
    <section aria-labelledby="home-trees-title">
      <p id="home-trees-title" class="fp-card-label">{m.home_dash_trees_title()}</p>
      <p class="fp-muted">{m.home_dash_trees_text()}</p>
      <ul class="rows" aria-label={m.home_dash_trees_list()}>
        {#each trees as tree (tree.id)}
          <li class="row">
            <Switch
              label={m.home_dash_trees_show({ name: tree.name })}
              checked={!hidden.includes(tree.id)}
              onchange={(on) => setShown(tree.id, on)}
              testid="home-tree-switch"
            />
          </li>
        {/each}
      </ul>
    </section>
  {/if}
  {#if none}<p class="fp-muted" data-testid="home-customize-none">{m.home_dash_all_hidden()}</p>{/if}
  <div>
    <Button variant="ghost" disabled={isDefault} onclick={() => (rows = rowsFromLayout(defaultLayout()))}>
      {m.home_dash_reset()}
    </Button>
  </div>
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<style>
  .rows {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: 6px var(--space-3);
    border: 1px solid var(--line);
    border-radius: var(--radius-md);
  }
  .off span {
    color: var(--ink-muted);
  }
  .moves {
    display: inline-flex;
    gap: 4px;
  }
  p {
    margin: 0;
  }
</style>
