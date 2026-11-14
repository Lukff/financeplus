<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLAttributes<HTMLElement>, "title"> {
    title: string;
    /** `h2` under the page title; `h3` for a section inside a card or a dialog. */
    level?: 2 | 3;
    /** The end of the head: one action or a short note. */
    aside?: Snippet;
    children: Snippet;
  }

  let { title, level = 2, aside, class: className, children, ...rest }: Props = $props();
  const id = $props.id();
</script>

<section class={["fp-section", className]} aria-labelledby={id} {...rest}>
  <div class="fp-section-head">
    <svelte:element this={`h${level}`} class="text-title-3" {id}>{title}</svelte:element>
    {#if aside}{@render aside()}{/if}
  </div>
  {@render children()}
</section>
