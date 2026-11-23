<script lang="ts">
  import type { OpeningDirection } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    /** Which kind of account the opening balance belongs to: a card or loan owes, the rest holds. */
    liability: boolean;
    value?: OpeningDirection;
    /** Prefix of the element ids (the dialog can show only one at a time, but keep them unique). */
    id?: string;
  }

  let { value = $bindable("usual"), liability, id: idProp }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `direction-${uid}`);
</script>

<div class="field">
  <span class="fp-label" id="{id}-label">{m.opening_direction_label()}</span>
  <div class="fp-segment group" role="group" aria-labelledby="{id}-label" aria-describedby="{id}-hint">
    <button type="button" aria-pressed={value === "usual"} onclick={() => (value = "usual")}>
      {liability ? m.opening_direction_liability_plus() : m.opening_direction_asset_plus()}
    </button>
    <button type="button" class="unusual" aria-pressed={value === "unusual"} onclick={() => (value = "unusual")}>
      {liability ? m.opening_direction_liability_minus() : m.opening_direction_asset_minus()}
    </button>
  </div>
  <span class="fp-hint" id="{id}-hint"
    >{liability ? m.opening_direction_hint_liability() : m.opening_direction_hint_asset()}</span
  >
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .group {
    width: fit-content;
    max-width: 100%;
  }
  /* The unusual choice (below zero) stands out when selected: negative color on its soft fill. */
  .group button.unusual[aria-pressed="true"] {
    background: var(--negative-soft);
    color: var(--negative);
    box-shadow: inset 0 0 0 1.5px var(--negative);
  }
  .group button {
    padding: 0 var(--space-4);
    white-space: nowrap;
  }
</style>
