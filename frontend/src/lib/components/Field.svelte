<script lang="ts">
  // Controls inside a Field keep the `fp-control` height and radius so fields side by side line up.
  import type { Snippet } from "svelte";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";

  export interface FieldControl {
    id: string;
    describedBy: string | undefined;
    invalid: true | undefined;
  }

  interface Props {
    label: string;
    hint?: string;
    /** Replaces the hint and marks the control invalid. */
    error?: string;
    id?: string;
    hideLabel?: boolean;
    class?: string;
    children: Snippet<[FieldControl]>;
  }

  let { label, hint, error, id: idProp, hideLabel = false, class: className, children }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `field-${uid}`);
  const messageId = $derived(`${id}-msg`);
  const control = $derived<FieldControl>({
    id,
    describedBy: error || hint ? messageId : undefined,
    invalid: error ? true : undefined,
  });
</script>

<div class={["fp-field", className]}>
  <label class={["fp-label", hideLabel && "fp-sr"]} for={id}>{label}</label>
  {@render children(control)}
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId}
      ><CircleAlert class="fp-ico fp-ico--sm" aria-hidden="true" />{error}</span
    >
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>
