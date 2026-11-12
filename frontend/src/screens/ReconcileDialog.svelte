<script lang="ts">
  import { untrack } from "svelte";
  import X from "@lucide/svelte/icons/x";
  import { ReconcileService } from "$bindings";
  import type { ReconcileSession } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatCount, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { canFinish, difference, differenceKind, initialMarked, markedTotal, signedBalance, toggleMark } from "$lib/reconcile";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import Amount from "$lib/components/Amount.svelte";

  interface Props {
    open: boolean;
    accountId: number;
    accountName: string;
    /** Called after the reconciliation was saved, so the register can reload. */
    onfinished: () => void;
  }

  let { open = $bindable(), accountId, accountName, onfinished }: Props = $props();

  const uid = $props.id();

  function today(): string {
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  // Step 1 asks for the statement; step 2 is the checklist.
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
      const result = await ReconcileService.Finish(accountId, session.statementDate, session.statementBalance, [...marked]);
      toasts.push({
        title: m.reconcile_done(),
        detail: result.reconciled === 1 ? m.reconcile_done_detail_one() : m.reconcile_done_detail({ count: formatCount(result.reconciled) }),
        tone: "success",
      });
      open = false;
      onfinished();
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
  {#snippet headerEnd()}
    <IconButton icon={X} size="sm" label={m.reconcile_cancel()} shortcut="Esc" onclick={() => (open = false)} />
  {/snippet}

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
        <div class="fp-control"><input id="rec-date-{uid}" class="fp-input" type="date" bind:value={statementDate} /></div>
      </div>
      <MoneyInput label={m.reconcile_balance()} bind:value={balanceDigits} error={formError} autofocus />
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
        {#if session.lastReconcileDate}<span class="fp-muted">{m.reconcile_last({ date: formatDate(session.lastReconcileDate) })}</span>{/if}
      </p>

      <dl class="sum" data-testid="reconcile-summary">
        <div>
          <dt>{m.reconcile_sum_statement()} · {formatDate(session.statementDate)}</dt>
          <dd><Amount value={session.statementBalance} data-testid="reconcile-statement" /></dd>
        </div>
        <div>
          <dt>{m.reconcile_sum_reconciled()}</dt>
          <dd><Amount value={session.reconciledBalance} data-testid="reconcile-reconciled" /></dd>
        </div>
        <div>
          <dt>{m.reconcile_sum_marked({ count: formatCount(marked.size) })}</dt>
          <dd><Amount value={markedSum} data-testid="reconcile-marked" /></dd>
        </div>
        <div class={["diff", kind]}>
          <dt>{m.reconcile_sum_difference()}</dt>
          <dd><Amount value={diff} data-testid="reconcile-difference" /></dd>
        </div>
      </dl>
      <p class={["status", kind]} role="status" data-testid="reconcile-status">
        {#if kind === "zero"}
          {m.reconcile_diff_zero()}
        {:else if kind === "missing"}
          {m.reconcile_diff_missing({ amount: formatBRL(Math.abs(diff)) })}
        {:else}
          {m.reconcile_diff_excess({ amount: formatBRL(Math.abs(diff)) })}
        {/if}
      </p>

      {#if candidates.length === 0}
        <p class="fp-muted">{m.reconcile_empty()}</p>
      {:else}
        <div class="toolbar">
          <Button variant="quiet" size="sm" onclick={toggleAll}>{allMarked ? m.reconcile_clear_all() : m.reconcile_select_all()}</Button>
        </div>
        <div class="list fp-card" role="group" aria-label={m.reconcile_list_label()}>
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
              <span class={["fp-num fp-amount", c.amount > 0 && "fp-amount--income"]}>{formatBRL(c.amount, { symbol: false, sign: true })}</span>
            </label>
          {/each}
        </div>
      {/if}

      {#if finishError}<p class="fp-hint fp-hint--error" role="alert">{finishError}</p>{/if}

      <div class="fp-dialog-actions">
        <Button variant="quiet" onclick={() => (step = "form")}>{m.reconcile_back()}</Button>
        <Button variant="primary" disabled={!canFinish(diff) || finishing} onclick={finish}>{m.reconcile_finish()}</Button>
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
    font-size: 11.5px;
    font-weight: 700;
    color: var(--ink-muted);
  }
  dd {
    margin: 2px 0 0;
    font-size: 16px;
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
    font-size: 13px;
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
  .list {
    --cols: 28px 92px minmax(0, 1fr) 120px;
    max-height: 320px;
    overflow: auto;
    padding: 0;
  }
  .head {
    position: sticky;
    top: 0;
    z-index: 1;
    background: var(--surface);
    border-bottom: 1px solid var(--line);
    border-radius: 0;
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
    font-size: 12.5px;
  }
  @media (max-width: 640px) {
    .sum {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
