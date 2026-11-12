<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { canSendFrom, chipFor } from "$lib/sync";
  import { syncIcons } from "$lib/syncIcons";
  import { syncStatus } from "$lib/sync.svelte";

  interface Props {
    /** The sidebar rail has no room for the text: only the icon, with the text as its name. */
    rail?: boolean;
  }

  let { rail = false }: Props = $props();

  const chip = $derived(chipFor(syncStatus.status?.state));
  const label = $derived(chip?.label() ?? "");
  const canSend = $derived(canSendFrom(syncStatus.status?.state));
  /** The dot of the rail: the badge's own tone, so the state reads without the word. */
  const tone = $derived(chip?.badge.match(/fp-badge--(\w+)/)?.[1] ?? "neutral");
</script>

{#if chip}
  {@const Icon = syncIcons[chip.icon]}
  <div class={["sync", rail && "rail-form"]} data-testid="sync-foot">
    <a
      class={[chip.badge, "chip", rail && "rail"]}
      href="#/sincronizacao"
      aria-label={m.sync_chip_aria({ state: label })}
      title={label}
      data-testid="sync-chip"
    >
      <Icon class="fp-ico" aria-hidden="true" />
      {#if !rail}<span class="text">{label}</span>{:else}<span class={["dot", `dot--${tone}`]} data-testid="sync-dot" aria-hidden="true"></span>{/if}
    </a>
    {#if canSend && !rail}
      <a class="fp-btn fp-btn--soft fp-btn--sm send" href="#/sincronizacao" data-testid="sync-send">{m.sync_send()}</a>
    {/if}
  </div>
{/if}

<style>
  .sync {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  .rail-form {
    justify-content: center;
  }
  .send {
    text-decoration: none;
    flex: 0 0 auto;
  }
  .chip {
    position: relative;
    min-width: 0;
    text-decoration: none;
    max-width: 100%;
    align-self: flex-start;
  }
  .chip:hover {
    filter: brightness(0.97);
  }
  .text {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .dot {
    position: absolute;
    top: -2px;
    right: -2px;
    width: 9px;
    height: 9px;
    border-radius: 50%;
    border: 2px solid var(--surface);
    background: var(--ink-muted);
  }
  .dot--positive {
    background: var(--positive);
  }
  .dot--accent {
    background: var(--accent);
  }
  .dot--info {
    background: var(--info);
  }
  .dot--warning {
    background: var(--warning);
  }
  .dot--negative {
    background: var(--negative);
  }
  .rail {
    align-self: center;
    padding: 0;
    width: 28px;
    height: 28px;
    justify-content: center;
  }
</style>
