<script lang="ts">
  import { Tooltip } from "layerchart";
  import type { TooltipContent } from "./chartData";

  interface Props {
    context: any;
    /** Returns null to hide the tooltip for a datum. */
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
