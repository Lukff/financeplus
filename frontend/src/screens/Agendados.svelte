<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import ClockFading from "@lucide/svelte/icons/clock-fading";
  import Pause from "@lucide/svelte/icons/pause";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Play from "@lucide/svelte/icons/play";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import ListFilter from "@lucide/svelte/icons/list-filter";
  import { ScheduleService } from "$bindings";
  import type { DueView, ScheduleView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { registerPath } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import { scheduleAccountId, scheduleIdFromPath } from "$lib/scheduleLinks";
  import { suggestionState } from "$lib/suggestions.svelte";
  import type { Rule } from "$lib/recurrence";
  import { describeRule, type Adjust } from "$lib/schedule";
  import { toasts } from "$lib/toasts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ForecastActions from "$lib/components/ForecastActions.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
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
      [schedules, due] = await Promise.all([
        ScheduleService.List().then((l) => l ?? []),
        ScheduleService.Due(30).then((d) => d ?? []),
      ]);
      error = "";
      ScheduleService.Suggestions().then(
        (r) => suggestionState.set((r ?? []).length),
        () => {},
      );
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loaded = true;
    }
  }

  $effect(() => {
    void ledgerActivity.changes;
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

  // A link from an entry's schedule badge opens that schedule's edit dialog once the list is in.
  $effect(() => {
    const id = scheduleIdFromPath(router.path);
    if (id === null || !loaded) return;
    const s = schedules.find((x) => x.id === id);
    if (s) startEdit(s);
    router.replace("/planejar");
  });

  async function togglePause(s: ScheduleView) {
    if (!s.paused) {
      target = s;
      pauseOpen = true;
      return;
    }
    try {
      await ScheduleService.SetPaused(s.id, false);
      toasts.push({ title: m.sched_toast_resumed(), tone: "success" });
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function pause() {
    if (!target) return false;
    try {
      await ScheduleService.SetPaused(target.id, true);
      toasts.push({ title: m.sched_toast_paused(), tone: "success" });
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
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }

  // A schedule's amount is in its real account's currency (a dollar account bills in dollars).
  function amountText(s: ScheduleView): string {
    const fmt = (v: number) => formatBRL(v, { currency: s.currency || undefined });
    if (s.amountState === "unknown") {
      return s.estimate > 0 ? m.sched_amount_unknown_estimate({ amount: fmt(s.estimate) }) : m.sched_amount_unknown();
    }
    return s.amountState === "estimated" ? m.sched_amount_estimated({ amount: fmt(s.amount) }) : fmt(s.amount);
  }

  function dueAmount(d: DueView): string {
    const fmt = (v: number) => formatBRL(v, { currency: d.currency || undefined });
    if (d.unknown)
      return d.estimate > 0 ? m.sched_amount_unknown_estimate({ amount: fmt(d.estimate) }) : m.sched_amount_unknown();
    return d.estimated ? m.sched_amount_estimated({ amount: fmt(d.amount) }) : fmt(d.amount);
  }
  const forecastActions: Record<number, ForecastActions> = {};
  const overdueDue = $derived(due.filter((d) => d.overdue));
  const nextDue = $derived(due.filter((d) => !d.overdue));

  usePageSlot(() => ({ primary: loaded && schedules.length > 0 ? newSchedule : null }));
</script>

{#snippet dueRow(d: (typeof due)[number])}
  {@const name = d.payee || d.description}
  <div class="fp-tr fp-tr--body" role="row" data-testid="due-row">
    <span role="cell" class={["fp-tnum", d.overdue && "late"]}>{formatDate(d.date)}</span>
    <span role="cell">
      {name}
      {#if d.overdue}<span class="fp-sr" data-testid="overdue-badge">{m.sched_overdue()}</span>{/if}
    </span>
    <span role="cell" class="fp-num fp-muted">
      {#if d.unknown}<TextLink onclick={() => forecastActions[d.transactionId]?.openChange()}
          >{m.sched_set_value()}</TextLink
        >{:else}{dueAmount(d)}{/if}
    </span>
    <span role="cell">
      <IconButton
        icon={ClockFading}
        size="sm"
        label="{m.sched_realize()}: {name}"
        onclick={() => forecastActions[d.transactionId]?.openRealize()}
      />
    </span>
    <span role="cell">
      <ForecastActions
        compact
        currency={d.currency || undefined}
        bind:this={forecastActions[d.transactionId]}
        transactionId={d.transactionId}
        {name}
        date={d.date}
        amount={d.unknown ? null : d.amount}
        estimate={d.estimate}
        onchanged={load}
      />
    </span>
  </div>
{/snippet}

{#snippet newSchedule()}<Button variant="primary" icon={Plus} onclick={startNew}>{m.sched_new()}</Button>{/snippet}

<section class="fp-screen">
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if loaded && schedules.length === 0}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={CalendarClock}
        title={m.sched_empty_title()}
        text={m.sched_empty_text()}
        actions={[{ label: m.sched_new(), variant: "primary", onclick: startNew }]}
      />
    </div>
  {:else if loaded}
    <h2 class="text-title-3">{m.sched_due_title()}</h2>
    <div class="fp-card fp-table-card" style="--cols: 92px minmax(160px, 1fr) 160px 40px 64px" data-testid="sched-due">
      <div class="fp-table" role="table" aria-label={m.sched_due_title()}>
        <div role="rowgroup">
          <div class="fp-tr fp-tr--head" role="row">
            <span role="columnheader">{m.register_col_date()}</span>
            <span role="columnheader">{m.register_col_description()}</span>
            <span role="columnheader" class="fp-num">{m.register_col_amount()}</span>
            <span role="columnheader"></span>
            <span role="columnheader"></span>
          </div>
        </div>
        {#if due.length === 0}
          <EmptyState compact tone="neutral" icon={CalendarClock} title={m.sched_due_empty()} />
        {/if}
        {#if overdueDue.length > 0}
          <div role="rowgroup" data-testid="sched-overdue-block">
            <div class="fp-group late" role="row">
              <span role="cell"
                ><TriangleAlert size={14} aria-hidden="true" />
                {overdueDue.length === 1
                  ? m.home_dash_upcoming_overdue_one()
                  : m.home_dash_upcoming_overdue_many({ count: String(overdueDue.length) })}</span
              >
            </div>
            {#each overdueDue as d (d.transactionId)}{@render dueRow(d)}{/each}
          </div>
        {/if}
        {#if nextDue.length > 0}
          <div role="rowgroup">
            {#if overdueDue.length > 0}<div class="fp-group" role="row">
                <span role="cell">{m.home_dash_upcoming_next()}</span>
              </div>{/if}
            {#each nextDue as d (d.transactionId)}{@render dueRow(d)}{/each}
          </div>
        {/if}
      </div>
    </div>

    <h2 class="text-title-3">{m.sched_list_title()}</h2>
    <div
      class="fp-card fp-table-card"
      style="--cols: minmax(160px, 1fr) minmax(160px, 1.2fr) 110px 160px 64px"
      data-testid="sched-list"
    >
      <div class="fp-table" role="table" aria-label={m.sched_list_title()}>
        <div role="rowgroup">
          <div class="fp-tr fp-tr--head" role="row">
            <span role="columnheader">{m.sched_col_name()}</span>
            <span role="columnheader">{m.sched_col_rule()}</span>
            <span role="columnheader">{m.sched_col_next()}</span>
            <span role="columnheader" class="fp-num">{m.register_col_amount()}</span>
            <span role="columnheader"></span>
          </div>
        </div>
        <div role="rowgroup">
          {#each schedules as s (s.id)}
            {@const rule = describeRule(s.rule as unknown as Rule, s.adjust as Adjust)}
            <div class={["fp-tr fp-tr--body", s.paused && "fp-muted"]} role="row" data-testid="schedule-row">
              <span role="cell" class="name">
                <span class="label" title={s.name}>{s.name}</span>
                {#if s.paused}<Badge>{m.sched_paused()}</Badge>{/if}
                {#if s.overdue > 0}<Badge tone="negative"
                    >{s.overdue === 1
                      ? m.sched_overdue_count_one()
                      : m.sched_overdue_count({ count: String(s.overdue) })}</Badge
                  >{/if}
              </span>
              <span role="cell" class="fp-muted" title={rule}>{rule}</span>
              <span role="cell" class="fp-tnum">{s.nextDate ? formatDate(s.nextDate) : m.sched_no_next()}</span>
              <span role="cell" class="fp-num">{amountText(s)}</span>
              <span role="cell">
                <RowActions
                  label={m.row_menu_aria({ name: s.name })}
                  items={[
                    s.paused
                      ? {
                          label: m.sched_resume(),
                          ariaLabel: m.sched_resume_aria({ name: s.name }),
                          icon: Play,
                          onselect: () => togglePause(s),
                        }
                      : {
                          label: m.sched_pause(),
                          ariaLabel: m.sched_pause_aria({ name: s.name }),
                          icon: Pause,
                          onselect: () => togglePause(s),
                        },
                    {
                      label: m.sched_view_entries(),
                      ariaLabel: m.sched_view_entries_aria({ name: s.name }),
                      icon: ListFilter,
                      onselect: () => router.go(registerPath(scheduleAccountId(s), { scheduleId: s.id })),
                    },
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
                    <IconButton
                      icon={Pencil}
                      size="sm"
                      label={m.sched_edit_aria({ name: s.name })}
                      onclick={() => startEdit(s)}
                    />
                  {/snippet}
                </RowActions>
              </span>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</section>

<ScheduleDialog bind:open={formOpen} schedule={editing} />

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
  h2 {
    margin: var(--space-2) 0 0;
  }
  .late {
    color: var(--negative);
  }
  .name {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
