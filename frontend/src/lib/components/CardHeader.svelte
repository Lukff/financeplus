<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLAttributes<HTMLElement>, "children" | "title"> {
    title: string;
    /** Heading level of the title (the Home cards are `h2`, the cards inside a report are `h3`). */
    level?: 2 | 3;
    /** `id` of the heading, for the card's `aria-labelledby`. */
    titleId?: string;
    /** One muted line under the title (the period, the month). */
    subtitle?: string;
    /** The end of the head: a total (an `Amount`) or actions ("Ver como tabela", "Expandir"). It never shrinks. */
    aside?: Snippet;
  }

  let { title, level = 2, titleId, subtitle, aside, class: className, ...rest }: Props = $props();
</script>

<header class={["card-head", className]} {...rest}>
  <div class="heading">
    <svelte:element this={`h${level}`} class="fp-card-title" id={titleId}>{title}</svelte:element>
    {#if subtitle}<span class="fp-card-label">{subtitle}</span>{/if}
  </div>
  {#if aside}<div class="aside">{@render aside()}</div>{/if}
</header>

<style>
  .card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .heading {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .aside {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    flex: 0 0 auto;
  }
</style>
