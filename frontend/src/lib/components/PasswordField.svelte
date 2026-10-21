<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import Eye from "@lucide/svelte/icons/eye";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import { m } from "$lib/paraglide/messages";
  import IconButton from "./IconButton.svelte";

  interface Props extends Omit<HTMLInputAttributes, "size" | "type"> {
    label: string;
    value?: string;
    hint?: string;
    /** When set, replaces the hint and marks the field invalid. */
    error?: string;
    /** The input element, so the owner can put focus back after a failed attempt. */
    input?: HTMLInputElement;
  }

  let { label, value = $bindable(""), hint, error, input = $bindable(), id: idProp, ...rest }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `password-${uid}`);
  const messageId = $derived(`${id}-msg`);

  // The password is hidden by default; the eye button toggles it for this field only.
  let visible = $state(false);
</script>

<div class="fp-field">
  <label class="fp-label" for={id}>{label}</label>
  <div class={["fp-control", error && "fp-control--error"]}>
    <input
      {id}
      bind:this={input}
      class="fp-input"
      type={visible ? "text" : "password"}
      bind:value
      aria-invalid={error ? true : undefined}
      aria-describedby={error || hint ? messageId : undefined}
      autocomplete="off"
      spellcheck="false"
      {...rest}
    />
    <IconButton
      icon={visible ? EyeOff : Eye}
      size="sm"
      label={visible ? m.ledger_password_hide() : m.ledger_password_show()}
      aria-pressed={visible}
      onclick={() => (visible = !visible)}
    />
  </div>
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId} role="alert"
      ><CircleAlert class="fp-ico fp-ico--sm" aria-hidden="true" />{error}</span
    >
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>
