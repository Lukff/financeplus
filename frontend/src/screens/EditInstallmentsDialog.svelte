<script lang="ts">
  import { InstallmentService } from "$bindings";
  import type { PlanView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import Select from "$lib/components/Select.svelte";

  interface Props {
    open: boolean;
    plan: PlanView;
    onchanged?: () => void;
  }

  let { open = $bindable(), plan, onchanged }: Props = $props();

  const pending = $derived((plan.installments ?? []).filter((i) => i.forecast));
  let number = $state(0);
  let scope = $state<"one" | "following">("following");
  let amount = $state<number | null>(null);
  let error = $state("");

  $effect(() => {
    if (!open) return;
    number = pending[0]?.no ?? 0;
    scope = "following";
    amount = null;
    error = "";
  });

  const options = $derived(
    pending.map((i) => ({
      value: i.no,
      label: `${i.no}/${plan.count} · ${formatDate(i.date)} · ${formatBRL(i.amount)}`,
    })),
  );

  async function confirm() {
    error = "";
    try {
      await InstallmentService.Edit({
        planId: plan.id,
        number,
        scope,
        amount,
        tagIds: null,
        payeeId: null,
        payeeName: "",
      });
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.inst_edit_title()}
  confirmLabel={m.inst_edit_confirm()}
  confirmDisabled={!amount || !number}
  onconfirm={confirm}
>
  <Select label={m.inst_edit_from()} {options} bind:value={number} id="edit-from" />
  <div class="fp-field">
    <span class="fp-label" id="edit-scope-label">{m.inst_edit_scope_following()}</span>
    <div class="fp-segment" role="group" aria-labelledby="edit-scope-label">
      <button type="button" aria-pressed={scope === "one"} onclick={() => (scope = "one")}
        >{m.inst_edit_scope_one()}</button
      >
      <button type="button" aria-pressed={scope === "following"} onclick={() => (scope = "following")}
        >{m.inst_edit_scope_following()}</button
      >
    </div>
  </div>
  <MoneyInput label={m.inst_edit_amount()} bind:value={amount} autofocus />
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>
