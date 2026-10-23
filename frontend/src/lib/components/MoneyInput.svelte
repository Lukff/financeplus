<script lang="ts">
  import { centavosFromDigits, formatBRL, formatSignedField, parseSignedMoney } from "$lib/format";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    /** Amount in centavos, or null while empty. */
    value?: number | null;
    label: string;
    hint?: string;
    error?: string;
    id?: string;
    /** Take the focus when a dialog opens (the Dialog looks for `data-autofocus`). */
    autofocus?: boolean;
    /**
     * Accept a negative amount (only the opening balance does): typing "-" toggles the sign and a
     * compact Positivo / Negativo control sits under the field. Off, the field is digits-only.
     */
    allowNegative?: boolean;
  }

  let { value = $bindable(null), label, hint, error, id: idProp, autofocus = false, allowNegative = false }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `money-${uid}`);
  const messageId = $derived(`${id}-msg`);
  // A zero cannot carry a sign by itself, so the sign typed before any digit is kept here.
  let zeroNegative = $state(false);
  $effect(() => {
    if (value === null) zeroNegative = false;
    else if (value !== 0) zeroNegative = value < 0;
  });
  const negative = $derived(allowNegative && value !== null && (value < 0 || (value === 0 && zeroNegative)));
  const shown = $derived(allowNegative ? formatSignedField(value, negative) : value === null ? "" : formatBRL(value, { symbol: false }));

  // The field fills from the right: the user types digits only and the separators appear by
  // themselves. Typing replaces the text, then the browser value is re-synced to the formatted one.
  function oninput(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget;
    if (allowNegative) {
      const parsed = parseSignedMoney(input.value);
      zeroNegative = parsed.negative;
      value = parsed.value;
      input.value = formatSignedField(parsed.value, parsed.negative);
      return;
    }
    value = centavosFromDigits(input.value);
    input.value = value === null ? "" : formatBRL(value, { symbol: false });
  }

  function setNegative(next: boolean) {
    if (next === negative) return;
    zeroNegative = next;
    if (value === null) value = 0;
    else if (value !== 0) value = -value;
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
  {#if allowNegative}
    <div class="fp-segment sign" role="group" aria-label={m.money_sign_label()}>
      <button type="button" aria-pressed={!negative} onclick={() => setNegative(false)}>{m.money_sign_positive()}</button>
      <button type="button" aria-pressed={negative} onclick={() => setNegative(true)}>{m.money_sign_negative()}</button>
    </div>
  {/if}
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId}>{error}</span>
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>

<style>
  .sign {
    width: fit-content;
    max-width: 100%;
  }
  .sign button {
    padding: 0 var(--space-4);
  }
  .fp-affix {
    color: var(--ink-muted);
    font-weight: 700;
  }
</style>
