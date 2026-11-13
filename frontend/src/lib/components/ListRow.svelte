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
  /* Pomar row actions: the icon actions (pencil, "⋯") show on hover and on keyboard focus, never only on hover.
     Opacity only, so they keep their place (amounts stay in one column) and the Tab order. Text buttons
     ("Marcar como realizado") are the row's main action and always show. Touch screens have no hover: always shown. */
  .end :global(.fp-iconbtn) {
    opacity: 0;
    transition: opacity var(--duration-fast) ease;
  }
  .fp-list-row:hover .end :global(.fp-iconbtn),
  .fp-list-row:focus-within .end :global(.fp-iconbtn),
  .end:has(:global([aria-expanded="true"])) :global(.fp-iconbtn) {
    opacity: 1;
  }
  /* The same next to a text button ("Marcar como realizado"): the hidden "⋯" takes no room, so the
     button sits at the row's edge like the amounts; it appears on hover or focus. */
  .end :global(.fp-row-actions:has(.fp-btn) .fp-menu) {
    max-width: 0;
    overflow: hidden;
    margin-left: calc(-1 * var(--space-1));
  }
  .fp-list-row:hover .end :global(.fp-row-actions:has(.fp-btn) .fp-menu),
  .fp-list-row:focus-within .end :global(.fp-row-actions:has(.fp-btn) .fp-menu),
  .end:has(:global([aria-expanded="true"])) :global(.fp-row-actions:has(.fp-btn) .fp-menu) {
    max-width: none;
    overflow: visible;
    margin-left: 0;
  }
  /* When the actions are only icons, they take no room until shown, so the amounts sit at the row's edge;
     on hover or focus the amount of that row moves left to make room (max-width keeps them in the Tab order). */
  .end :global(.fp-row-actions:not(:has(.fp-btn))) {
    max-width: 0;
    overflow: hidden;
    margin-left: calc(-1 * var(--space-2));
  }
  .fp-list-row:hover .end :global(.fp-row-actions),
  .fp-list-row:focus-within .end :global(.fp-row-actions),
  .end:has(:global([aria-expanded="true"])) :global(.fp-row-actions) {
    max-width: none;
    overflow: visible;
    margin-left: 0;
  }
  @media (hover: none) {
    .end :global(.fp-iconbtn) {
      opacity: 1;
    }
    .end :global(.fp-row-actions:not(:has(.fp-btn))) {
      max-width: none;
      overflow: visible;
      margin-left: 0;
    }
    .end :global(.fp-row-actions:has(.fp-btn) .fp-menu) {
      max-width: none;
      overflow: visible;
      margin-left: 0;
    }
  }
</style>
