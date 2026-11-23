<script lang="ts">
  import { InstallmentService } from "$bindings";
  import type { PlanView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { MAX_INSTALLMENTS, MIN_INSTALLMENTS } from "$lib/installments";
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

  let count = $state(0);
  let total = $state<number | null>(null);
  let error = $state("");

  const counts = Array.from({ length: MAX_INSTALLMENTS - MIN_INSTALLMENTS + 1 }, (_, i) => ({
    value: i + MIN_INSTALLMENTS,
    label: `${i + MIN_INSTALLMENTS}x`,
  }));

  $effect(() => {
    if (!open) return;
    count = plan.count;
    total = plan.total;
    error = "";
  });

  async function confirm() {
    if (total === null) return false;
    error = "";
    try {
      await InstallmentService.Resize(plan.id, count, total);
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.inst_resize_title()}
  description={m.inst_resize_hint()}
  confirmLabel={m.inst_resize_confirm()}
  confirmDisabled={!total}
  onconfirm={confirm}
>
  <Select label={m.inst_resize_count()} options={counts} bind:value={count} id="resize-count" />
  <MoneyInput label={m.inst_resize_total()} bind:value={total} />
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>
