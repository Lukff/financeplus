<script lang="ts">
  import type { ImportSource } from "$bindings";
  import { m } from "$lib/paraglide/messages";
  import Dialog from "$lib/components/Dialog.svelte";
  import Badge from "$lib/components/Badge.svelte";

  interface Props {
    open: boolean;
    /** Every registered source, from ImportService.Sources(): the list never has a copy of its own. */
    sources: readonly ImportSource[];
  }

  let { open = $bindable(), sources }: Props = $props();

  /** Friendly name and where-to-get-it tip of the sources the app ships; an unknown ID falls back to its neutral name. */
  const TEXTS: Record<string, { name: () => string; tip: () => string }> = {
    ofx: { name: () => m.imp_source_ofx_name(), tip: () => m.imp_source_ofx_tip() },
    mercadopago: { name: () => m.imp_source_mercadopago_name(), tip: () => m.imp_source_mercadopago_tip() },
    "mercadopago-card": { name: () => m.imp_source_mercadopago_card_name(), tip: () => m.imp_source_mercadopago_card_tip() },
  };

  const kindText = (kind: string) => (kind === "credit_card" ? m.imp_kind_card() : m.imp_kind_bank());
</script>

<Dialog bind:open title={m.imp_formats_title()} description={m.imp_formats_intro()} wide>
  <ul class="sources" data-testid="import-sources">
    {#each sources as source (source.id)}
      {@const text = TEXTS[source.id]}
      <li class="source" data-source={source.id}>
        <div class="head">
          <strong>{text ? text.name() : source.name}</strong>
          <span class="types">
            {#each source.extensions ?? [] as ext (ext)}
              <Badge tone="accent">{ext.toUpperCase()}</Badge>
            {/each}
          </span>
        </div>
        <p class="kinds fp-muted">{m.imp_formats_kinds({ kinds: (source.accountKinds ?? []).map(kindText).join(", ") })}</p>
        {#if text}<p class="tip">{text.tip()}</p>{/if}
      </li>
    {/each}
  </ul>
</Dialog>

<style>
  .sources {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .source {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: var(--space-3);
    border-radius: var(--radius-lg);
    background: var(--surface-sunken);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .types {
    display: inline-flex;
    gap: 6px;
  }
  .kinds,
  .tip {
    margin: 0;
  }
</style>
