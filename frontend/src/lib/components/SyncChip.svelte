<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { chipFor } from "$lib/sync";
  import { syncIcons } from "$lib/syncIcons";
  import { syncStatus } from "$lib/sync.svelte";

  interface Props {
    /** The sidebar rail has no room for the text: only the icon, with the text as its name. */
    rail?: boolean;
  }

  let { rail = false }: Props = $props();

  const chip = $derived(chipFor(syncStatus.status?.state));
  const label = $derived(chip?.label() ?? "");
</script>

{#if chip}
  {@const Icon = syncIcons[chip.icon]}
  <a
    class={[chip.badge, "chip", rail && "rail"]}
    href="#/sincronizacao"
    aria-label={m.sync_chip_aria({ state: label })}
    title={rail ? label : undefined}
    data-testid="sync-chip"
  >
    <Icon class="fp-ico" aria-hidden="true" />
    {#if !rail}<span class="text">{label}</span>{/if}
  </a>
{/if}

<style>
  .chip {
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
  .rail {
    align-self: center;
    padding: 0;
    width: 28px;
    height: 28px;
    justify-content: center;
  }
</style>
