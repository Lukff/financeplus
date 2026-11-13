<script lang="ts">
  // The shell around a LayerChart chart: a sized, themed box, keyboard focus handled by the chart
  // component through the forwarded handlers, and a live readout for assistive technology (the
  // drawing itself is hidden from it, since the same data is in the table).
  import type { Snippet } from "svelte";
  import "./charts.css";

  interface Props {
    ariaLabel: string;
    height: number;
    /** Keyboard usage, announced after the name. */
    hint: string;
    /** What the focused category says, announced politely as it changes. */
    readout?: string;
    onkeydown?: (event: KeyboardEvent) => void;
    onblur?: () => void;
    children: Snippet;
  }

  let { ariaLabel, height, hint, readout = "", onkeydown, onblur, children }: Props = $props();
</script>

<!-- A focusable group: the arrow keys walk the categories (see the chart components). -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="fp-chart frame" role="group" aria-label={`${ariaLabel}. ${hint}`} tabindex="0" style:height={`${height}px`} {onkeydown} {onblur}>
  <div class="plot" aria-hidden="true">
    {@render children()}
  </div>
  <p class="fp-sr" aria-live="polite">{readout}</p>
</div>

<style>
  .frame {
    border-radius: var(--radius-md);
  }
  .frame:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .plot {
    position: relative;
    width: 100%;
    height: 100%;
  }
</style>
