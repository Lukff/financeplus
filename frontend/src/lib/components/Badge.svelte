<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAnchorAttributes, HTMLAttributes } from "svelte/elements";
  import { badgeClasses, type BadgeTone } from "$lib/atoms";

  interface Props extends Omit<HTMLAnchorAttributes, "children"> {
    /** Pomar tones only; none is the neutral badge. */
    tone?: BadgeTone;
    /** When set the badge is a link (`<a>`, no underline); otherwise a `<span>`. */
    href?: string;
    children?: Snippet;
  }

  let { tone, href, children, class: className, ...rest }: Props = $props();

  const classes = $derived([...badgeClasses(tone), className]);
</script>

{#if href}
  <a class={classes} {href} style:text-decoration="none" {...rest}>{@render children?.()}</a>
{:else}
  <span class={classes} {...(rest as HTMLAttributes<HTMLSpanElement>)}>{@render children?.()}</span>
{/if}
