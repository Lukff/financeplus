<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";

  interface Props extends HTMLAttributes<HTMLElement> {
    /** `wide` (20 px) for summary and setup screens, `work` (12 px) around lists and forms, `none` for a table card. */
    pad?: "wide" | "work" | "none";
    /** Centers the content: a card holding only an EmptyState. */
    center?: boolean;
    /** `section` when the card is a titled region of the page. */
    as?: "div" | "section";
    children: Snippet;
  }

  let { pad = "wide", center = false, as = "div", class: className, children, ...rest }: Props = $props();
</script>

<svelte:element
  this={as}
  class={[
    "fp-card",
    pad === "wide" && "fp-card--wide",
    pad === "work" && "fp-card--work",
    pad === "none" && "fp-table-card",
    center && "fp-card--center",
    className,
  ]}
  {...rest}
>
  {@render children()}
</svelte:element>
