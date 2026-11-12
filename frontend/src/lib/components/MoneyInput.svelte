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
    /**
     * Presentation only: "negative" shows the typed digits as a negative amount (negative color,
     * a leading U+2212 before the currency). The value stays the positive digits typed.
     */
    tone?: "negative";
    /** Screen-reader description of the tone (color is never the only signal). */
    toneNote?: string;
    /** "lg": the main amount of a dialog (text-amount-lg); "md": secondary amounts. */
    size?: "md" | "lg";
  }

  let { value = $bindable(null), label, hint, error, id: idProp, autofocus = false, tone, toneNote, size = "md" }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `money-${uid}`);
  const messageId = $derived(`${id}-msg`);
  const toneId = $derived(`${id}-tone`);
  const describedBy = $derived([error || hint ? messageId : "", tone && toneNote ? toneId : ""].filter(Boolean).join(" ") || undefined);
  const shown = $derived(value === null ? "" : formatBRL(value, { symbol: false }));

  // The field fills from the right: the user types digits only and the separators appear by
  // themselves. Typing replaces the text, then the browser value is re-synced to the formatted one.
  function oninput(event: Event & { currentTarget: HTMLInputElement }) {
    value = centavosFromDigits(event.currentTarget.value);
    event.currentTarget.value = value === null ? "" : formatBRL(value, { symbol: false });
  }
</script>

<div class="fp-field money">
  <label class="fp-label" for={id}>{label}</label>
  <div class={["fp-control", error && "fp-control--error", size === "lg" && "fp-money money-lg"]} data-tone={tone} data-size={size}>
    <span class="fp-affix" aria-hidden="true">{tone === "negative" ? "−R$" : "R$"}</span>
    <input
      {id}
      class={["fp-input fp-input--num", size === "lg" && "text-amount-lg"]}
      inputmode="decimal"
      autocomplete="off"
      placeholder="0,00"
      value={shown}
      data-autofocus={autofocus ? "" : undefined}
      {oninput}
      aria-invalid={error ? true : undefined}
      aria-describedby={describedBy}
    />
  </div>
  {#if tone && toneNote}<span class="fp-sr" id={toneId}>{toneNote}</span>{/if}
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId}>{error}</span>
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>

<style>
  /* Anchors the visually hidden tone note (.fp-sr is absolutely positioned). */
  .money {
    position: relative;
  }
  .fp-affix {
    color: var(--ink-muted);
    font-weight: 700;
  }
  /* Main amount of a dialog: the Pomar's .fp-money field (52 px, radius-lg) with the number at
     text-amount-lg (30 px), as the UX1 proposal "campo de valor" asks. .fp-money sets 24 px on the
     input and the class alone loses to it, so the text-amount-lg values are repeated here. */
  .money-lg .fp-input.text-amount-lg {
    font-size: 30px;
    line-height: 36px;
    letter-spacing: -0.02em;
  }
  .fp-control[data-tone="negative"] {
    background: var(--negative-soft);
  }
  .fp-control[data-tone="negative"] .fp-affix,
  .fp-control[data-tone="negative"] .fp-input {
    color: var(--negative);
  }
</style>
