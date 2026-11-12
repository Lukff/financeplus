<script lang="ts">
  import { untrack } from "svelte";
  import { BatchService } from "$bindings";
  import { NAMED_OFFENDERS, offendersOf, RECONCILED_CODE } from "$lib/batch";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatCount } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import Amount from "$lib/components/Amount.svelte";

  interface Props {
    open: boolean;
    /** The selected transactions. */
    ids: readonly number[];
    /** The selection total as the register shows it (natural sign for the account). */
    total: number | null;
    /** Names a transaction for a refusal; may look it up. */
    describe: (id: number) => Promise<string>;
    /** Called after the transactions were deleted. */
    onapplied: () => void;
  }

  let { open = $bindable(), ids, total, describe, onapplied }: Props = $props();

  let confirmReconciled = $state(false);
  let refusal = $state<{ code: string; message: string; names: string[]; more: number } | null>(null);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      confirmReconciled = false;
      refusal = null;
    });
  });

  async function confirm(): Promise<boolean> {
    if (ids.length === 0) return false;
    try {
      const result = await BatchService.Delete([...ids], confirmReconciled);
      toasts.push({ title: result.count === 1 ? m.batch_deleted_one() : m.batch_deleted({ count: formatCount(result.count) }), tone: "success" });
    } catch (error) {
      const payload = payloadOf(error);
      const named = offendersOf(payload?.params);
      const shown = named?.ids.slice(0, NAMED_OFFENDERS) ?? [];
      refusal = {
        code: payload?.code ?? "",
        message: errorMessage(error),
        names: await Promise.all(shown.map((id) => describe(id))),
        more: named ? named.count - shown.length : 0,
      };
      return false;
    }
    onapplied();
    return true;
  }
</script>

<Dialog
  bind:open
  tone="danger"
  title={ids.length === 1 ? m.batch_delete_title_one() : m.batch_delete_title({ count: formatCount(ids.length) })}
  description={m.batch_delete_text()}
  confirmLabel={m.batch_delete_confirm({ count: formatCount(ids.length) })}
  confirmDisabled={ids.length === 0 || (refusal?.code === RECONCILED_CODE && !confirmReconciled)}
  onconfirm={confirm}
>
  <dl class="facts">
    <dt>{m.batch_delete_count()}</dt>
    <dd class="fp-tnum" data-testid="batch-delete-count">{ids.length}</dd>
    {#if total !== null}
      <dt>{m.batch_delete_total()}</dt>
      <dd><Amount value={total} data-testid="batch-delete-total" /></dd>
    {/if}
  </dl>
  {#if refusal}
    <div class="refusal" role="alert">
      <strong>{m.batch_refused_title()}</strong>
      <p>{refusal.message}</p>
      {#if refusal.names.length}
        <ul>
          {#each refusal.names as name, i (i)}<li>{name}</li>{/each}
          {#if refusal.more > 0}<li class="fp-muted">{m.batch_refused_more({ count: formatCount(refusal.more) })}</li>{/if}
        </ul>
      {/if}
      {#if refusal.code === RECONCILED_CODE}
        <label class="fp-check"><input type="checkbox" bind:checked={confirmReconciled} />{m.batch_confirm_reconciled()}</label>
      {/if}
    </div>
  {/if}
</Dialog>

<style>
  .facts {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: var(--space-1) var(--space-4);
    margin: var(--space-3) 0 0;
    font-size: 13px;
  }
  dt {
    color: var(--ink-muted);
    font-weight: 600;
  }
  dd {
    margin: 0;
    font-weight: 800;
  }
  .refusal {
    margin-top: var(--space-3);
    background: var(--negative-soft);
    border-radius: var(--radius-lg);
    padding: var(--space-3);
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .refusal strong {
    color: var(--negative);
  }
  .refusal p,
  ul {
    margin: 0;
    font-size: 13px;
  }
  ul {
    padding-left: 18px;
  }
</style>
