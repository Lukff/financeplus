<script lang="ts">
  import { InstallmentService } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { MAX_INSTALLMENTS, MIN_INSTALLMENTS } from "$lib/installments";
  import { m } from "$lib/paraglide/messages";
  import { planDialog } from "$lib/planDialog.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import Select from "$lib/components/Select.svelte";

  interface Props {
    open: boolean;
    /** The transactions selected in the register. */
    ids: number[];
    onapplied?: () => void;
  }

  let { open = $bindable(), ids, onapplied }: Props = $props();

  let count = $state(0); // 0: read it from the descriptions or use how many were selected
  let total = $state<number | null>(null);
  let createRemaining = $state(true);
  let error = $state("");

  const counts = [
    { value: 0, label: "—" },
    ...Array.from({ length: MAX_INSTALLMENTS - MIN_INSTALLMENTS + 1 }, (_, i) => ({ value: i + MIN_INSTALLMENTS, label: `${i + MIN_INSTALLMENTS}x` })),
  ];

  $effect(() => {
    if (!open) return;
    count = 0;
    total = null;
    createRemaining = true;
    error = "";
  });

  async function confirm() {
    error = "";
    try {
      const planId = await InstallmentService.Group({ transactionIds: ids, count, total: total ?? 0, createRemaining });
      quickEntry.saved++;
      toasts.push({ title: m.toast_inst_grouped(), tone: "success" });
      onapplied?.();
      planDialog.show(planId);
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog bind:open title={m.inst_group_title()} description={m.inst_group_text()} confirmLabel={m.inst_group_confirm()} onconfirm={confirm}>
  <Select label={m.inst_group_count()} options={counts} bind:value={count} id="group-count" />
  <p class="fp-hint">{m.inst_group_count_hint()}</p>
  <MoneyInput label={m.inst_group_total()} bind:value={total} />
  <label class="fp-check"><input type="checkbox" bind:checked={createRemaining} />{m.inst_group_create()}</label>
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>
