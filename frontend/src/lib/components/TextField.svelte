<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";
  import type { HTMLInputAttributes } from "svelte/elements";
  import Field from "./Field.svelte";

  interface Props extends Omit<HTMLInputAttributes, "size"> {
    label: string;
    value?: string;
    hint?: string;
    /** When set, replaces the hint and marks the field invalid. */
    error?: string;
    icon?: LucideIcon;
    /** Shortcut hint shown as `fp-kbd` at the end of the field, e.g. "/". */
    shortcut?: string;
    size?: "sm" | "md";
  }

  let {
    label,
    value = $bindable(""),
    hint,
    error,
    icon: Icon,
    shortcut,
    size = "md",
    id: idProp,
    ...rest
  }: Props = $props();
</script>

<Field {label} {hint} {error} id={idProp ?? undefined}>
  {#snippet children(c)}
    <div class={["fp-control", size === "sm" && "fp-control--sm", error && "fp-control--error"]}>
      {#if Icon}<Icon class="fp-ico" aria-hidden="true" />{/if}
      <input
        id={c.id}
        class="fp-input"
        bind:value
        aria-invalid={c.invalid}
        aria-describedby={c.describedBy}
        {...rest}
      />
      {#if shortcut}<kbd class="fp-kbd">{shortcut}</kbd>{/if}
    </div>
  {/snippet}
</Field>
