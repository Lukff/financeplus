<script lang="ts">
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import CreditCard from "@lucide/svelte/icons/credit-card";
  import Settings2 from "@lucide/svelte/icons/settings-2";
  import { CardService } from "$bindings";
  import type { StatementRowView, StatementsView, StatementView } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { registerPath } from "$lib/register";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import CardDaysDialog from "./CardDaysDialog.svelte";

  let { accountId }: { accountId: number } = $props();

  const account = $derived(accountState.list.find((a) => a.id === accountId));

  let view = $state<StatementsView | null>(null);
  let missingCycle = $state(false);
  let error = $state("");
  let daysOpen = $state(false);
  // Rows of the statements the user opened, by closing month.
  let expanded = $state<Record<string, boolean>>({});
  let rows = $state<Record<string, StatementRowView[]>>({});

  async function load() {
    error = "";
    missingCycle = false;
    try {
      view = await CardService.Statements(accountId);
      expanded = {};
      rows = {};
      // The open statement starts expanded: it is what the user came to see.
      await toggle(view.open.month, true);
    } catch (e) {
      view = null;
      if (payloadOf(e)?.code === "card_cycle_missing") missingCycle = true;
      else error = errorMessage(e);
    }
  }

  async function toggle(month: string, force?: boolean) {
    const next = force ?? !expanded[month];
    expanded[month] = next;
    if (next && !rows[month]) {
      try {
        rows[month] = (await CardService.StatementRows(accountId, month)) ?? [];
      } catch (e) {
        error = errorMessage(e);
      }
    }
  }

  $effect(() => {
    void accountId;
    load();
  });

  function daysLeft(s: StatementView): string {
    if (s.daysLeft <= 0) return m.cards_days_left_zero();
    if (s.daysLeft === 1) return m.cards_days_left_one();
    return m.cards_days_left_many({ count: String(s.daysLeft) });
  }

  function monthLabel(month: string): string {
    const [y, mo] = month.split("-").map(Number);
    return new Intl.DateTimeFormat("pt-BR", { month: "long", year: "numeric" }).format(new Date(y, mo - 1, 1));
  }
</script>

{#snippet statement(s: StatementView, kind: "open" | "future" | "closed")}
  <article class={["card", kind]} data-testid="statement-{s.month}" data-state={s.state}>
    <button type="button" class="card-head" aria-expanded={!!expanded[s.month]} onclick={() => toggle(s.month)}>
      {#if expanded[s.month]}<ChevronDown class="fp-ico" aria-hidden="true" />{:else}<ChevronRight class="fp-ico" aria-hidden="true" />{/if}
      <span class="card-title">
        <strong>{monthLabel(s.month)}</strong>
        <span class="fp-muted">{m.cards_period({ start: formatDate(s.start), end: formatDate(s.end) })}</span>
      </span>
      <span class="card-dates fp-muted">
        {m.cards_closes_on({ date: formatDate(s.end) })} · {m.cards_due_on({ date: formatDate(s.due) })}
        {#if kind === "open"}· {daysLeft(s)}{/if}
      </span>
      <span class="card-total">
        <strong class="fp-amount fp-num" data-testid="statement-total-{s.month}">{formatBRL(s.total)}</strong>
        {#if s.forecastCount > 0}
          <span class="fp-muted forecast">{m.cards_forecast_line({ amount: formatBRL(s.forecast) })}</span>
        {/if}
        {#if s.forecastUnknown > 0}
          <span class="fp-muted forecast">{m.cards_forecast_unknown({ count: String(s.forecastUnknown) })}</span>
        {/if}
      </span>
      <span class={["fp-badge", s.state === "open" ? "fp-badge--accent" : ""]}>
        {s.state === "open" ? m.cards_state_open() : m.cards_state_closed()}
      </span>
    </button>
    {#if s.bankClosing}
      <p class="fp-hint note">{m.cards_bank_closing({ date: formatDate(s.bankClosing) })}</p>
    {/if}
    {#if expanded[s.month]}
      <div class="rows" role="table" aria-label={monthLabel(s.month)}>
        {#each rows[s.month] ?? [] as r (r.transactionId)}
          <div class={["row", r.forecast && "is-forecast"]} role="row">
            <span role="cell" class="fp-num date">{formatDate(r.date)}</span>
            <span role="cell" class="desc">
              {r.payee || r.description}
              {#if r.forecast}<span class="fp-badge fp-badge--forecast">{m.cards_row_forecast()}</span>{/if}
              {#if r.payment}<span class="fp-badge">{m.cards_row_payment()}</span>{/if}
            </span>
            <span role="cell" class="fp-num fp-amount amount">
              {r.amount === null ? m.cards_row_amount_unknown() : formatBRL(r.amount)}
            </span>
          </div>
        {:else}
          <p class="fp-muted empty-rows">{m.cards_empty_open()}</p>
        {/each}
      </div>
    {/if}
  </article>
{/snippet}

<section class="screen">
  <header>
    <div class="title">
      <IconButton icon={ArrowLeft} label={m.register_back()} onclick={() => router.go(registerPath(accountId))} />
      <h1 class="text-title-2">{account ? m.cards_title({ name: displayName(account) }) : m.nav_accounts()}</h1>
    </div>
    {#if view}
      <Button variant="secondary" icon={Settings2} onclick={() => (daysOpen = true)}>{m.cards_edit_days_title()}</Button>
    {/if}
  </header>

  {#if error}
    <p class="fp-hint fp-hint--error" role="alert">{error}</p>
  {/if}

  {#if missingCycle}
    <EmptyState
      icon={CreditCard}
      title={m.cards_missing_title()}
      text={m.error_card_cycle_missing()}
      actions={[{ label: m.cards_set_days(), variant: "primary", onclick: () => (daysOpen = true) }]}
    />
  {:else if view}
    <div class="lists">
      <h2 class="text-title-3">{m.cards_open_title()}</h2>
      {@render statement(view.open, "open")}

      <h2 class="text-title-3">{m.cards_future_title()}</h2>
      {#each view.future as s (s.month)}
        {@render statement(s, "future")}
      {:else}
        <p class="fp-muted">{m.cards_empty_future()}</p>
      {/each}

      <h2 class="text-title-3">{m.cards_closed_title()}</h2>
      {#each view.closed as s (s.month)}
        {@render statement(s, "closed")}
      {:else}
        <p class="fp-muted">{m.cards_empty_closed()}</p>
      {/each}
    </div>
  {/if}
</section>

<CardDaysDialog bind:open={daysOpen} {accountId} closingDay={view?.closingDay ?? account?.closingDay ?? 0} dueDay={view?.dueDay ?? account?.dueDay ?? 0} onsaved={load} />

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    flex-wrap: wrap;
  }
  .title {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }
  .lists {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .lists h2 {
    margin: var(--space-3) 0 0;
  }
  .card {
    border: 1px solid var(--line);
    border-radius: var(--radius-md);
    background: var(--surface);
  }
  .card.open {
    border-color: var(--accent);
  }
  .card-head {
    display: grid;
    grid-template-columns: auto 1fr auto auto auto;
    align-items: center;
    gap: var(--space-3);
    width: 100%;
    padding: var(--space-3) var(--space-4);
    border: 0;
    background: transparent;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .card-title {
    display: flex;
    flex-direction: column;
  }
  .card-total {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
  }
  .forecast {
    font-size: 12px;
  }
  .note {
    margin: 0 var(--space-4) var(--space-3);
  }
  .rows {
    border-top: 1px solid var(--line);
    padding: var(--space-2) var(--space-4);
  }
  .row {
    display: grid;
    grid-template-columns: 90px 1fr auto;
    gap: var(--space-3);
    padding: 6px 0;
    border-bottom: 1px solid var(--line);
  }
  .row:last-child {
    border-bottom: 0;
  }
  .row.is-forecast {
    color: var(--ink-muted);
  }
  .desc {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }
  .amount {
    text-align: right;
  }
  .empty-rows {
    margin: var(--space-2) 0;
  }
  @media (max-width: 720px) {
    .card-head {
      grid-template-columns: auto 1fr auto;
    }
    .card-dates {
      display: none;
    }
  }
</style>
