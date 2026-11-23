<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAnchorAttributes, HTMLAttributes, HTMLButtonAttributes } from "svelte/elements";
  import { badgeClasses, type BadgeTone } from "$lib/atoms";

  interface Props extends Omit<HTMLAnchorAttributes, "children" | "onclick"> {
    /** Pomar tones only; none is the neutral badge. */
    tone?: BadgeTone;
    /** When set the badge is a link (`<a>`, no underline); otherwise a `<span>`. */
    href?: string;
    /** When set (and no `href`) the badge is a `<button type="button">`. */
    onclick?: HTMLButtonAttributes["onclick"];
    children?: Snippet;
  }

  let { tone, href, onclick, children, class: className, ...rest }: Props = $props();

  const classes = $derived([...badgeClasses(tone), className]);
</script>

{#if href}
  <a class={classes} {href} style:text-decoration="none" {...rest}>{@render children?.()}</a>
{:else if onclick}
  <button type="button" class={[...classes, "as-button"]} {onclick} {...rest as HTMLButtonAttributes}
    >{@render children?.()}</button
  >
{:else}
  <span class={classes} {...rest as HTMLAttributes<HTMLSpanElement>}>{@render children?.()}</span>
{/if}

<style>
  /* A badge that opens something keeps the badge look (size and weight from fp-badge). */
  .as-button {
    flex: none;
    border: 0;
    font-family: inherit;
    cursor: pointer;
  }
</style>
