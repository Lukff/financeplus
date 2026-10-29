<script lang="ts">
  // The one tooltip every LayerChart-based chart uses, so they all read the same: a header (the
  // month or point) and one row per series, with the amount already formatted by the caller.
  import { Tooltip } from "layerchart";
  import type { TooltipContent } from "./chartData";

  interface Props {
    /** The LayerChart context given to the chart's `tooltip` snippet. */
    context: any;
    /** Turns the hovered (or keyboard-focused) data row into what the tooltip shows. */
    describe: (datum: any) => TooltipContent | null;
  }

  let { context, describe }: Props = $props();
</script>

<Tooltip.Root {context}>
  {#snippet children({ data })}
    {@const content = describe(data)}
    {#if content}
      <Tooltip.Header value={content.title} />
      <Tooltip.List>
        {#each content.rows as row (row.key)}
          <Tooltip.Item label={row.label} value={row.value} color={row.color} valueAlign="right" />
        {/each}
      </Tooltip.List>
    {/if}
  {/snippet}
</Tooltip.Root>
