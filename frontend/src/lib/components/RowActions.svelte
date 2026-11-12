<script lang="ts">
  import type { Snippet } from "svelte";
  import Menu, { type MenuItem } from "./Menu.svelte";

  interface Props {
    /** Accessible name of the "⋯" button, naming the row ("Mais ações: Aluguel"). */
    label: string;
    /** The one action the row shows (a button); everything else goes in the menu. */
    primary?: Snippet;
    items: MenuItem[];
  }

  let { label, primary, items }: Props = $props();
</script>

<span class="row-actions">
  {@render primary?.()}
  {#if items.length > 0}<Menu {label} {items} />{/if}
</span>

<style>
  .row-actions {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
  }
</style>
