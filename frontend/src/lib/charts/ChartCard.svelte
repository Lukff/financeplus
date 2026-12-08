<script lang="ts">
  import type { Snippet } from "svelte";
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import Maximize2 from "@lucide/svelte/icons/maximize-2";
  import Table from "@lucide/svelte/icons/table";
  import { m } from "$lib/paraglide/messages";
  import Button from "$lib/components/Button.svelte";
  import CardHeader from "$lib/components/CardHeader.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import ChartTable from "./ChartTable.svelte";
  import type { ChartSeries, ChartTable as ChartTableData } from "./chartData";

  interface Props {
    title: string;
    period?: string;
    table: ChartTableData;
    /** Series (or items) named in the text legend. Omit for charts that label themselves. */
    legend?: ChartSeries[];
    loading?: boolean;
    empty?: boolean;
    emptyTitle?: string;
    emptyText?: string;
    /** Picking a row of the table (when it is shown) reports its key like the chart does. */
    onselect?: (key: string) => void;
    testid?: string;
    /** The card's own link, kept at the bottom; shown with the data only. */
    footer?: Snippet;
    children: Snippet;
  }

  let {
    title,
    period,
    table,
    legend = [],
    loading = false,
    empty = false,
    emptyTitle,
    emptyText,
    onselect,
    testid,
    footer,
    children,
  }: Props = $props();

  let showTable = $state(false);
  let expanded = $state(false);
  const titleId = $props.id();
  const canToggle = $derived(!loading && !empty);
</script>

<section class="fp-card card" aria-labelledby={titleId} aria-busy={loading} data-testid={testid}>
  <CardHeader level={3} {title} {titleId} subtitle={period}>
    {#snippet aside()}
      {#if canToggle}
        <Button
          variant="quiet"
          size="sm"
          icon={showTable ? ChartColumn : Table}
          aria-pressed={showTable}
          onclick={() => (showTable = !showTable)}
        >
          {showTable ? m.chart_view_chart() : m.chart_view_table()}
        </Button>
        <IconButton
          icon={Maximize2}
          size="sm"
          label={m.chart_expand()}
          data-testid="chart-expand"
          onclick={() => (expanded = true)}
        />
      {/if}
    {/snippet}
  </CardHeader>

  <div class="fp-card-body">
    {#if loading}
      <div class="loading" role="status">
        <span class="fp-sr">{m.chart_loading()}</span>
        <div class="skeleton" aria-hidden="true"></div>
      </div>
    {:else if empty}
      <EmptyState
        icon={ChartColumn}
        tone="neutral"
        title={emptyTitle ?? m.chart_empty_title()}
        text={emptyText ?? m.chart_empty_text()}
      />
    {:else}
      {#if showTable}
        <ChartTable {table} label={title} {onselect} />
      {:else}
        {@render children()}
        {#if legend.length}
          <ul class="legend" aria-label={m.chart_legend()}>
            {#each legend as item (item.key)}
              <li><span class="swatch" style:background={item.color} aria-hidden="true"></span>{item.label}</li>
            {/each}
          </ul>
        {/if}
      {/if}
    {/if}
  </div>
  {#if footer && !loading && !empty}
    <div class="fp-card-foot">{@render footer()}</div>
  {/if}
</section>

<Dialog bind:open={expanded} {title} full>
  <div class="expanded" data-testid="chart-expanded">
    {#if period}<span class="fp-card-label">{period}</span>{/if}
    {@render children()}
    {#if legend.length}
      <ul class="legend" aria-label={m.chart_legend()}>
        {#each legend as item (item.key)}
          <li><span class="swatch" style:background={item.color} aria-hidden="true"></span>{item.label}</li>
        {/each}
      </ul>
    {/if}
    <ChartTable {table} label={title} {onselect} />
  </div>
</Dialog>

<style>
  .expanded {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    min-width: 0;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-width: 0;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-4);
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .legend li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .swatch {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    flex: 0 0 auto;
  }
  .loading {
    min-height: 160px;
    display: flex;
  }
  .skeleton {
    flex: 1;
    min-height: 160px;
    border-radius: var(--radius-md);
    background: linear-gradient(90deg, var(--surface-sunken), var(--surface-hover), var(--surface-sunken));
    background-size: 200% 100%;
    animation: shimmer 1.4s linear infinite;
  }
  @keyframes shimmer {
    to {
      background-position: -200% 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .skeleton {
      animation: none;
    }
  }
</style>
