<script lang="ts">
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Target from "@lucide/svelte/icons/target";
  import CalendarDays from "@lucide/svelte/icons/calendar-days";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { BudgetService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import OctagonAlert from "@lucide/svelte/icons/octagon-alert";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { budgetAlerts } from "$lib/budgetAlerts.svelte";
  import {
    accountNames,
    alsoCountsIn,
    barWidth,
    budgetsPath,
    exceededBy,
    monthLabel,
    monthRange,
    overCount,
    parseMonthParam,
    registerAccountFor,
    shiftMonth,
    sortItems,
    type BudgetItem,
    type BudgetProgress,
    type BudgetRow,
    type BudgetState,
  } from "$lib/budgets";
  import { registerPath } from "$lib/register";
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
  import RowActions from "$lib/components/RowActions.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import BudgetDialog from "./BudgetDialog.svelte";
  import BudgetHistoryDialog from "./BudgetHistoryDialog.svelte";

  const today = todayISO();
  const month = $derived(parseMonthParam(router.path, today));

  let rows = $state.raw<BudgetItem[]>([]);
  let isCurrent = $state(false);
  let loaded = $state(false);
  let loadError = $state("");

  const setMonth = (next: string) => router.replace(budgetsPath(next));

  // The month text is the one control that opens the calendar. The native month field only hosts
  // the picker: it is hidden from sight and from the tab order.
  let monthField = $state<HTMLInputElement>();
  function pickMonth() {
    try {
      monthField?.showPicker();
    } catch {
      monthField?.focus(); // a browser without showPicker(): the field is still reachable
    }
  }

  // One call per month: the rows keep showing while the next month loads, and the tags and
  // accounts are not read again.
  async function load() {
    const asked = month;
    try {
      const result = (await BudgetService.Progress(asked)) as BudgetProgress;
      if (asked !== month) return;
      rows = result.items ?? [];
      isCurrent = result.current;
      loadError = "";
    } catch (error) {
      loadError = errorMessage(error);
    }
    loaded = true;
    void budgetAlerts.refresh(); // an edit here can change the sidebar badge
  }

  $effect(() => {
    void month;
    load();
  });
  $effect(() => {
    tagState.refresh().catch(() => {});
    accountState.refresh().catch(() => {});
  });

  const shown = $derived(sortItems(rows, tagState.tree));
  const over = $derived(overCount(rows));
  const tagOf = (id: number) => findTag(tagState.tree, id);
  const tagName = (id: number) => tagOf(id)?.name ?? "";

  const stateLabel = (s: BudgetState) =>
    s === "over" ? m.budget_progress_state_over() : s === "near" ? m.budget_progress_state_near() : m.budget_progress_state_within();
  const stateIcon = { within: CircleCheck, near: TriangleAlert, over: OctagonAlert } as const;
  const stateBadge = { within: "fp-badge--positive", near: "fp-badge--warning", over: "fp-badge--negative" } as const;

  // The realized figure opens the register of one account (the first narrowed one, else the first
  // open real account) with the tag and the month in the link. The register shows one account at
  // a time and does not read `de`/`ate` yet (same limit as the reports), so the link filters by
  // tag and carries the period for when it does.
  function registerHref(row: BudgetItem): string | null {
    const account = registerAccountFor(row, accountState.list);
    const { from, to } = monthRange(month);
    return account === null ? null : `#${registerPath(account, { tagId: row.tagId, from, to })}`;
  }

  let historyOpen = $state(false);
  let historyTarget = $state<BudgetItem | null>(null);
  function showHistory(row: BudgetItem) {
    historyTarget = row;
    historyOpen = true;
  }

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
  <header class="fp-page-head">
    <h1 class="text-title-2 fp-page-title">{m.budget_title()}</h1>
    <Button variant="primary" icon={Plus} onclick={create}>{m.budget_new()}</Button>
  </header>
  <p class="fp-muted intro">{m.budget_intro()}</p>

  <div class="monthbar" role="group" aria-label={m.budget_month_nav()}>
    <IconButton icon={ChevronLeft} label={m.budget_month_prev()} onclick={() => setMonth(shiftMonth(month, -1))} />
    <button
      type="button"
      class="monthname"
      aria-label={m.budget_month_pick({ month: monthLabel(month) })}
      aria-live="polite"
      data-testid="budget-month"
      onclick={pickMonth}
    >{monthLabel(month)}</button>
    <IconButton icon={ChevronRight} label={m.budget_month_next()} onclick={() => setMonth(shiftMonth(month, 1))} />
    <input
      bind:this={monthField}
      type="month"
      class="fp-sr"
      tabindex="-1"
      aria-hidden="true"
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
    {#if isCurrent && over > 0}
      <p class="summary" role="status" data-testid="budget-over-summary">
        <OctagonAlert class="fp-ico" aria-hidden="true" />
        {over === 1 ? m.budget_progress_summary_over_one() : m.budget_progress_summary_over_many({ count: over })}
      </p>
    {/if}
    <div class="fp-card list">
      <div class="fp-table" role="table" aria-label={m.budget_list_label()}>
        <div class="fp-tr fp-tr--head head" role="row">
          <span role="columnheader">{m.budget_col_tag()}</span>
          <span role="columnheader">{m.budget_progress_col_progress()}</span>
          <span role="columnheader"></span>
        </div>
        {#each shown as row (row.id)}
          {@const tag = tagOf(row.tagId)}
          {@const parents = alsoCountsIn(row, rows, tagState.tree)}
          {@const StateIcon = stateIcon[row.state]}
          {@const href = registerHref(row)}
          <div class="fp-tr fp-tr--body" role="row" data-budget={row.id} data-state={row.state}>
            <span role="cell" class="tagcell">
              {#if tag}<TagChip {tag} showParent={false} />{/if}
              {#if parents.length}
                <span class="fp-muted small">{m.budget_also_counts_in({ parent: parents.map((p) => p.name).join(", ") })}</span>
              {/if}
              <span class="fp-muted small block">
                {row.accountIds.length ? accountNames(row.accountIds, accountState.list) : m.budget_all_accounts()}
              </span>
            </span>
            <span role="cell" class="progress">
              <span class="figures">
                <span class={["fp-badge", stateBadge[row.state]]} data-testid="budget-state">
                  <StateIcon class="fp-ico" aria-hidden="true" />{stateLabel(row.state)}
                </span>
                <span class="fp-num amount">
                  {#if href}
                    <a {href} class="realized" aria-label={m.budget_progress_realized_link({ tag: tagName(row.tagId) })}>{formatBRL(row.realized)}</a>
                  {:else}
                    {formatBRL(row.realized)}
                  {/if}
                  <span class="fp-muted">{m.budget_progress_of_limit({ limit: formatBRL(row.planned) })}</span>
                  <span class="fp-muted">· {m.budget_progress_percent({ percent: row.percent })}</span>
                </span>
                {#if !row.fromDefault}
                  <span class="fp-badge fp-badge--warning" title={m.budget_mark_exception_title()}>{m.budget_mark_exception()}</span>
                {/if}
              </span>
              <span
                class={["bar", `bar--${row.state}`]}
                role="progressbar"
                aria-label={m.budget_progress_bar_label({ tag: tagName(row.tagId), percent: row.percent })}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={Math.min(100, row.percent)}
              >
                <span class="fill" style:width="{barWidth(row)}%"></span>
              </span>
              <span class="leftline">
                <span class={["left", row.state === "over" && "left--over"]} data-testid="budget-left">
                  {row.state === "over" ? m.budget_progress_exceeded({ amount: formatBRL(exceededBy(row)) }) : m.budget_progress_remaining({ amount: formatBRL(row.remaining) })}
                </span>
                {#if row.forecastAhead !== null && row.forecastAhead > 0}
                  <span class="fp-muted left" data-testid="budget-forecast" title={m.budget_progress_forecast_hint()}>
                    <span aria-hidden="true">· {m.budget_progress_forecast_short({ amount: formatBRL(row.forecastAhead) })}</span>
                    <span class="fp-sr">{m.budget_progress_forecast({ amount: formatBRL(row.forecastAhead) })}</span>
                  </span>
                {/if}
              </span>
            </span>
            <span role="cell" class="actions">
              <RowActions
                label={m.row_menu_aria({ name: tagName(row.tagId) })}
                items={[
                  ...(row.fromDefault
                    ? [{ label: m.budget_only_month(), ariaLabel: m.budget_only_month_aria({ tag: tagName(row.tagId) }), icon: CalendarDays, onselect: () => onlyThisMonth(row) }]
                    : []),
                  { label: m.budget_row_menu_delete(), ariaLabel: m.budget_delete_aria({ tag: tagName(row.tagId) }), icon: Trash2, tone: "negative" as const, onselect: () => remove(row) },
                ]}
              >
                {#snippet primary()}
                  <Button size="sm" variant="ghost" icon={ChartColumn} aria-label={m.budget_progress_history_aria({ tag: tagName(row.tagId) })} onclick={() => showHistory(row)}>
                    {m.budget_progress_history()}
                  </Button>
                  <IconButton icon={Pencil} size="sm" label={m.budget_edit_aria({ tag: tagName(row.tagId) })} onclick={() => edit(row)} />
                {/snippet}
              </RowActions>
            </span>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</section>

<BudgetHistoryDialog bind:open={historyOpen} budgetId={historyTarget?.id ?? null} tagName={tagName(historyTarget?.tagId ?? 0)} />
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
    display: inline-block;
    padding: var(--space-1) var(--space-2);
    border: 0;
    border-radius: var(--radius-md, 8px);
    background: transparent;
    color: inherit;
    font: inherit;
    font-weight: 700;
    cursor: pointer;
  }
  .monthname:hover {
    background: var(--surface-sunken);
  }
  /* Only the first letter: `capitalize` would also turn "de" into "De" ("Novembro De 2026"). */
  .monthname::first-letter {
    text-transform: uppercase;
  }
  .list {
    padding: 0;
    /* The actions column has a fixed width: every row is its own grid, so an `auto` column would
       shrink on a row without "Mudar só neste mês" (an exception) and shift the progress column. */
    --cols: minmax(0, 1fr) minmax(0, 2fr) 200px;
  }
  /* A budget row stacks several lines (figures, bar, what is left, forecast), so it grows with its
     content instead of keeping the fixed row height and the clipped, single-line cells of .fp-tr. */
  .fp-tr--body {
    height: auto;
    min-height: var(--size-row);
    padding-block: var(--space-2);
    align-items: start;
  }
  .tagcell,
  .progress,
  .actions {
    overflow: visible;
    white-space: normal;
  }
  .actions {
    align-self: center;
  }
  .summary {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-md, 8px);
    background: var(--negative-soft);
    color: var(--negative);
    font-weight: 600;
  }
  .progress {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }
  .figures {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .realized {
    color: inherit;
    text-decoration: underline;
    text-underline-offset: 3px;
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
  .leftline {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: var(--space-1, 4px);
  }
  .left {
    font-size: 13px;
  }
  .left--over {
    color: var(--negative);
    font-weight: 700;
  }
  .block {
    display: block;
    width: 100%;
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
    display: inline-flex;
    align-items: baseline;
    gap: var(--space-1, 4px);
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
