<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";

  interface Props extends Omit<HTMLButtonAttributes, "children"> {
    icon: LucideIcon;
    /** Becomes `aria-label` and `title`. Required: an icon alone says nothing to a screen reader. */
    label: string;
    /** Shortcut appended to the title, e.g. "Esc". */
    shortcut?: string;
    variant?: "default" | "filled" | "soft" | "accent";
    size?: "sm" | "md";
  }

  let {
    icon: Icon,
    label,
    shortcut,
    variant = "default",
    size = "md",
    type = "button",
    class: className,
    ...rest
  }: Props = $props();
</script>

<button
  {type}
  aria-label={label}
  title={shortcut ? `${label} · ${shortcut}` : label}
  class={[
    "fp-iconbtn",
    variant !== "default" && `fp-iconbtn--${variant}`,
    size === "sm" && "fp-iconbtn--sm",
    className,
  ]}
  {...rest}
>
  <Icon class={variant === "soft" ? "fp-ico fp-ico--lg" : "fp-ico"} aria-hidden="true" />
</button>
