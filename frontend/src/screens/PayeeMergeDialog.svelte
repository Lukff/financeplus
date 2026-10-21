<script lang="ts">
  import { untrack } from "svelte";
  import { PayeeService } from "$bindings";
  import type { PayeeItem } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import Select from "$lib/components/Select.svelte";

  interface Props {
    open: boolean;
    /** The payee that goes away: its transactions move to the one picked here. */
    from: PayeeItem | null;
    /** Every payee, to pick the target among. */
    payees: readonly PayeeItem[];
    onmerged?: () => void;
  }

  let { open = $bindable(), from, payees, onmerged }: Props = $props();

  let intoId = $state(0);
  let formError = $state("");

  const uses = (n: number) => (n === 1 ? m.payees_uses_one() : n === 0 ? m.payees_uses_none() : m.payees_uses({ count: String(n) }));
  const others = $derived(payees.filter((p) => p.id !== from?.id));
  const into = $derived(others.find((p) => p.id === intoId));
  const options = $derived([{ value: 0, label: m.payees_merge_pick() }, ...others.map((p) => ({ value: p.id, label: p.name }))]);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      intoId = 0;
      formError = "";
    });
  });

  async function merge(): Promise<boolean> {
    if (!from || !into) return false;
    formError = "";
    try {
      const result = await PayeeService.Merge(from.id, into.id);
      toasts.push({
        title: m.payees_merged({ from: from.name, into: into.name }),
        detail: m.payees_merged_detail({ uses: uses(result.moved) }),
        tone: "success",
      });
      onmerged?.();
      return true;
    } catch (error) {
      formError = errorMessage(error);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.payees_merge_title({ name: from?.name ?? "" })}
  confirmLabel={others.length ? m.payees_merge_confirm() : undefined}
  confirmDisabled={!into}
  tone="danger"
  onconfirm={merge}
>
  {#if others.length === 0}
    <p class="fp-muted">{m.payees_merge_none()}</p>
  {:else}
    <div class="form">
      <Select label={m.payees_merge_target()} {options} bind:value={intoId} />
      {#if from && into}
        <p class="explain" data-testid="merge-summary">
          {m.payees_merge_explain({ from: from.name, into: into.name, uses: uses(from.uses) })}
          {m.payees_merge_result({ into: into.name, uses: uses(from.uses + into.uses) })}
        </p>
      {/if}
      {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
    </div>
  {/if}
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .explain {
    margin: 0;
  }
</style>
