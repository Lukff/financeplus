<script lang="ts">
  import { tick } from "svelte";
  import Info from "@lucide/svelte/icons/info";
  import type { AccountView, OpeningBalanceView } from "$bindings";
  import { AccountService } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { balanceAfter, defaultOpeningDate, previewParts, fromNatural, openingChange, toNatural, todayISO, type OpeningDirection } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import OpeningDirectionField from "$lib/components/OpeningDirection.svelte";

  interface Props {
    open: boolean;
    /** The real account whose opening balance is adjusted. */
    account: AccountView | null;
    /** Runs after the opening balance was created, changed or removed. */
    onsaved?: () => void;
  }

  let { open = $bindable(), account, onsaved }: Props = $props();

  const AMOUNT_ID = "opening-adjust-amount";
  // Placeholders swapped for the amounts after the message is translated (see previewParts).
  const AMOUNT_MARK = "amount";
  const FROM_MARK = "from";
  const TO_MARK = "to";

  let current = $state<OpeningBalanceView | null>(null);
  // The amount is typed as positive digits; the direction is its own choice (natural = signed).
  let amount = $state<number | null>(null);
  let direction = $state<OpeningDirection>("usual");
  let date = $state(todayISO());
  let formError = $state("");
  let removeOpen = $state(false);

  // A fresh read every time the dialog opens: the entry may have changed since.
  $effect(() => {
    if (!open || !account) return;
    const id = account.id;
    current = null;
    formError = "";
    AccountService.OpeningBalance(id).then(
      (view) => {
        if (account?.id !== id) return;
        current = view;
        const split = view.exists ? fromNatural(view.amount) : null;
        amount = split ? split.magnitude : null;
        direction = split ? split.direction : "usual";
        date = defaultOpeningDate(view, todayISO());
        // The fields appear only now, after the Dialog placed its first focus: move it to the amount.
        tick().then(() => document.getElementById(AMOUNT_ID)?.focus());
      },
      (error) => (formError = errorMessage(error)),
    );
  });

  const name = $derived(account ? displayName(account) : "");
  const liability = $derived(account?.type === "liability");
  const next = $derived(toNatural(amount, direction));

  // Zero has no direction: emptying the amount puts the choice back to the usual one.
  $effect(() => {
    if (!amount) direction = "usual";
  });
  const change = $derived(current ? openingChange(current, next, date) : "none");
  const after = $derived(current ? balanceAfter(current.balance, current, next) : 0);
  const locked = $derived(!!current?.reconciled);

  async function save(): Promise<boolean> {
    if (!account || !current) return false;
    if (change === "remove") {
      removeOpen = true; // confirmed in its own dialog
      return true;
    }
    return write();
  }

  async function write(): Promise<boolean> {
    if (!account) return false;
    formError = "";
    try {
      const result = await AccountService.SetOpeningBalance({
        accountId: account.id,
        amount: next,
        date,
        openingDescription: m.account_opening_description(),
        openingAccountName: m.account_opening_account_name(),
      });
      const title =
        result.outcome === "created" ? m.toast_opening_created() : result.outcome === "removed" ? m.toast_opening_removed() : m.toast_opening_updated();
      toasts.push({ title, tone: "success" });
    } catch (error) {
      const message = errorMessage(error);
      if (removeOpen) toasts.push({ title: message, tone: "error" });
      else formError = message;
      return false;
    }
    await accountState.refresh().catch(() => {});
    quickEntry.saved++; // reloads an open register
    onsaved?.();
    return true;
  }
</script>

<Dialog
  bind:open
  title={m.opening_title({ name })}
  description={m.account_new_opening_hint()}
  confirmLabel={m.opening_save()}
  confirmDisabled={!current || locked || change === "none"}
  onconfirm={save}
>
  {#if current}
    <p class="fp-muted line" data-testid="opening-current">
      {current.exists ? m.opening_current({ amount: formatBRL(current.amount), date: formatDate(current.date) }) : m.opening_current_none()}
    </p>
    {#if locked}
      <div class="note" role="status">
        <Info class="fp-ico" aria-hidden="true" />
        <p>{m.opening_reconciled()}</p>
      </div>
    {:else}
      <div class="fields">
        <MoneyInput
          label={liability ? m.opening_amount_liability() : m.opening_amount_asset()}
          hint={current.exists ? m.opening_zero_hint() : undefined}
          bind:value={amount}
          id={AMOUNT_ID}
          tone={amount && direction === "unusual" ? "negative" : undefined}
          toneNote={liability ? m.opening_negative_note_liability() : m.opening_negative_note()}
        />
        <div class="fp-field date">
          <label class="fp-label" for="opening-adjust-date">{m.account_new_opening_date()}</label>
          <div class="fp-control"><input id="opening-adjust-date" class="fp-input" type="date" bind:value={date} /></div>
        </div>
      </div>
      {#if amount}
        <OpeningDirectionField {liability} bind:value={direction} id="opening-adjust-direction" />
      {/if}
      <p class="line" role="status" data-testid="opening-preview">
        {#if change === "none"}
          {#each previewParts(m.opening_preview_same({ amount: AMOUNT_MARK }), { [AMOUNT_MARK]: current.balance }) as part}
            {#if typeof part === "string"}{part}{:else}<span class={[part < 0 && "neg"]}>{formatBRL(part)}</span>{/if}
          {/each}
        {:else}
          {#each previewParts(m.opening_preview({ from: FROM_MARK, to: TO_MARK }), { [FROM_MARK]: current.balance, [TO_MARK]: after }) as part}
            {#if typeof part === "string"}{part}{:else}<span class={[part < 0 && "neg"]}>{formatBRL(part)}</span>{/if}
          {/each}
        {/if}
      </p>
    {/if}
  {/if}
  {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
</Dialog>

<Dialog
  bind:open={removeOpen}
  tone="danger"
  title={m.opening_remove_title({ name })}
  description={current
    ? m.opening_remove_text({ amount: formatBRL(current.amount), from: formatBRL(current.balance), to: formatBRL(after) })
    : ""}
  confirmLabel={m.opening_remove_confirm()}
  onconfirm={write}
/>

<style>
  .line {
    margin: 0;
  }
  .neg {
    color: var(--negative);
    font-weight: 700;
  }
  .fields {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: var(--space-4);
    align-items: start;
  }
  .date {
    min-width: 170px;
  }
  .note {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    padding: var(--space-3);
    border-radius: var(--radius-md);
    background: var(--info-soft);
    color: var(--info);
    font-size: 13px;
    font-weight: 600;
  }
  .note p {
    margin: 0;
  }
  @media (max-width: 520px) {
    .fields {
      grid-template-columns: 1fr;
    }
  }
</style>
