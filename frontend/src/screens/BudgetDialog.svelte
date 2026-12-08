<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { untrack } from "svelte";
  import { BudgetService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { budgetAccountOptions, monthLabel, type BudgetRow } from "$lib/budgets";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";

  interface Props {
    open: boolean;
    /** The month on screen ("YYYY-MM"): where a budget that is not "todo mês" is written. */
    month: string;
    budget?: BudgetRow | null;
    tagId?: number;
    onsaved?: () => void;
  }

  let { open = $bindable(), month, budget = null, tagId: presetTag = 0, onsaved }: Props = $props();

  let tagIds = $state<number[]>([]);
  let amount = $state<number | null>(null);
  let accountIds = $state<number[]>([]);
  let everyMonth = $state(true);
  let tagError = $state("");
  let amountError = $state("");
  let formError = $state("");

  const accounts = $derived(budgetAccountOptions(accountState.list));
  const editingDefault = $derived(!!budget && budget.month === "");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      tagIds = budget ? [budget.tagId] : presetTag ? [presetTag] : [];
      amount = budget?.amount ?? null;
      accountIds = budget ? [...budget.accountIds] : [];
      everyMonth = true;
      tagError = amountError = formError = "";
      if (!accountState.loaded) accountState.refresh().catch(logFailure);
    });
  });

  function toggleAccount(id: number, checked: boolean) {
    accountIds = checked ? [...accountIds, id] : accountIds.filter((x) => x !== id);
  }

  async function save(): Promise<boolean> {
    tagError = amountError = formError = "";
    const tagId = tagIds[0] ?? 0;
    if (!tagId) tagError = m.budget_tag_required();
    if (!amount || amount <= 0) amountError = m.budget_amount_required();
    if (tagError || amountError) return false;
    const name = findTag(tagState.tree, tagId)?.name ?? "";
    try {
      if (budget) {
        await BudgetService.Update(budget.id, { tagId, amount: amount!, accountIds });
        toasts.push({ title: m.budget_saved({ tag: name }), tone: "success" });
      } else {
        await BudgetService.Create({ month: everyMonth ? "" : month, tagId, amount: amount!, accountIds });
        toasts.push({ title: m.budget_created({ tag: name }), tone: "success" });
      }
      onsaved?.();
      return true;
    } catch (error) {
      const code = payloadOf(error)?.code ?? "";
      if (code === "budget_tag_invalid") tagError = errorMessage(error);
      else if (code === "budget_amount_invalid") amountError = errorMessage(error);
      else formError = errorMessage(error);
      return false;
    }
  }

  const confirmLabel = $derived(budget ? (editingDefault ? m.budget_save_all() : m.budget_save()) : m.budget_create());
</script>

<Dialog
  bind:open
  title={budget ? m.budget_dialog_edit_title() : m.budget_dialog_new_title()}
  {confirmLabel}
  onconfirm={save}
>
  <div class="fp-stack">
    <TagPicker
      label={m.budget_tag()}
      tags={tagState.tree}
      bind:selected={tagIds}
      placeholder={m.budget_tag_placeholder()}
      hint={tagError || m.budget_tag_hint()}
    />
    {#if tagError}<p class="fp-hint fp-hint--error" role="alert">{tagError}</p>{/if}

    <MoneyInput size="lg" label={m.budget_amount()} bind:value={amount} error={amountError} autofocus />

    <fieldset class="accounts">
      <legend class="fp-label">{m.budget_accounts()}</legend>
      <p class="fp-hint">{m.budget_accounts_hint()}</p>
      <div class="list">
        {#each accounts as a (a.id)}
          <label class="fp-check">
            <input
              type="checkbox"
              checked={accountIds.includes(a.id)}
              onchange={(e) => toggleAccount(a.id, e.currentTarget.checked)}
            />
            {a.name}
          </label>
        {:else}
          <p class="fp-muted">{m.budget_accounts_none()}</p>
        {/each}
      </div>
    </fieldset>

    {#if !budget}
      <label class="switch">
        <input type="checkbox" class="fp-switch" role="switch" bind:checked={everyMonth} />
        <span>
          <strong>{m.budget_every_month()}</strong>
          <span class="fp-muted block"
            >{everyMonth
              ? m.budget_every_month_hint()
              : m.budget_this_month_only_hint({ month: monthLabel(month) })}</span
          >
        </span>
      </label>
    {:else if editingDefault}
      <p class="fp-hint fp-hint--warning" role="note" data-testid="budget-default-warning">
        <TriangleAlert class="fp-ico fp-ico--sm" aria-hidden="true" />
        <span>{m.budget_default_warning({ month: monthLabel(month) })}</span>
      </p>
    {/if}

    {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
  </div>
</Dialog>

<style>
  .accounts {
    border: 0;
    margin: 0;
    padding: 0;
    min-width: 0;
  }
  .accounts .fp-hint {
    margin: 0 0 var(--space-2);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    max-height: 160px;
    overflow: auto;
  }
  .switch {
    display: flex;
    align-items: flex-start;
    gap: var(--space-3);
    cursor: pointer;
  }
  .block {
    display: block;
    font-size: 0.8125rem;
  }
</style>
