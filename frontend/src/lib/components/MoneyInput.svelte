<script lang="ts">
  import { centavosFromDigits, formatBRL } from "$lib/format";

  interface Props {
    /** Amount in centavos, or null while empty. */
    value?: number | null;
    label: string;
    hint?: string;
    error?: string;
    id?: string;
    /** Take the focus when a dialog opens (the Dialog looks for `data-autofocus`). */
    autofocus?: boolean;
  }

  let { value = $bindable(null), label, hint, error, id: idProp, autofocus = false }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `money-${uid}`);
  const messageId = $derived(`${id}-msg`);
  const shown = $derived(value === null ? "" : formatBRL(value, { symbol: false }));

  // The field fills from the right: the user types digits only and the separators appear by
  // themselves. Typing replaces the text, then the browser value is re-synced to the formatted one.
  function oninput(event: Event & { currentTarget: HTMLInputElement }) {
    value = centavosFromDigits(event.currentTarget.value);
    event.currentTarget.value = value === null ? "" : formatBRL(value, { symbol: false });
  }
</script>

<div class="fp-field">
  <label class="fp-label" for={id}>{label}</label>
  <div class={["fp-control", error && "fp-control--error"]}>
    <span class="fp-affix" aria-hidden="true">R$</span>
    <input
      {id}
      class="fp-input fp-input--num"
      inputmode="decimal"
      autocomplete="off"
      placeholder="0,00"
      value={shown}
      data-autofocus={autofocus ? "" : undefined}
      {oninput}
      aria-invalid={error ? true : undefined}
      aria-describedby={error || hint ? messageId : undefined}
    />
  </div>
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId}>{error}</span>
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>

<style>
  .fp-affix {
    color: var(--ink-muted);
    font-weight: 700;
  }
</style>
