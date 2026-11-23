<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAnchorAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLAnchorAttributes, "children" | "onclick"> {
    /** A link when set; otherwise a button that looks like a link. */
    href?: string;
    onclick?: (event: MouseEvent) => void;
    /** "name": a name that opens its place (an account, an entry), in the text color. */
    tone?: "action" | "name";
    /** One line, "…" when it does not fit. */
    truncate?: boolean;
    children: Snippet;
  }

  let { href, onclick, tone = "action", truncate = false, class: className, children, ...rest }: Props = $props();
  const classes = $derived(["link", tone, truncate && "truncate", className]);
</script>

{#if href}
  <a class={classes} {href} {onclick} {...rest}>{@render children()}</a>
{:else}
  <button type="button" class={classes} {onclick} aria-label={rest["aria-label"]} title={rest.title}
    >{@render children()}</button
  >
{/if}

<style>
  .link {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    text-align: inherit;
    text-decoration: none;
    text-underline-offset: 2px;
    cursor: pointer;
  }
  .link:hover,
  .link:focus-visible {
    text-decoration: underline;
  }
  .action {
    color: var(--accent-ink);
  }
  .name {
    color: inherit;
  }
  .truncate {
    display: block;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
