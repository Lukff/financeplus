<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Target from "@lucide/svelte/icons/target";
  import CalendarDays from "@lucide/svelte/icons/calendar-days";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { BudgetService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { budgetAlerts } from "$lib/budgetAlerts.svelte";
  import {
    accountNames,
    alsoCountsIn,
    budgetsPath,
    configRows,
    limitsTotal,
    monthLabel,
    parseMonthParam,
    shiftMonth,
    sortRows,
    spendingPathFor,
    type BudgetRow,
  } from "$lib/budgets";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatMonthShort } from "$lib/format";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { todayISO } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import BudgetDialog from "./BudgetDialog.svelte";

  const today = todayISO();
  const month = $derived(parseMonthParam(router.path, today));

  let rows = $state.raw<BudgetRow[]>([]);
  let defaults = $state.raw<BudgetRow[]>([]);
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

  async function load() {
    const asked = month;
    try {
      const [inForce, defs] = await Promise.all([BudgetService.ListMonth(asked), BudgetService.ListDefaults()]);
      if (asked !== month) return;
      rows = (inForce ?? []) as BudgetRow[];
      defaults = (defs ?? []) as BudgetRow[];
      loadError = "";
    } catch (error) {
      loadError = errorMessage(error);
    }
    loaded = true;
    void budgetAlerts.refresh(); // an edit here can change the sidebar badge
  }

  $effect(() => {
    void [month, ledgerActivity.changes];
    load();
  });
  $effect(() => {
    void ledgerActivity.changes;
    tagState.refresh().catch(logFailure);
    accountState.refresh().catch(logFailure);
  });

  const shown = $derived(configRows(sortRows(rows, tagState.tree), defaults));
  const total = $derived(limitsTotal(rows, tagState.tree));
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

  usePageSlot(() => ({ primary: loaded && shown.length > 0 ? newBudget : null, help: m.budget_intro() }));
</script>

{#snippet newBudget()}<Button variant="primary" icon={Plus} onclick={create}>{m.budget_new()}</Button>{/snippet}

<section class="fp-screen">
  <div class="monthbar" role="group" aria-label={m.budget_month_nav()}>
    <IconButton icon={ChevronLeft} label={m.budget_month_prev()} onclick={() => setMonth(shiftMonth(month, -1))} />
    <button
      type="button"
      class="monthname"
      aria-label={m.budget_month_pick({ month: monthLabel(month) })}
      aria-live="polite"
      data-testid="budget-month"
      onclick={pickMonth}>{monthLabel(month)}</button
    >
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
    {#if loaded && shown.length > 0}
      <span class="tomonth"><TextLink href={"#" + spendingPathFor(month)}>{m.budget_see_month()}</TextLink></span>
    {/if}
  </div>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if loaded && shown.length === 0}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={Target}
        title={m.budget_empty_title()}
        text={m.budget_empty_text()}
        actions={[{ label: m.budget_new(), variant: "primary", onclick: create }]}
      />
    </div>
  {:else if loaded}
    <div class="fp-card fp-table-card limits">
      <div class="fp-table" role="table" aria-label={m.budget_list_label()}>
        <div role="rowgroup">
          <div class="fp-tr fp-tr--head" role="row">
            <span role="columnheader">{m.budget_col_tag()}</span>
            <span role="columnheader">{m.budget_col_accounts()}</span>
            <span role="columnheader" class="fp-num">{m.budget_col_limit()}</span>
            <span role="columnheader"><span class="fp-sr">{m.budget_col_spending()}</span></span>
            <span role="columnheader"></span>
          </div>
        </div>
        <div role="rowgroup">
          {#each shown as { row, monthly, exception } (row.id)}
            {@const tag = tagOf(row.tagId)}
            {@const parents = alsoCountsIn(row, rows, tagState.tree)}
            {@const accounts = accountNames(row.accountIds, accountState.list)}
            <div
              class={["fp-tr", "fp-tr--body", parents.length && "child"]}
              role="row"
              data-budget={row.id}
              data-exception={exception !== null}
            >
              <span role="cell" class="tagcell">
                {#if tag}<TagChip {tag} showParent={false} />{/if}
                {#if parents.length}
                  <span class="fp-sr">{m.budget_also_counts_in({ parent: parents.map((p) => p.name).join(", ") })}</span
                  >
                {/if}
              </span>
              <span role="cell" class="fp-muted" title={row.accountIds.length ? accounts : undefined}>
                {#if row.accountIds.length}{row.accountIds.length === 1
                    ? accounts
                    : m.budget_accounts_count({ count: String(row.accountIds.length) })}{/if}
              </span>
              <span role="cell" class="fp-num" title={exception !== null ? m.budget_mark_exception_title() : undefined}>
                <span data-testid="budget-this-month" class={[exception !== null && "own"]}>
                  {#if exception !== null}
                    {m.budget_this_month_only({ amount: formatBRL(exception), month: formatMonthShort(`${month}-01`) })}
                  {:else}
                    <span class="fp-sr">{m.budget_this_month_same()}</span>
                  {/if}
                </span>
                {#if exception === null}
                  {#if monthly !== null}{formatBRL(monthly)}{:else}<span class="fp-muted"
                      >{m.budget_monthly_none()}</span
                    >{/if}
                {/if}
              </span>
              <span role="cell">
                <TextLink
                  href={"#" + spendingPathFor(month, row.tagId, row.accountIds)}
                  aria-label={m.budget_see_spending_aria({ tag: tagName(row.tagId) })}
                  >{m.budget_see_spending()}</TextLink
                >
              </span>
              <span role="cell">
                <RowActions
                  reveal
                  label={m.row_menu_aria({ name: tagName(row.tagId) })}
                  items={[
                    ...(row.fromDefault
                      ? [
                          {
                            label: m.budget_only_month(),
                            ariaLabel: m.budget_only_month_aria({ tag: tagName(row.tagId) }),
                            icon: CalendarDays,
                            onselect: () => onlyThisMonth(row),
                          },
                        ]
                      : []),
                    {
                      label: m.budget_row_menu_delete(),
                      ariaLabel: m.budget_delete_aria({ tag: tagName(row.tagId) }),
                      icon: Trash2,
                      tone: "negative" as const,
                      onselect: () => remove(row),
                    },
                  ]}
                >
                  {#snippet primary()}
                    <IconButton
                      icon={Pencil}
                      size="sm"
                      label={m.budget_edit_aria({ tag: tagName(row.tagId) })}
                      onclick={() => edit(row)}
                    />
                  {/snippet}
                </RowActions>
              </span>
            </div>
          {/each}
          <div class="fp-tr fp-tr--total" role="row" data-testid="budget-total">
            <span role="cell">{m.budget_total()}</span>
            <span role="cell"></span>
            <span role="cell" class="fp-num">{formatBRL(total)}</span>
            <span role="cell"></span>
            <span role="cell"></span>
          </div>
        </div>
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
  .limits {
    --cols: minmax(0, 2fr) minmax(0, 1fr) 190px 96px 64px;
  }
  .child .tagcell {
    padding-left: var(--space-5);
  }
  .own {
    color: var(--info);
  }
  .tomonth {
    margin-left: auto;
  }
</style>
