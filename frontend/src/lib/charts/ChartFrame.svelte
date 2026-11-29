<script lang="ts">
  // Visual drawing is hidden from assistive technology because the same data is exposed as a table.
  import type { Snippet } from "svelte";
  import "./charts.css";

  interface Props {
    ariaLabel: string;
    height: number;
    /** Grows past `height` to take the room left in a taller flex column. */
    fill?: boolean;
    /** Keyboard usage, announced after the name. */
    hint: string;
    /** What the focused category says, announced politely as it changes. */
    readout?: string;
    onkeydown?: (event: KeyboardEvent) => void;
    onblur?: () => void;
    children: Snippet;
  }

  let { ariaLabel, height, fill = false, hint, readout = "", onkeydown, onblur, children }: Props = $props();
</script>

<!-- A focusable group: the arrow keys walk the categories (see the chart components). -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class="fp-chart frame"
  class:fill
  role="group"
  aria-label={`${ariaLabel}. ${hint}`}
  tabindex="0"
  style:height={fill ? undefined : `${height}px`}
  style:flex-basis={fill ? `${height}px` : undefined}
  {onkeydown}
  {onblur}
>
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
  .fill {
    flex-grow: 1;
    flex-shrink: 0;
  }
  /* Out of the flow, so the drawing never feeds the height it is measured from. */
  .fill .plot {
    position: absolute;
    inset: 0;
    height: auto;
  }
</style>
