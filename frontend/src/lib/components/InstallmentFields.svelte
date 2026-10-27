<script lang="ts">
  import { InstallmentService } from "$bindings";
  import type { InstallmentRowView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { MAX_INSTALLMENTS, MIN_INSTALLMENTS, totalFor, type AmountMode } from "$lib/installments";
  import { monthLabel } from "$lib/cards";
  import { m } from "$lib/paraglide/messages";
  import Select from "$lib/components/Select.svelte";

  interface Props {
    cardId: number;
    /** The purchase date, YYYY-MM-DD. */
    date: string;
    /** What the user typed in the amount field, in centavos. */
    amount: number | null;
    on?: boolean;
    count?: number;
    mode?: AmountMode;
  }

  let { cardId, date, amount, on = $bindable(false), count = $bindable(3), mode = $bindable("total") }: Props = $props();

  const total = $derived(totalFor(mode, amount, count));
  const counts = Array.from({ length: MAX_INSTALLMENTS - MIN_INSTALLMENTS + 1 }, (_, i) => {
    const n = i + MIN_INSTALLMENTS;
    return { value: n, label: `${n}x` };
  });

  let rows = $state<InstallmentRowView[]>([]);
  let error = $state("");

  // The table follows what the user types, a moment after the last keystroke.
  $effect(() => {
    const wanted = { cardId, purchaseDate: date, count, total, description: "x", payeeId: null, payeeName: "", tagIds: [], expenseId: 0 };
    if (!on || total <= 0) {
      rows = [];
      error = "";
      return;
    }
    const timer = setTimeout(() => {
      InstallmentService.Preview(wanted).then(
        (r) => {
          rows = r ?? [];
          error = "";
        },
        (e) => {
          rows = [];
          error = errorMessage(e);
        },
      );
    }, 150);
    return () => clearTimeout(timer);
  });
</script>

<div class="inst">
  <label class="fp-check"><input type="checkbox" bind:checked={on} />{m.inst_toggle()}</label>

  {#if on}
    <div class="grid">
      <Select label={m.inst_count()} options={counts} bind:value={count} id="inst-count" />
      <div class="fp-field">
        <span class="fp-label" id="inst-mode-label">{m.inst_mode_label()}</span>
        <div class="fp-segment" role="group" aria-labelledby="inst-mode-label">
          <button type="button" aria-pressed={mode === "total"} onclick={() => (mode = "total")}>{m.inst_mode_total()}</button>
          <button type="button" aria-pressed={mode === "each"} onclick={() => (mode = "each")}>{m.inst_mode_each()}</button>
        </div>
      </div>
    </div>

    {#if error}
      <p class="fp-hint fp-hint--error" role="alert">{error}</p>
    {:else if rows.length}
      <p class="fp-hint" data-testid="inst-total">{m.inst_total_line({ amount: formatBRL(total) })}</p>
      <table class="table" aria-label={m.inst_preview_title()} data-testid="inst-preview">
        <thead>
          <tr>
            <th>{m.inst_col_no()}</th>
            <th>{m.inst_col_date()}</th>
            <th>{m.inst_col_month()}</th>
            <th class="fp-num">{m.inst_col_amount()}</th>
            <th>{m.inst_col_state()}</th>
          </tr>
        </thead>
        <tbody>
          {#each rows as r (r.no)}
            <tr>
              <td>{r.no}/{count}</td>
              <td class="fp-tnum">{formatDate(r.date)}</td>
              <td>{monthLabel(r.month)}</td>
              <td class="fp-num fp-amount">{formatBRL(r.amount)}</td>
              <td>
                {#if r.forecast}<span class="fp-badge fp-badge--forecast">{m.inst_state_forecast()}</span>{:else}<span class="fp-badge">{m.inst_state_posted()}</span>{/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  {/if}
</div>

<style>
  .inst {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .grid {
    display: grid;
    grid-template-columns: 140px 1fr;
    gap: var(--space-4);
    align-items: end;
  }
  .table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }
  .table th,
  .table td {
    text-align: left;
    padding: 4px var(--space-2);
    border-bottom: 1px solid var(--line);
  }
  .table th.fp-num,
  .table td.fp-num {
    text-align: right;
  }
  .table th {
    font-weight: 700;
    color: var(--ink-muted);
  }
</style>
