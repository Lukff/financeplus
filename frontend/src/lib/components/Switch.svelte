<script lang="ts">
  // For options that apply at once. Selecting items, or an option in a form with Save, is a checkbox.
  interface Props {
    checked?: boolean;
    /** Describes the "on" state ("Mostrar limites"), never a question. Hidden when `hideLabel`. */
    label: string;
    description?: string;
    /** Muted text after the label. */
    note?: string;
    /** Label for screen readers only. */
    hideLabel?: boolean;
    disabled?: boolean;
    onchange?: (checked: boolean) => void;
    testid?: string;
  }

  let { checked = $bindable(false), label, description, note, hideLabel = false, disabled = false, onchange, testid }: Props = $props();

  const uid = $props.id();
  const descId = $derived(description ? `switch-${uid}-desc` : undefined);
</script>

<label class={["switch", description && "with-desc"]} data-testid={testid}>
  <input
    type="checkbox"
    class="fp-switch"
    role="switch"
    bind:checked
    {disabled}
    aria-describedby={descId}
    onchange={(e) => onchange?.(e.currentTarget.checked)}
  />
  <span class={["text", hideLabel && "fp-sr"]}>
    <span>{label}{#if note}<span class="fp-muted note">{note}</span>{/if}</span>
    {#if description}<span class="fp-hint" id={descId}>{description}</span>{/if}
  </span>
</label>

<style>
  /* Not `fp-check`: its `input` size rule would shrink the switch to a checkbox. */
  .switch {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    cursor: pointer;
  }
  .switch :global(.fp-switch) {
    flex: none;
  }
  .with-desc {
    align-items: flex-start;
  }
  .text {
    display: flex;
    flex-direction: column;
    gap: var(--space-0-5);
  }
  .note {
    margin-left: var(--space-1);
  }
</style>
