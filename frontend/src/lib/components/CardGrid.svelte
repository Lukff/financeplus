<script lang="ts">
  import type { Snippet } from "svelte";

  interface Props {
    /** Cards only: each direct child is one cell, a `.fp-card` with `fp-card-body` and an optional `fp-card-foot`. */
    children: Snippet;
  }

  let { children }: Props = $props();
</script>

<div class="fp-cardgrid-area">
  <div class="fp-cardgrid">{@render children()}</div>
</div>
