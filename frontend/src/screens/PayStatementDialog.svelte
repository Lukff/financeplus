<script lang="ts">
  import { CardService } from "$bindings";
  import type { StatementView } from "$bindings";
  import { pathLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { monthLabel } from "$lib/cards";
  import { errorMessage } from "$lib/errors";
  import { formatBRL } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import Select from "$lib/components/Select.svelte";

  interface Props {
    open: boolean;
    accountId: number;
    statement: StatementView | null;
    /** Today, YYYY-MM-DD: a due date already past is replaced by it as the default payment date. */
    today: string;
    onpaid?: () => void;
  }

  let { open = $bindable(), accountId, statement, today, onpaid }: Props = $props();

  // The bank account used last for this card is remembered on this computer (a convenience only).
  const rememberKey = (id: number) => `financeplus.payFrom.${id}`;

  let fromId = $state(0);
  let date = $state("");
  let amount = $state<number | null>(null);
  let error = $state("");

  const sources = $derived(accountState.list.filter((a) => a.type === "asset" && !a.placeholder && !a.closed && !a.hidden));
  const options = $derived(sources.map((a) => ({ value: a.id, label: pathLabel(accountState.list, a.id) })));
  const remaining = $derived(statement ? Math.max(statement.remaining, 0) : 0);
  const over = $derived(amount !== null && statement !== null && amount > Math.max(statement.remaining, 0));

  $effect(() => {
    if (!open || !statement) return;
    error = "";
    date = statement.due < today ? today : statement.due;
    amount = remaining > 0 ? remaining : null;
    let remembered = 0;
    try {
      remembered = Number(localStorage.getItem(rememberKey(accountId)) ?? 0);
    } catch {
      // No storage: the first account is the default.
    }
    fromId = sources.some((a) => a.id === remembered) ? remembered : (sources[0]?.id ?? 0);
  });

  async function pay() {
    if (!statement || amount === null) return false;
    error = "";
    try {
      await CardService.Pay({
        cardId: accountId,
        month: statement.month,
        fromId,
        date,
        amount,
        description: m.cards_pay_description({ month: monthLabel(statement.month) }),
      });
      try {
        localStorage.setItem(rememberKey(accountId), String(fromId));
      } catch {
        // Not remembering is fine.
      }
      await accountState.refresh();
      toasts.push({ title: m.cards_toast_paid({ amount: formatBRL(amount) }), tone: "success" });
      onpaid?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.cards_pay_title({ month: statement ? monthLabel(statement.month) : "" })}
  confirmLabel={m.cards_pay_confirm()}
  confirmDisabled={!amount || !fromId || !date}
  onconfirm={pay}
>
  {#if options.length === 0}
    <p class="fp-hint">{m.cards_pay_no_account()}</p>
  {:else}
    <Select label={m.cards_pay_from()} options={options} bind:value={fromId} />
    <div class="row">
      <MoneyInput label={m.cards_pay_amount()} bind:value={amount} autofocus />
      <div class="fp-field">
        <label class="fp-label" for="pay-date">{m.cards_pay_date()}</label>
        <div class="fp-control"><input id="pay-date" class="fp-input" type="date" bind:value={date} /></div>
      </div>
    </div>
    {#if statement && statement.remaining > 0}
      <p class="fp-hint">{m.cards_remaining({ amount: formatBRL(statement.remaining) })}</p>
    {/if}
    {#if over}<p class="fp-hint" role="status">{m.cards_pay_over()}</p>{/if}
  {/if}
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<style>
  .row {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: var(--space-4);
    align-items: start;
  }
</style>
