<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { untrack } from "svelte";
  import { RuleService } from "$bindings";
  import type { RuleApplyPreview } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate, formatCount } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import TagChip from "$lib/components/TagChip.svelte";

  interface Props {
    open: boolean;
    onapplied?: () => void;
  }

  let { open = $bindable(), onapplied }: Props = $props();

  let preview = $state.raw<RuleApplyPreview | null>(null);
  let loadError = $state("");

  $effect(() => {
    if (!open) return;
    untrack(async () => {
      preview = null;
      loadError = "";
      tagState.refresh().catch(logFailure);
      try {
        preview = await RuleService.PreviewApply();
      } catch (error) {
        loadError = errorMessage(error);
      }
    });
  });

  const total = $derived(preview?.total ?? 0);
  const items = $derived(preview?.items ?? []);
  const tagOf = (id: number) => findTag(tagState.tree, id);

  async function apply(): Promise<boolean> {
    if (!preview || total === 0) return false;
    try {
      const n = await RuleService.ApplyToUntagged(preview.transactionIds ?? []);
      toasts.push({
        title: n === 1 ? m.rules_apply_done_one() : m.rules_apply_done({ count: formatCount(n) }),
        tone: "success",
      });
      onapplied?.();
      return true;
    } catch (error) {
      loadError = errorMessage(error);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  wide
  title={m.rules_apply_title()}
  confirmLabel={total > 0
    ? total === 1
      ? m.rules_apply_confirm_one()
      : m.rules_apply_confirm({ count: formatCount(total) })
    : undefined}
  onconfirm={apply}
>
  <div class="body" data-testid="rules-apply">
    {#if loadError}
      <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
    {:else if !preview}
      <p class="fp-muted" role="status">{m.rules_apply_loading()}</p>
    {:else if total === 0}
      <p data-testid="rules-apply-none">{m.rules_apply_none()}</p>
    {:else}
      <p data-testid="rules-apply-summary">
        {total === 1
          ? m.rules_apply_summary_one({ total: formatCount(preview.untagged) })
          : m.rules_apply_summary({ count: formatCount(total), total: formatCount(preview.untagged) })}
      </p>
      <p class="fp-muted note">{m.rules_apply_note()}</p>
      <ul class="items" aria-label={m.rules_apply_list_label()}>
        {#each items as it (it.transactionId)}
          <li data-testid="rules-apply-item">
            <span class="fp-tnum fp-muted">{formatDate(it.date)}</span>
            <span class="what">
              <span class="desc" title={it.description}>{it.description}</span>
              <span class="chips">
                {#each (it.tagIds ?? []).filter((id) => id > 0) as id (id)}
                  {@const tag = tagOf(id)}
                  {#if tag}<TagChip {tag} />{/if}
                {/each}
                {#if it.payeeId}<span class="fp-muted">{m.rules_apply_payee({ name: it.payeeName })}</span>{/if}
                <span class="fp-muted by">{m.rules_apply_by({ names: (it.ruleNames ?? []).join(", ") })}</span>
              </span>
            </span>
            <span class={["fp-num fp-amount", it.amount > 0 && "fp-amount--income"]}
              >{formatBRL(it.amount, { symbol: false, sign: true })}</span
            >
          </li>
        {/each}
      </ul>
      {#if total > items.length}
        <p class="fp-muted">{m.rules_apply_more({ count: formatCount(total - items.length) })}</p>
      {/if}
    {/if}
  </div>
</Dialog>

<style>
  .body {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .body p {
    margin: 0;
  }
  .note {
    font-size: 0.8125rem;
  }
  .items {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    max-height: 50vh;
    overflow-y: auto;
  }
  .items li {
    display: grid;
    grid-template-columns: 76px minmax(0, 1fr) auto;
    gap: var(--space-2);
    align-items: start;
    font-size: 0.8125rem;
  }
  .what {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .desc {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    align-items: center;
  }
  .by {
    font-size: 0.75rem;
  }
</style>
