<script lang="ts">
  import DateInput from "$lib/components/DateInput.svelte";
  import { InstallmentService } from "$bindings";
  import type { PlanView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";

  interface Props {
    open: boolean;
    plan: PlanView;
    onchanged?: () => void;
  }

  let { open = $bindable(), plan, onchanged }: Props = $props();

  const pending = $derived((plan.installments ?? []).filter((i) => i.forecast));
  let picked = $state<number[]>([]);
  let date = $state("");
  let discount = $state<number | null>(null);
  let error = $state("");

  function isoToday(): string {
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  // The bank takes the last installments first, so they are the suggestion.
  $effect(() => {
    if (!open) return;
    picked = [];
    date = isoToday();
    discount = null;
    error = "";
  });

  const sum = $derived(pending.filter((i) => picked.includes(i.no)).reduce((s, i) => s + i.amount, 0));

  function toggle(no: number) {
    picked = picked.includes(no) ? picked.filter((n) => n !== no) : [...picked, no];
  }

  async function confirm() {
    error = "";
    try {
      await InstallmentService.Anticipate({ planId: plan.id, numbers: picked, date, discount: discount ?? 0 });
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog bind:open title={m.inst_ant_title()} description={m.inst_ant_note()} confirmLabel={m.inst_ant_confirm()} confirmDisabled={picked.length === 0 || !date} onconfirm={confirm}>
  {#if pending.length === 0}
    <p class="fp-muted">{m.inst_ant_none()}</p>
  {:else}
    <fieldset class="picks">
      <legend class="fp-label">{m.inst_ant_pick()}</legend>
      {#each pending as it (it.no)}
        <label class="fp-check">
          <input type="checkbox" checked={picked.includes(it.no)} onchange={() => toggle(it.no)} />
          {it.no}/{plan.count} · {formatDate(it.date)} · {formatBRL(it.amount)}
        </label>
      {/each}
    </fieldset>
    <p class="fp-hint" data-testid="ant-sum">{m.inst_ant_sum({ amount: formatBRL(sum) })}</p>
    <div class="row">
      <div class="fp-field">
        <label class="fp-label" for="ant-date">{m.inst_ant_date()}</label>
        <DateInput id="ant-date" bind:value={date} />
      </div>
      <MoneyInput label={m.inst_ant_discount()} hint={m.inst_ant_discount_hint()} bind:value={discount} />
    </div>
  {/if}
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<style>
  .picks {
    border: 0;
    padding: 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .row {
    display: grid;
    grid-template-columns: 180px 1fr;
    gap: var(--space-4);
    align-items: start;
  }
</style>
