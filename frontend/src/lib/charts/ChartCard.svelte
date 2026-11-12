<script lang="ts">
  import type { Snippet } from "svelte";
  import ChartColumn from "@lucide/svelte/icons/chart-column";
  import Maximize2 from "@lucide/svelte/icons/maximize-2";
  import Table from "@lucide/svelte/icons/table";
  import { m } from "$lib/paraglide/messages";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import ChartTable from "./ChartTable.svelte";
  import type { ChartSeries, ChartTable as ChartTableData } from "./chartData";

  interface Props {
    title: string;
    /** The period the chart covers, as text ("Últimos 6 meses"). */
    period?: string;
    /** The same data as the chart, as an accessible table; the "Ver como tabela" toggle shows it. */
    table: ChartTableData;
    /** Series (or items) named in the text legend. Omit for charts that label themselves. */
    legend?: ChartSeries[];
    loading?: boolean;
    /** No data to draw: shows the empty state instead of the chart. */
    empty?: boolean;
    emptyTitle?: string;
    emptyText?: string;
    /** Picking a row of the table (when it is shown) reports its key like the chart does. */
    onselect?: (key: string) => void;
    /** The chart itself. */
    children: Snippet;
  }

  let { title, period, table, legend = [], loading = false, empty = false, emptyTitle, emptyText, onselect, children }: Props = $props();

  let showTable = $state(false);
  /** The chart opened full width in a dialog, with its table below. */
  let expanded = $state(false);
  const titleId = $props.id();
  const canToggle = $derived(!loading && !empty);
</script>

<section class="fp-card card" aria-labelledby={titleId} aria-busy={loading}>
  <header>
    <div class="heading">
      <h3 class="fp-card-title" id={titleId}>{title}</h3>
      {#if period}<span class="fp-card-label">{period}</span>{/if}
    </div>
    {#if canToggle}
      <div class="tools">
        <Button variant="quiet" size="sm" icon={showTable ? ChartColumn : Table} aria-pressed={showTable} onclick={() => (showTable = !showTable)}>
          {showTable ? m.chart_view_chart() : m.chart_view_table()}
        </Button>
        <IconButton icon={Maximize2} size="sm" label={m.chart_expand()} data-testid="chart-expand" onclick={() => (expanded = true)} />
      </div>
    {/if}
  </header>

  {#if loading}
    <div class="loading" role="status">
      <span class="fp-sr">{m.chart_loading()}</span>
      <div class="skeleton" aria-hidden="true"></div>
    </div>
  {:else if empty}
    <EmptyState icon={ChartColumn} tone="neutral" title={emptyTitle ?? m.chart_empty_title()} text={emptyText ?? m.chart_empty_text()} />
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
</section>

<Dialog bind:open={expanded} title={title} full>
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
  .tools {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    flex: 0 0 auto;
  }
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
  header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .heading {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-4);
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 12px;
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
