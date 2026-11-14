<script lang="ts">
  import type { Snippet } from "svelte";
  import Menu, { type MenuItem } from "./Menu.svelte";

  interface Props {
    /** Accessible name of the "⋯" button, naming the row ("Mais ações: Aluguel"). */
    label: string;
    /** The one action the row shows (a button); everything else goes in the menu. */
    primary?: Snippet;
    items: MenuItem[];
    /**
     * Shown on hover and focus of the row only: the `fp-tr` it sits in, or the element that holds it
     * directly (a card row). ListRow does this itself.
     */
    reveal?: boolean;
  }

  let { label, primary, items, reveal = false }: Props = $props();
</script>

<span class={["fp-row-actions", reveal && "reveal"]}>
  {@render primary?.()}
  {#if items.length > 0}<Menu {label} {items} />{/if}
</span>

<style>
  .reveal {
    opacity: 0;
  }
  :global(.fp-tr:hover) .reveal,
  :global(.fp-tr:focus-within) .reveal,
  :global(:hover) > .reveal,
  :global(:focus-within) > .reveal,
  .reveal:has(:global([aria-expanded="true"])) {
    opacity: 1;
  }
  @media (hover: none) {
    .reveal {
      opacity: 1;
    }
  }
</style>
