<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLAttributes<HTMLElement>, "children"> {
    /** The element: an `li` (default) in a plain list, or a `div` when the row sits inside an `li` that also holds nested rows (the tag tree). */
    as?: "li" | "div";
    /** Tile and name. The name truncates first, whatever the width. */
    start: Snippet;
    /** Badges. They may shrink and clip, but never push the end block. */
    middle?: Snippet;
    /** Caption, amount, one visible action and `RowActions`. It never wraps. */
    end?: Snippet;
  }

  let { as: tag = "li", start, middle, end, class: className, ...rest }: Props = $props();
</script>

<svelte:element this={tag} class={["fp-acc", "fp-list-row", className]} {...rest}>
  <span class="start">{@render start()}</span>
  {#if middle}<span class="middle">{@render middle()}</span>{/if}
  {#if end}<span class="end">{@render end()}</span>{/if}
</svelte:element>

<style>
  /* One line, always: the start gives way (the name truncates), then the badges clip; the end block keeps its size. */
  .fp-list-row {
    flex-wrap: nowrap;
  }
  .start {
    flex: 1 1 0;
    min-width: 5rem;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .middle {
    flex: 0 1 auto;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--space-2);
    overflow: hidden;
    white-space: nowrap;
  }
  .end {
    flex: 0 0 auto;
    margin-left: auto;
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    white-space: nowrap;
  }
  /* Pomar row actions ("Tabelas e densidade", Ações da linha): the row's actions, text button included
     ("Marcar como realizado"), appear on hover and on keyboard focus, never only on hover. At rest they
     take no room, so the amount sits at the row's edge; when they appear the amount moves left to make
     room. The amount is not an action, so it gives way instead of being covered (decided with the user on
     13/11/2026). max-width keeps them in the Tab order, so focusing one reveals them.
     The exception stays visible: a primary button ("Definir valor") marks a row that needs something,
     and its "⋯" alone follows the rule. Touch screens have no hover: everything is shown. */
  .end :global(.fp-iconbtn) {
    opacity: 0;
    transition: opacity var(--duration-fast) ease;
  }
  .fp-list-row:hover .end :global(.fp-iconbtn),
  .fp-list-row:focus-within .end :global(.fp-iconbtn),
  .end:has(:global([aria-expanded="true"])) :global(.fp-iconbtn) {
    opacity: 1;
  }
  .end :global(.fp-row-actions:not(:has(.fp-btn--primary))),
  .end :global(.fp-row-actions:has(.fp-btn--primary) .fp-menu) {
    max-width: 0;
    overflow: hidden;
    margin-left: calc(-1 * var(--space-2));
  }
  .fp-list-row:hover .end :global(.fp-row-actions),
  .fp-list-row:focus-within .end :global(.fp-row-actions),
  .end:has(:global([aria-expanded="true"])) :global(.fp-row-actions),
  .fp-list-row:hover .end :global(.fp-row-actions .fp-menu),
  .fp-list-row:focus-within .end :global(.fp-row-actions .fp-menu),
  .end:has(:global([aria-expanded="true"])) :global(.fp-row-actions .fp-menu) {
    max-width: none;
    overflow: visible;
    margin-left: 0;
  }
  @media (hover: none) {
    .end :global(.fp-iconbtn) {
      opacity: 1;
    }
    .end :global(.fp-row-actions),
    .end :global(.fp-row-actions .fp-menu) {
      max-width: none;
      overflow: visible;
      margin-left: 0;
    }
  }
</style>
