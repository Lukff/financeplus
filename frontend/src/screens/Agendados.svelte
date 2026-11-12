<script lang="ts">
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
  import { router } from "$lib/router.svelte";
  import { suggestionState, SUGGESTIONS_PATH } from "$lib/suggestions.svelte";
  import type { Rule } from "$lib/recurrence";
  import { describeRule, type Adjust } from "$lib/schedule";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ForecastActions from "$lib/components/ForecastActions.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import ScheduleDialog from "./ScheduleDialog.svelte";
  import ScheduleSuggestions from "./ScheduleSuggestions.svelte";

  let schedules = $state<ScheduleView[]>([]);
  let due = $state<DueView[]>([]);
  let loaded = $state(false);
  let error = $state("");
  let formOpen = $state(false);
  let editing = $state.raw<ScheduleView | null>(null);
  let pauseOpen = $state(false);
  let deleteOpen = $state(false);
  let target = $state.raw<ScheduleView | null>(null);

  // The tab lives in the URL (`#/agendados?aba=sugestoes`) so a toast can link straight to it.
  const tab = $derived(new URLSearchParams(router.path.split("?")[1] ?? "").get("aba") === "sugestoes" ? "suggestions" : "list");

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
</script>

<section class="screen">
  <header>
    <h1 class="text-title-1">{m.sched_title()}</h1>
    <Button variant="primary" icon={Plus} onclick={startNew}>{m.sched_new()}</Button>
  </header>

  <div class="fp-tabs" role="tablist" aria-label={m.sched_tabs_label()}>
    <button type="button" class="fp-tab" role="tab" id="sched-tab-list" aria-selected={tab === "list"} onclick={() => router.go("/agendados")}>{m.sched_tab_list()}</button>
    <button type="button" class="fp-tab" role="tab" id="sched-tab-suggestions" aria-selected={tab === "suggestions"} onclick={() => router.go(SUGGESTIONS_PATH)}>
      {suggestionState.count > 0 ? m.sched_tab_suggestions_n({ count: String(suggestionState.count) }) : m.sched_tab_suggestions()}
    </button>
  </div>

  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if tab === "suggestions"}
    <ScheduleSuggestions oncount={(n) => suggestionState.set(n)} />
  {:else if loaded && schedules.length === 0}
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
        <ul class="list">
          {#each due as d (d.transactionId)}
            <li data-testid="due-row" class={[d.overdue && "overdue"]}>
              <span class="fp-tnum date">{formatDate(d.date)}</span>
              <span class="what">
                {d.payee || d.description}
                {#if d.overdue}<span class="fp-badge fp-badge--negative" data-testid="overdue-badge">{m.sched_overdue()}</span>{/if}
              </span>
              <span class="fp-num fp-amount">{dueAmount(d)}</span>
              <ForecastActions
                transactionId={d.transactionId}
                name={d.payee || d.description}
                date={d.date}
                amount={d.unknown ? null : d.amount}
                estimate={d.estimate}
                onchanged={load}
              />
            </li>
          {/each}
        </ul>
      {/if}
    </div>

    <div class="fp-card block" data-testid="sched-list">
      <h2 class="text-title-3">{m.sched_list_title()}</h2>
      <ul class="list">
        {#each schedules as s (s.id)}
          <li data-testid="schedule-row" class={[s.paused && "paused"]}>
            <span class="what">
              <strong>{s.name}</strong>
              <span class="fp-muted">{describeRule(s.rule as unknown as Rule, s.adjust as Adjust)}</span>
            </span>
            <span class="fp-muted">{s.nextDate ? m.sched_next({ date: formatDate(s.nextDate) }) : m.sched_no_next()}</span>
            <span class="fp-num fp-amount">{amountText(s)}</span>
            <span class="badges">
              {#if s.paused}<span class="fp-badge">{m.sched_paused()}</span>{/if}
              {#if s.overdue > 0}<span class="fp-badge fp-badge--negative">{m.sched_overdue_count({ count: String(s.overdue) })}</span>{/if}
            </span>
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
          </li>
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
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  header h1,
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
  .list li {
    display: grid;
    grid-template-columns: 90px 1fr auto auto;
    gap: var(--space-3);
    align-items: center;
    padding: 8px 0;
    border-top: 1px solid var(--line);
  }
  [data-testid="sched-list"] .list li {
    grid-template-columns: 1fr auto auto auto auto;
  }
  .list li.overdue {
    background: var(--negative-soft);
  }
  .list li.paused {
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
    flex-wrap: wrap;
  }
  .badges {
    display: inline-flex;
    gap: var(--space-2);
    align-items: center;
  }
  @media (max-width: 860px) {
    .list li,
    [data-testid="sched-list"] .list li {
      grid-template-columns: 1fr auto;
    }
  }
</style>
