<script lang="ts">
  import DateInput from "$lib/components/DateInput.svelte";
  import { untrack } from "svelte";
  import { ReconcileService } from "$bindings";
  import type { ReconcileSession } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatCount, formatDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import {
    canFinish,
    difference,
    differenceKind,
    initialMarked,
    markedTotal,
    signedBalance,
    toggleMark,
  } from "$lib/reconcile";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import Amount from "$lib/components/Amount.svelte";

  interface Props {
    open: boolean;
    accountId: number;
    accountName: string;
    currency?: string;
    onfinished?: () => void;
  }

  let { open = $bindable(), accountId, accountName, currency = ledgerState.currency, onfinished }: Props = $props();

  const uid = $props.id();

  function today(): string {
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  let step = $state<"form" | "pick">("form");
  let statementDate = $state(today());
  let balanceDigits = $state<number | null>(null);
  let negative = $state(false);
  let formError = $state("");
  let loading = $state(false);
  let session = $state.raw<ReconcileSession | null>(null);
  let marked = $state.raw<ReadonlySet<number>>(new Set());
  let finishError = $state("");
  let finishing = $state(false);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      step = "form";
      statementDate = today();
      balanceDigits = null;
      negative = false;
      formError = finishError = "";
      session = null;
      marked = new Set();
    });
  });

  const statementBalance = $derived(signedBalance(balanceDigits, negative));
  const candidates = $derived(session?.candidates ?? []);
  const markedSum = $derived(markedTotal(candidates, marked));
  const diff = $derived(session ? difference(session.statementBalance, session.reconciledBalance, markedSum) : 0);
  const kind = $derived(differenceKind(diff));

  async function start() {
    formError = "";
    if (statementBalance === null) {
      formError = m.error_amount_not_positive();
      return;
    }
    if (!statementDate) {
      formError = m.error_invalid_date();
      return;
    }
    loading = true;
    try {
      const result = await ReconcileService.Start(accountId, statementDate, statementBalance);
      session = result;
      marked = initialMarked(result.candidates ?? []);
      finishError = "";
      step = "pick";
    } catch (error) {
      formError = errorMessage(error);
    } finally {
      loading = false;
    }
  }

  async function finish() {
    if (!session || !canFinish(diff) || finishing) return;
    finishing = true;
    finishError = "";
    try {
      const result = await ReconcileService.Finish(accountId, session.statementDate, session.statementBalance, [
        ...marked,
      ]);
      toasts.push({
        title: m.reconcile_done(),
        detail:
          result.reconciled === 1
            ? m.reconcile_done_detail_one()
            : m.reconcile_done_detail({ count: formatCount(result.reconciled) }),
        tone: "success",
      });
      open = false;
      onfinished?.();
    } catch (error) {
      finishError = errorMessage(error);
    } finally {
      finishing = false;
    }
  }

  const allMarked = $derived(candidates.length > 0 && marked.size === candidates.length);

  function toggleAll() {
    marked = allMarked ? new Set() : new Set(candidates.map((c) => c.splitId));
  }

  const label = (description: string) => description || m.register_untitled();
</script>

<Dialog bind:open xwide title={m.reconcile_title({ name: accountName })} hideActions>
  {#if step === "form"}
    <form
      class="form"
      onsubmit={(event) => {
        event.preventDefault();
        start();
      }}
    >
      <p class="fp-dialog-body">{m.reconcile_intro()}</p>
      <div class="fp-field">
        <label class="fp-label" for="rec-date-{uid}">{m.reconcile_date()}</label>
        <DateInput id="rec-date-{uid}" bind:value={statementDate} />
      </div>
      <MoneyInput label={m.reconcile_balance()} {currency} bind:value={balanceDigits} error={formError} autofocus />
      <label class="fp-check"><input type="checkbox" bind:checked={negative} />{m.reconcile_negative()}</label>
      <div class="fp-dialog-actions">
        <Button variant="quiet" onclick={() => (open = false)}>{m.reconcile_cancel()}</Button>
        <Button type="submit" variant="primary" disabled={loading}>{m.reconcile_continue()}</Button>
      </div>
    </form>
  {:else if session}
    <div class="pick">
      <p class="fp-dialog-body">
        {m.reconcile_pick_hint()}
        {#if session.lastReconcileDate}<span class="fp-muted"
            >{m.reconcile_last({ date: formatDate(session.lastReconcileDate) })}</span
          >{/if}
      </p>

      <dl class="sum" data-testid="reconcile-summary">
        <div>
          <dt>{m.reconcile_sum_statement()} · {formatDate(session.statementDate)}</dt>
          <dd><Amount value={session.statementBalance} {currency} data-testid="reconcile-statement" /></dd>
        </div>
        <div>
          <dt>{m.reconcile_sum_reconciled()}</dt>
          <dd><Amount value={session.reconciledBalance} {currency} data-testid="reconcile-reconciled" /></dd>
        </div>
        <div>
          <dt>{m.reconcile_sum_marked({ count: formatCount(marked.size) })}</dt>
          <dd><Amount value={markedSum} {currency} data-testid="reconcile-marked" /></dd>
        </div>
        <div class={["diff", kind]}>
          <dt>{m.reconcile_sum_difference()}</dt>
          <dd><Amount value={diff} {currency} data-testid="reconcile-difference" /></dd>
        </div>
      </dl>
      <p class={["status", kind]} role="status" data-testid="reconcile-status">
        {#if kind === "zero"}
          {m.reconcile_diff_zero()}
        {:else if kind === "missing"}
          {m.reconcile_diff_missing({ amount: formatBRL(Math.abs(diff), { currency }) })}
        {:else}
          {m.reconcile_diff_excess({ amount: formatBRL(Math.abs(diff), { currency }) })}
        {/if}
      </p>

      {#if candidates.length === 0}
        <p class="fp-muted">{m.reconcile_empty()}</p>
      {:else}
        <div class="toolbar">
          <Button variant="quiet" size="sm" onclick={toggleAll}
            >{allMarked ? m.reconcile_clear_all() : m.reconcile_select_all()}</Button
          >
        </div>
        <div class="lines fp-card fp-table-card" role="group" aria-label={m.reconcile_list_label()}>
          <div class="fp-tr fp-tr--head head" aria-hidden="true">
            <span></span>
            <span>{m.reconcile_col_date()}</span>
            <span>{m.reconcile_col_description()}</span>
            <span class="fp-num">{m.reconcile_col_amount()}</span>
          </div>
          {#each candidates as c (c.splitId)}
            <label class={["fp-tr fp-tr--body item", marked.has(c.splitId) && "fp-tr--selected"]}>
              <input
                type="checkbox"
                aria-label={m.reconcile_check_aria({ description: label(c.description) })}
                checked={marked.has(c.splitId)}
                onchange={() => (marked = toggleMark(marked, c.splitId))}
              />
              <span class="fp-tnum">{formatDate(c.date)}</span>
              <span class="desc">
                <span class="dtext">{label(c.description)}</span>
                {#if c.payeeName}<span class="fp-muted payee">{c.payeeName}</span>{/if}
              </span>
              <span class={["fp-num fp-amount", c.amount > 0 && "fp-amount--income"]}
                >{formatBRL(c.amount, { currency, symbol: false, sign: true })}</span
              >
            </label>
          {/each}
        </div>
      {/if}

      {#if finishError}<p class="fp-hint fp-hint--error" role="alert">{finishError}</p>{/if}

      <div class="fp-dialog-actions">
        <Button variant="quiet" onclick={() => (step = "form")}>{m.reconcile_back()}</Button>
        <Button variant="primary" disabled={!canFinish(diff) || finishing} onclick={finish}
          >{m.reconcile_finish()}</Button
        >
      </div>
    </div>
  {/if}
</Dialog>

<style>
  .form,
  .pick {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .sum {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--space-3);
    margin: 0;
  }
  .sum div {
    background: var(--surface-sunken);
    border-radius: var(--radius-lg);
    padding: var(--space-2) var(--space-3);
  }
  dt {
    font-size: 0.71875rem;
    font-weight: 700;
    color: var(--ink-muted);
  }
  dd {
    margin: 2px 0 0;
    font-size: 1rem;
  }
  .diff.zero {
    background: var(--positive-soft);
  }
  .diff.zero dd {
    color: var(--positive);
  }
  .diff.missing,
  .diff.excess {
    background: var(--warning-soft);
  }
  .status {
    margin: 0;
    font-size: 0.8125rem;
    font-weight: 700;
  }
  .status.zero {
    color: var(--positive);
  }
  .status.missing,
  .status.excess {
    color: var(--warning);
  }
  .toolbar {
    display: flex;
    justify-content: flex-end;
  }
  .lines {
    --cols: 28px 5.75rem minmax(0, 1fr) 7.5rem;
    max-height: 320px;
    overflow: auto;
  }
  .head {
    position: sticky;
    top: 0;
    z-index: 1;
  }
  .item {
    cursor: pointer;
  }
  .item:hover {
    background: var(--surface-sunken);
  }
  .desc {
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    min-width: 0;
  }
  .dtext,
  .payee {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .payee {
    font-size: 0.78125rem;
  }
</style>
