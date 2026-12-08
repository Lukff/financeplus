<script lang="ts">
  import { untrack } from "svelte";
  import { ImportService } from "$bindings";
  import type { ImportBatchSummary, ImportUndoPreview } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatCount } from "$lib/format";
  import { historyPath, undoState } from "$lib/importing";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";

  interface Props {
    open: boolean;
    batch: ImportBatchSummary;
    ondone: () => void;
  }

  let { open = $bindable(), batch, ondone }: Props = $props();

  let preview = $state<ImportUndoPreview | null>(null);
  let failure = $state("");
  let acknowledged = $state(false);

  const plural = (n: number, one: () => string, many: (p: { count: string }) => string) =>
    n === 1 ? one() : many({ count: formatCount(n) });
  const gate = $derived(preview ? undoState(preview, acknowledged) : { allowed: false, confirm: false });
  const changes = $derived(
    preview
      ? [
          preview.edited && plural(preview.edited, m.imp_undo_edited_one, m.imp_undo_edited),
          preview.retagged && plural(preview.retagged, m.imp_undo_retagged_one, m.imp_undo_retagged),
          preview.transferred && plural(preview.transferred, m.imp_undo_transferred_one, m.imp_undo_transferred),
          preview.linkChanged && plural(preview.linkChanged, m.imp_undo_link_changed_one, m.imp_undo_link_changed),
        ].filter((x): x is string => !!x)
      : [],
  );
  const later = $derived(preview?.laterBatchIds?.[0] ?? 0);

  $effect(() => {
    if (!open) return;
    const id = batch.id;
    untrack(() => {
      preview = null;
      failure = "";
      acknowledged = false;
    });
    ImportService.UndoPreview(id)
      .then((p) => {
        if (batch.id === id) preview = p;
      })
      .catch((error) => (failure = errorMessage(error)));
  });

  async function confirm(): Promise<boolean> {
    if (!gate.allowed) return false;
    try {
      const r = await ImportService.Undo({ batchId: batch.id, confirm: gate.confirm });
      toasts.push({
        title: plural(r.deleted, m.imp_undo_done_one, m.imp_undo_done),
        detail: r.unlinked > 0 ? plural(r.unlinked, m.imp_undo_done_unlinked_one, m.imp_undo_done_unlinked) : undefined,
        tone: "success",
      });
    } catch (error) {
      failure = errorMessage(error);
      return false;
    }
    ondone();
    return true;
  }

  function openLater() {
    open = false;
    router.go(historyPath(later));
  }
</script>

<Dialog
  bind:open
  tone="danger"
  title={m.imp_undo_title({ file: batch.fileName })}
  description={m.imp_undo_text()}
  confirmLabel={m.imp_undo_confirm()}
  confirmDisabled={!gate.allowed}
  onconfirm={confirm}
>
  <div class="body" data-testid="undo-dialog">
    {#if !preview && !failure}
      <p class="fp-muted">{m.imp_undo_checking()}</p>
    {:else if preview}
      {#if preview.blocked}
        <div class="box negative" role="alert">
          <strong>{m.imp_undo_blocked_title()}</strong>
          {#if preview.reconciled > 0}
            <p>{plural(preview.reconciled, m.imp_undo_reconciled_one, m.imp_undo_reconciled)}</p>
          {/if}
          {#if later}
            <p>{m.imp_undo_later()}</p>
            <Button variant="secondary" size="sm" onclick={openLater}>{m.imp_undo_open_later()}</Button>
          {/if}
        </div>
      {:else}
        <ul class="effects">
          <li data-testid="undo-delete">
            {preview.delete === 0 && preview.unlink === 0 && preview.demote === 0
              ? m.imp_undo_nothing()
              : plural(preview.delete, m.imp_undo_delete_one, m.imp_undo_delete)}
          </li>
          {#if preview.demote > 0}
            <li data-testid="undo-demote">{plural(preview.demote, m.imp_undo_demote_one, m.imp_undo_demote)}</li>
          {/if}
          {#if preview.plansRemoved > 0}
            <li data-testid="undo-plans">{plural(preview.plansRemoved, m.imp_undo_plans_one, m.imp_undo_plans)}</li>
          {/if}
          {#if preview.unlink > 0}
            <li data-testid="undo-unlink">{plural(preview.unlink, m.imp_undo_unlink_one, m.imp_undo_unlink)}</li>
          {/if}
          {#if preview.matched > 0}
            <li data-testid="undo-matched">{plural(preview.matched, m.imp_undo_matched_one, m.imp_undo_matched)}</li>
          {/if}
        </ul>
        {#if changes.length}
          <div class="box warning" role="alert" data-testid="undo-changes">
            <strong>{m.imp_undo_changed_title()}</strong>
            <ul>
              {#each changes as text (text)}<li>{text}</li>{/each}
            </ul>
            <p>{m.imp_undo_changed_text()}</p>
            <label class="fp-check"
              ><input type="checkbox" bind:checked={acknowledged} />{m.imp_undo_acknowledge()}</label
            >
          </div>
        {/if}
      {/if}
    {/if}
    {#if failure}
      <div class="box negative" role="alert"><p>{failure}</p></div>
    {/if}
    <p class="fp-muted keeps">{m.imp_undo_keeps()}</p>
  </div>
</Dialog>

<style>
  .body {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    margin-top: var(--space-3);
    font-size: 0.8125rem;
  }
  .body p {
    margin: 0;
  }
  .effects {
    margin: 0;
    padding-left: 18px;
    font-weight: 600;
  }
  .box {
    border-radius: var(--radius-lg);
    padding: var(--space-3);
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    align-items: flex-start;
  }
  .box ul {
    margin: 0;
    padding-left: 18px;
  }
  .negative {
    background: var(--negative-soft);
  }
  .negative strong {
    color: var(--negative);
  }
  .warning {
    background: var(--warning-soft);
  }
  .warning strong {
    color: var(--warning);
  }
  .keeps {
    font-size: 0.75rem;
  }
</style>
