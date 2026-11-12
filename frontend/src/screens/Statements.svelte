<script lang="ts">
  import { untrack } from "svelte";
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import CreditCard from "@lucide/svelte/icons/credit-card";
  import Settings2 from "@lucide/svelte/icons/settings-2";
  import { CardService } from "$bindings";
  import type { PaymentView, StatementRowView, StatementsView, StatementView } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { addDays, monthLabel } from "$lib/cards";
  import { installmentLabel } from "$lib/installments";
  import { planDialog } from "$lib/planDialog.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { registerPath } from "$lib/register";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import ForecastActions from "$lib/components/ForecastActions.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import CardDaysDialog from "./CardDaysDialog.svelte";
  import PayStatementDialog from "./PayStatementDialog.svelte";

  let { accountId }: { accountId: number } = $props();

  const account = $derived(accountState.list.find((a) => a.id === accountId));

  let view = $state<StatementsView | null>(null);
  let missingCycle = $state(false);
  let error = $state("");
  let daysOpen = $state(false);
  // Rows of the statements the user opened, by closing month.
  let expanded = $state<Record<string, boolean>>({});
  let rows = $state<Record<string, StatementRowView[]>>({});
  // Payments linked to each opened statement, and the transfers suggested for one when the user asks.
  let payments = $state<Record<string, PaymentView[]>>({});
  let suggestions = $state<Record<string, PaymentView[] | undefined>>({});
  let payOpen = $state(false);
  let payFor = $state<StatementView | null>(null);

  // The service answers the days left; the date of "today" follows from it.
  const today = $derived(view ? addDays(view.open.end, -view.open.daysLeft) : "");

  async function load() {
    error = "";
    missingCycle = false;
    try {
      view = await CardService.Statements(accountId);
      expanded = {};
      rows = {};
      payments = {};
      suggestions = {};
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
    if (next && !rows[month]) await loadDetails(month);
  }

  async function loadDetails(month: string) {
    try {
      rows[month] = (await CardService.StatementRows(accountId, month)) ?? [];
      payments[month] = (await CardService.StatementPayments(accountId, month)) ?? [];
    } catch (e) {
      error = errorMessage(e);
    }
  }

  let refreshSeq = 0;

  /**
   * Reloads the overview and keeps the opened statements open, with fresh details. Everything is
   * fetched first and swapped in at once, and an older refresh that answers late is dropped: the
   * lists never blink empty, so a button the user is pressing is not replaced under the pointer.
   */
  async function refresh() {
    const seq = ++refreshSeq;
    const openMonths = Object.keys(expanded).filter((k) => expanded[k]);
    error = "";
    missingCycle = false;
    try {
      const next = await CardService.Statements(accountId);
      const months = [...new Set([next.open.month, ...openMonths])];
      const nextRows: typeof rows = {};
      const nextPayments: typeof payments = {};
      for (const month of months) {
        nextRows[month] = (await CardService.StatementRows(accountId, month)) ?? [];
        nextPayments[month] = (await CardService.StatementPayments(accountId, month)) ?? [];
      }
      if (seq !== refreshSeq) return;
      view = next;
      expanded = Object.fromEntries(months.map((month) => [month, true]));
      rows = nextRows;
      payments = nextPayments;
      suggestions = {};
    } catch (e) {
      if (seq !== refreshSeq) return;
      view = null;
      if (payloadOf(e)?.code === "card_cycle_missing") missingCycle = true;
      else error = errorMessage(e);
    }
  }

  function startPay(s: StatementView) {
    payFor = s;
    payOpen = true;
  }

  async function showSuggestions(month: string) {
    try {
      suggestions[month] = (await CardService.SuggestedPayments(accountId, month)) ?? [];
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function link(month: string, p: PaymentView) {
    try {
      await CardService.LinkPayment(accountId, month, p.transactionId);
      toasts.push({ title: m.cards_toast_linked(), tone: "success" });
      suggestions[month] = undefined;
      await refresh();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function unlink(p: PaymentView) {
    try {
      await CardService.UnlinkPayment(p.transactionId);
      toasts.push({ title: m.cards_toast_unlinked(), tone: "success" });
      await refresh();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  $effect(() => {
    void accountId;
    void quickEntry.saved; // an installment plan changed: read the faturas again
    untrack(() => refresh());
  });

  function daysLeft(s: StatementView): string {
    if (s.daysLeft <= 0) return m.cards_days_left_zero();
    if (s.daysLeft === 1) return m.cards_days_left_one();
    return m.cards_days_left_many({ count: String(s.daysLeft) });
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
      <span class="badges">
        <!-- One status per statement (Pomar "Um estado, um selo"): paid wins, then partly paid, then open, else due. -->
        {#if s.paymentState === "paid"}
          <span class="fp-badge fp-badge--positive" data-testid="payment-state-{s.month}">{m.cards_state_paid()}</span>
        {:else if s.paymentState === "partial"}
          <span class="fp-badge fp-badge--warning" data-testid="payment-state-{s.month}">{m.cards_state_partial()}</span>
        {:else if s.state === "open"}
          <span class="fp-badge fp-badge--accent">{m.cards_state_open()}</span>
        {:else}
          <span class="fp-badge fp-badge--warning">{m.cards_state_due()}</span>
        {/if}
        {#if s.paymentState === "partial"}
          <span class="fp-muted forecast" data-testid="remaining-{s.month}">{m.cards_remaining({ amount: formatBRL(s.remaining) })}</span>
        {:else if s.paymentState === "paid" && s.remaining < 0}
          <span class="fp-muted forecast" data-testid="remaining-{s.month}">{m.cards_credit({ amount: formatBRL(-s.remaining) })}</span>
        {/if}
      </span>
    </button>
    {#if s.bankClosing}
      <p class="fp-hint note">{m.cards_bank_closing({ date: formatDate(s.bankClosing) })}</p>
    {/if}
    {#if expanded[s.month]}
      <div class="tools">
        <Button variant="secondary" onclick={() => startPay(s)} aria-label={m.cards_pay_title({ month: monthLabel(s.month) })}>{m.cards_pay_button()}</Button>
        <Button variant="ghost" onclick={() => showSuggestions(s.month)}>{m.cards_payment_link()}</Button>
      </div>
      {#if suggestions[s.month]}
        <div class="pay-list" data-testid="suggestions-{s.month}">
          <h3 class="text-title-3">{m.cards_payment_suggest_title()}</h3>
          {#each suggestions[s.month] ?? [] as p (p.transactionId)}
            <div class="pay-row">
              <span class="fp-num">{formatDate(p.date)}</span>
              <span>{p.description}</span>
              <span class="fp-num fp-amount">{formatBRL(p.amount)}</span>
              <Button variant="secondary" onclick={() => link(s.month, p)} aria-label={m.cards_payment_link_aria({ date: formatDate(p.date) })}>{m.cards_payment_link_action()}</Button>
            </div>
          {:else}
            <p class="fp-muted">{m.cards_payment_suggest_empty()}</p>
          {/each}
        </div>
      {/if}
      {#if (payments[s.month] ?? []).length}
        <div class="pay-list" data-testid="payments-{s.month}">
          <h3 class="text-title-3">{m.cards_payments_title()}</h3>
          {#each payments[s.month] ?? [] as p (p.transactionId)}
            <div class="pay-row">
              <span class="fp-num">{formatDate(p.date)}</span>
              <span>{p.description}</span>
              <span class="fp-num fp-amount">{formatBRL(p.amount)}</span>
              <Button variant="ghost" onclick={() => unlink(p)} aria-label={m.cards_payment_unlink_aria({ date: formatDate(p.date) })}>{m.cards_payment_unlink()}</Button>
            </div>
          {/each}
        </div>
      {/if}
      <div class="rows" role="table" aria-label={monthLabel(s.month)}>
        {#each rows[s.month] ?? [] as r (r.transactionId)}
          <div class={["row", r.forecast && "is-forecast"]} role="row">
            <span role="cell" class="fp-num date">{formatDate(r.date)}</span>
            <span role="cell" class="desc">
              {r.payee || r.description}
              {#if r.forecast}<span class="fp-badge fp-badge--forecast">{m.cards_row_forecast()}</span>{/if}
              {#if r.installmentPlanId}
                <button type="button" class="fp-badge fp-badge--accent plan-badge" data-testid="plan-badge"
                  aria-label={r.installmentNo > 0 ? m.inst_badge_aria({ no: String(r.installmentNo), count: String(r.installmentCount) }) : m.inst_discount_badge_aria()}
                  onclick={() => planDialog.show(r.installmentPlanId)}>{r.installmentNo > 0 ? installmentLabel(r.installmentNo, r.installmentCount) : m.inst_discount_badge()}</button>
              {/if}
              {#if r.payment}<span class="fp-badge">{m.cards_row_payment()}</span>{/if}
            </span>
            <span role="cell" class="fp-num fp-amount amount">
              {r.amount === null ? m.cards_row_amount_unknown() : formatBRL(r.amount)}
            </span>
            {#if r.forecast && r.scheduleId}
              <span class="ract"><ForecastActions transactionId={r.transactionId} name={r.payee || r.description} date={r.date} amount={r.amount} onchanged={refresh} /></span>
            {/if}
          </div>
        {:else}
          <p class="fp-muted empty-rows">{m.cards_empty_open()}</p>
        {/each}
      </div>
    {/if}
  </article>
{/snippet}

<section class="screen">
  <header class="fp-page-head">
    <div class="title">
      <h1 class="text-title-2 fp-page-title">{account ? m.cards_title({ name: displayName(account) }) : m.nav_accounts()}</h1>
    </div>
    <span class="head-actions">
      <IconButton icon={ArrowLeft} label={m.register_back()} onclick={() => router.go(registerPath(accountId))} />
      {#if view}
        <Button variant="secondary" icon={Settings2} onclick={() => (daysOpen = true)}>{m.cards_edit_days_title()}</Button>
      {/if}
    </span>
  </header>

  {#if error}
    <p class="fp-hint fp-hint--error" role="alert">{error}</p>
  {/if}

  {#if missingCycle}
    <div class="fp-card center">
      <EmptyState
        icon={CreditCard}
        title={m.cards_missing_title()}
        text={m.error_card_cycle_missing()}
        actions={[{ label: m.cards_set_days(), variant: "primary", onclick: () => (daysOpen = true) }]}
      />
    </div>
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

<PayStatementDialog bind:open={payOpen} {accountId} statement={payFor} {today} onpaid={refresh} />

<CardDaysDialog bind:open={daysOpen} {accountId} closingDay={view?.closingDay ?? account?.closingDay ?? 0} dueDay={view?.dueDay ?? account?.dueDay ?? 0} onsaved={load} />

<style>
  .center {
    display: flex;
    justify-content: center;
  }
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .head-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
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
  .plan-badge {
    border: 0;
    cursor: pointer;
    font: inherit;
    font-size: 11.5px;
    font-weight: 700;
  }
  .badges {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 2px;
  }
  .tools {
    display: flex;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-4);
    border-top: 1px solid var(--line);
  }
  .pay-list {
    padding: var(--space-2) var(--space-4);
    border-top: 1px solid var(--line);
  }
  .pay-list h3 {
    margin: 0 0 var(--space-2);
  }
  .pay-row {
    display: grid;
    grid-template-columns: 90px 1fr auto auto;
    gap: var(--space-3);
    align-items: center;
    padding: 4px 0;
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
  .ract {
    grid-column: 2 / -1;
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
