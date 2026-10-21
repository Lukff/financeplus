<script lang="ts">
  import type { Snippet } from "svelte";
  import type { LucideIcon } from "@lucide/svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLButtonAttributes, "children"> {
    variant?: "primary" | "secondary" | "soft" | "ghost" | "quiet" | "danger";
    size?: "sm" | "md" | "lg";
    /** Lucide icon shown before the label. */
    icon?: LucideIcon;
    /** Shortcut hint shown as `fp-kbd`, e.g. "N" or "Ctrl Enter". */
    shortcut?: string;
    block?: boolean;
    children?: Snippet;
  }

  let {
    variant = "secondary",
    size = "md",
    icon: Icon,
    shortcut,
    block = false,
    type = "button",
    children,
    class: className,
    ...rest
  }: Props = $props();
</script>

<button
  {type}
  class={["fp-btn", `fp-btn--${variant}`, size !== "md" && `fp-btn--${size}`, block && "fp-btn--block", className]}
  {...rest}
>
  {#if Icon}<Icon class="fp-ico" aria-hidden="true" />{/if}
  {@render children?.()}
  {#if shortcut}<kbd class="fp-kbd">{shortcut}</kbd>{/if}
</button>
