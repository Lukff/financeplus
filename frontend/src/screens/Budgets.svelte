<script lang="ts">
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Target from "@lucide/svelte/icons/target";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { BudgetService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { accountNames, alsoCountsIn, budgetsPath, monthLabel, parseMonthParam, shiftMonth, sortRows, type BudgetRow } from "$lib/budgets";
  import { errorMessage } from "$lib/errors";
  import { formatBRL } from "$lib/format";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import BudgetDialog from "./BudgetDialog.svelte";

  const today = todayISO();
  const month = $derived(parseMonthParam(router.path, today));

  let rows = $state.raw<BudgetRow[]>([]);
  let loaded = $state(false);
  let loadError = $state("");

  const setMonth = (next: string) => router.replace(budgetsPath(next));

  async function load() {
    const asked = month;
    try {
      const list = ((await BudgetService.ListMonth(asked)) ?? []) as BudgetRow[];
      if (asked !== month) return;
      rows = list;
      loadError = "";
    } catch (error) {
      loadError = errorMessage(error);
    }
    loaded = true;
  }

  $effect(() => {
    void month;
    load();
  });
  $effect(() => {
    tagState.refresh().catch(() => {});
    accountState.refresh().catch(() => {});
  });

  const shown = $derived(sortRows(rows, tagState.tree));
  const tagOf = (id: number) => findTag(tagState.tree, id);
  const tagName = (id: number) => tagOf(id)?.name ?? "";

  let editOpen = $state(false);
  let editTarget = $state<BudgetRow | null>(null);
  let deleteOpen = $state(false);
  let deleteTarget = $state<BudgetRow | null>(null);

  function create() {
    editTarget = null;
    editOpen = true;
  }
  function edit(row: BudgetRow) {
    editTarget = row;
    editOpen = true;
  }
  function remove(row: BudgetRow) {
    deleteTarget = row;
    deleteOpen = true;
  }

  async function onlyThisMonth(row: BudgetRow) {
    try {
      const made = await BudgetService.CreateException(row.id, month);
      await load();
      const copy = rows.find((r) => r.id === made.id);
      toasts.push({ title: m.budget_exception_created({ month: monthLabel(month) }), tone: "success" });
      if (copy) edit(copy);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      await load();
    }
  }

  async function confirmDelete(): Promise<boolean> {
    const row = deleteTarget;
    if (!row) return false;
    try {
      await BudgetService.Delete(row.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      await load();
      return false;
    }
    await load();
    toasts.push({ title: m.budget_deleted({ tag: tagName(row.tagId) }), tone: "success" });
    return true;
  }
</script>

<section class="screen">
  <header>
    <h1 class="text-title-2">{m.budget_title()}</h1>
    <Button variant="primary" icon={Plus} onclick={create}>{m.budget_new()}</Button>
  </header>
  <p class="fp-muted intro">{m.budget_intro()}</p>

  <div class="monthbar" role="group" aria-label={m.budget_month_nav()}>
    <IconButton icon={ChevronLeft} label={m.budget_month_prev()} onclick={() => setMonth(shiftMonth(month, -1))} />
    <strong class="monthname" aria-live="polite" data-testid="budget-month">{monthLabel(month)}</strong>
    <IconButton icon={ChevronRight} label={m.budget_month_next()} onclick={() => setMonth(shiftMonth(month, 1))} />
    <input
      type="month"
      class="fp-input fp-control--sm monthinput"
      aria-label={m.budget_month_input()}
      value={month}
      onchange={(e) => /^\d{4}-\d{2}$/.test(e.currentTarget.value) && setMonth(e.currentTarget.value)}
    />
  </div>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if loaded && shown.length === 0}
    <div class="fp-card center">
      <EmptyState
        icon={Target}
        title={m.budget_empty_title()}
        text={m.budget_empty_text()}
        actions={[{ label: m.budget_new(), variant: "primary", onclick: create }]}
      />
    </div>
  {:else if loaded}
    <div class="fp-card list">
      <div class="fp-table" role="table" aria-label={m.budget_list_label()}>
        <div class="fp-tr fp-tr--head head" role="row">
          <span role="columnheader">{m.budget_col_tag()}</span>
          <span role="columnheader">{m.budget_col_accounts()}</span>
          <span role="columnheader" class="fp-num">{m.budget_col_amount()}</span>
          <span role="columnheader"></span>
        </div>
        {#each shown as row (row.id)}
          {@const tag = tagOf(row.tagId)}
          {@const parents = alsoCountsIn(row, rows, tagState.tree)}
          <div class="fp-tr fp-tr--body" role="row" data-budget={row.id}>
            <span role="cell" class="tagcell">
              {#if tag}<TagChip {tag} showParent={false} />{/if}
              {#if parents.length}
                <span class="fp-muted small">{m.budget_also_counts_in({ parent: parents.map((p) => p.name).join(", ") })}</span>
              {/if}
            </span>
            <span role="cell" class="fp-muted">
              {row.accountIds.length ? accountNames(row.accountIds, accountState.list) : m.budget_all_accounts()}
            </span>
            <span role="cell" class="fp-num amount">
              {#if row.fromDefault}
                <span class="fp-badge" title={m.budget_mark_default_title()}>{m.budget_mark_default()}</span>
              {:else}
                <span class="fp-badge fp-badge--warning" title={m.budget_mark_exception_title()}>{m.budget_mark_exception()}</span>
              {/if}
              {formatBRL(row.amount)}
            </span>
            <span role="cell" class="actions">
              {#if row.fromDefault}
                <Button size="sm" aria-label={m.budget_only_month_aria({ tag: tagName(row.tagId) })} onclick={() => onlyThisMonth(row)}>
                  {m.budget_only_month()}
                </Button>
              {/if}
              <IconButton icon={Pencil} size="sm" label={m.budget_edit_aria({ tag: tagName(row.tagId) })} onclick={() => edit(row)} />
              <IconButton icon={Trash2} size="sm" label={m.budget_delete_aria({ tag: tagName(row.tagId) })} onclick={() => remove(row)} />
            </span>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</section>

<BudgetDialog bind:open={editOpen} {month} budget={editTarget} onsaved={load} />
<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.budget_delete_title({ tag: tagName(deleteTarget?.tagId ?? 0) })}
  description={deleteTarget?.month === "" ? m.budget_delete_text_default() : m.budget_delete_text_exception()}
  confirmLabel={m.budget_delete_confirm()}
  onconfirm={confirmDelete}
/>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    flex-wrap: wrap;
  }
  h1 {
    margin: 0;
  }
  .intro {
    margin: 0;
    max-width: 70ch;
  }
  .monthbar {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }
  .monthname {
    min-width: 11ch;
    text-align: center;
    text-transform: capitalize;
  }
  .monthinput {
    width: auto;
    margin-left: var(--space-3);
  }
  .list {
    padding: 0;
    --cols: minmax(0, 1.4fr) minmax(0, 1fr) minmax(150px, auto) minmax(150px, auto);
  }
  .head {
    border-bottom: 1px solid var(--line);
  }
  .tagcell {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .small {
    font-size: 12px;
  }
  .amount {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: var(--space-2);
    font-weight: 700;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 2px;
  }
  .center {
    display: flex;
    justify-content: center;
  }
</style>
