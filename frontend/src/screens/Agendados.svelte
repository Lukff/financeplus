<script lang="ts">
  import { usePageSlot } from "$lib/pageHead.svelte";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import Pause from "@lucide/svelte/icons/pause";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Play from "@lucide/svelte/icons/play";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { ScheduleService } from "$bindings";
  import type { DueView, ScheduleView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { suggestionState } from "$lib/suggestions.svelte";
  import type { Rule } from "$lib/recurrence";
  import { describeRule, type Adjust } from "$lib/schedule";
  import { toasts } from "$lib/toasts.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ForecastActions from "$lib/components/ForecastActions.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import ListRow from "$lib/components/ListRow.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import ScheduleDialog from "./ScheduleDialog.svelte";

  let schedules = $state<ScheduleView[]>([]);
  let due = $state<DueView[]>([]);
  let loaded = $state(false);
  let error = $state("");
  let formOpen = $state(false);
  let editing = $state.raw<ScheduleView | null>(null);
  let pauseOpen = $state(false);
  let deleteOpen = $state(false);
  let target = $state.raw<ScheduleView | null>(null);

  async function load() {
    try {
      await ScheduleService.TopUp();
      [schedules, due] = await Promise.all([ScheduleService.List().then((l) => l ?? []), ScheduleService.Due(30).then((d) => d ?? [])]);
      error = "";
      ScheduleService.Suggestions().then((r) => suggestionState.set((r ?? []).length), () => {});
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loaded = true;
    }
  }

  $effect(() => {
    void quickEntry.saved;
    load();
  });

  function startNew() {
    editing = null;
    formOpen = true;
  }

  function startEdit(s: ScheduleView) {
    editing = s;
    formOpen = true;
  }

  async function togglePause(s: ScheduleView) {
    if (!s.paused) {
      target = s;
      pauseOpen = true;
      return;
    }
    try {
      await ScheduleService.SetPaused(s.id, false);
      toasts.push({ title: m.sched_toast_resumed(), tone: "success" });
      quickEntry.saved++;
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function pause() {
    if (!target) return false;
    try {
      await ScheduleService.SetPaused(target.id, true);
      toasts.push({ title: m.sched_toast_paused(), tone: "success" });
      quickEntry.saved++;
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }

  async function remove() {
    if (!target) return false;
    try {
      await ScheduleService.Delete(target.id);
      toasts.push({ title: m.sched_toast_deleted(), tone: "success" });
      quickEntry.saved++;
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }

  function amountText(s: ScheduleView): string {
    if (s.amountState === "unknown") {
      return s.estimate > 0 ? m.sched_amount_unknown_estimate({ amount: formatBRL(s.estimate) }) : m.sched_amount_unknown();
    }
    return s.amountState === "estimated" ? m.sched_amount_estimated({ amount: formatBRL(s.amount) }) : formatBRL(s.amount);
  }

  function dueAmount(d: DueView): string {
    if (d.unknown) return d.estimate > 0 ? m.sched_amount_unknown_estimate({ amount: formatBRL(d.estimate) }) : m.sched_amount_unknown();
    return d.estimated ? m.sched_amount_estimated({ amount: formatBRL(d.amount) }) : formatBRL(d.amount);
  }
  const overdueDue = $derived(due.filter((d) => d.overdue));
  const nextDue = $derived(due.filter((d) => !d.overdue));

  usePageSlot(() => ({ primary: loaded && schedules.length > 0 ? newSchedule : null }));
</script>

{#snippet dueRow(d: (typeof due)[number])}
  <ListRow data-testid="due-row">
    {#snippet start()}
      <span class="fp-tnum date">{formatDate(d.date)}</span>
      <span class="what">
        {d.payee || d.description}
        {#if d.overdue}<span class="fp-sr" data-testid="overdue-badge">{m.sched_overdue()}</span>{/if}
      </span>
    {/snippet}
    {#snippet end()}
      <Amount class="fp-num" text={dueAmount(d)} />
      <ForecastActions
        transactionId={d.transactionId}
        name={d.payee || d.description}
        date={d.date}
        amount={d.unknown ? null : d.amount}
        estimate={d.estimate}
        onchanged={load}
      />
    {/snippet}
  </ListRow>
{/snippet}

{#snippet newSchedule()}<Button variant="primary" icon={Plus} onclick={startNew}>{m.sched_new()}</Button>{/snippet}

<section class="screen">

  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if loaded && schedules.length === 0}
    <div class="fp-card center">
      <EmptyState
        icon={CalendarClock}
        title={m.sched_empty_title()}
        text={m.sched_empty_text()}
        actions={[{ label: m.sched_new(), variant: "primary", onclick: startNew }]}
      />
    </div>
  {:else if loaded}
    <div class="fp-card block" data-testid="sched-due">
      <h2 class="text-title-3">{m.sched_due_title()}</h2>
      {#if due.length === 0}
        <p class="fp-muted">{m.sched_due_empty()}</p>
      {:else}
        <!-- Overdue entries grouped in one red block with their count, then "A seguir", the same as
             the "Próximas contas" card on Início. -->
        {#if overdueDue.length > 0}
          <div class="overdue" data-testid="sched-overdue-block">
            <div class="overdue-head">
              <TriangleAlert size={14} aria-hidden="true" />
              <span class="count">
                {overdueDue.length === 1 ? m.home_dash_upcoming_overdue_one() : m.home_dash_upcoming_overdue_many({ count: String(overdueDue.length) })}
              </span>
            </div>
            <ul class="list">
              {#each overdueDue as d (d.transactionId)}{@render dueRow(d)}{/each}
            </ul>
          </div>
        {/if}
        {#if nextDue.length > 0}
          {#if overdueDue.length > 0}<p class="section-label">{m.home_dash_upcoming_next()}</p>{/if}
          <ul class="list">
            {#each nextDue as d (d.transactionId)}{@render dueRow(d)}{/each}
          </ul>
        {/if}
      {/if}
    </div>

    <div class="fp-card block" data-testid="sched-list">
      <h2 class="text-title-3">{m.sched_list_title()}</h2>
      <ul class="list">
        {#each schedules as s (s.id)}
          <ListRow data-testid="schedule-row" class={[s.paused && "paused"]}>
            {#snippet start()}
              <span class="what">
                <strong>{s.name}</strong>
                <span class="fp-muted">{describeRule(s.rule as unknown as Rule, s.adjust as Adjust)}</span>
              </span>
            {/snippet}
            {#snippet middle()}
              {#if s.paused}<Badge>{m.sched_paused()}</Badge>{/if}
              {#if s.overdue > 0}<Badge tone="negative">{s.overdue === 1 ? m.sched_overdue_count_one() : m.sched_overdue_count({ count: String(s.overdue) })}</Badge>{/if}
            {/snippet}
            {#snippet end()}
              <span class="fp-muted">{s.nextDate ? m.sched_next({ date: formatDate(s.nextDate) }) : m.sched_no_next()}</span>
              <Amount class="fp-num" text={amountText(s)} />
              <RowActions
                label={m.row_menu_aria({ name: s.name })}
                items={[
                  s.paused
                    ? { label: m.sched_resume(), ariaLabel: m.sched_resume_aria({ name: s.name }), icon: Play, onselect: () => togglePause(s) }
                    : { label: m.sched_pause(), ariaLabel: m.sched_pause_aria({ name: s.name }), icon: Pause, onselect: () => togglePause(s) },
                  {
                    label: m.sched_delete_item(),
                    ariaLabel: m.sched_delete_aria({ name: s.name }),
                    icon: Trash2,
                    tone: "negative",
                    onselect: () => ((target = s), (deleteOpen = true)),
                  },
                ]}
              >
                {#snippet primary()}
                  <IconButton icon={Pencil} size="sm" label={m.sched_edit_aria({ name: s.name })} onclick={() => startEdit(s)} />
                {/snippet}
              </RowActions>
            {/snippet}
          </ListRow>
        {/each}
      </ul>
    </div>
  {/if}
</section>

<ScheduleDialog bind:open={formOpen} schedule={editing} onsaved={() => quickEntry.saved++} />

<Dialog
  bind:open={pauseOpen}
  title={m.sched_pause_title({ name: target?.name ?? "" })}
  description={m.sched_pause_text()}
  confirmLabel={m.sched_pause_confirm()}
  onconfirm={pause}
/>

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.sched_delete_title({ name: target?.name ?? "" })}
  description={m.sched_delete_text()}
  confirmLabel={m.sched_delete_confirm()}
  onconfirm={remove}
/>

<style>
  .center {
    display: flex;
    justify-content: center;
  }
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-5);
  }
  .block h2 {
    margin: 0;
  }
  .block {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  /* The block reaches 12px past the card's content on each side, so its rows keep the same columns
     (date, name, amount, button) as the rows under "A seguir". */
  .overdue {
    margin-inline: -12px;
    background: var(--negative-soft);
    border-radius: var(--radius-lg);
    padding: 12px 12px 6px;
  }
  .overdue-head,
  .section-label {
    padding-inline: 6px;
  }
  .overdue-head {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-bottom: 6px;
    color: var(--negative);
  }
  .count {
    font-size: 13px;
    font-weight: 700;
  }
  .section-label {
    margin: 0;
    font-size: 12px;
    font-weight: 700;
    color: var(--ink-muted);
  }
  .list :global(li.paused) {
    color: var(--ink-muted);
  }
  .what {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  [data-testid="sched-due"] .what {
    flex-direction: row;
    align-items: center;
    gap: var(--space-2);
  }
  .date {
    flex: 0 0 auto;
  }
</style>
