<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";
  import type { HTMLInputAttributes } from "svelte/elements";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";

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

  const uid = $props.id();
  const id = $derived(idProp ?? `field-${uid}`);
  const messageId = $derived(`${id}-msg`);
</script>

<div class="fp-field">
  <label class="fp-label" for={id}>{label}</label>
  <div class={["fp-control", size === "sm" && "fp-control--sm", error && "fp-control--error"]}>
    {#if Icon}<Icon class="fp-ico" aria-hidden="true" />{/if}
    <input
      {id}
      class="fp-input"
      bind:value
      aria-invalid={error ? true : undefined}
      aria-describedby={error || hint ? messageId : undefined}
      {...rest}
    />
    {#if shortcut}<kbd class="fp-kbd">{shortcut}</kbd>{/if}
  </div>
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId}><CircleAlert class="fp-ico fp-ico--sm" aria-hidden="true" />{error}</span>
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>
