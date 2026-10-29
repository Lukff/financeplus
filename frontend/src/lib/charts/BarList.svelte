<script lang="ts">
  // Horizontal ranked bars: label, value and share of the total, longest first. Plain HTML, so
  // every row is a real button (Tab, plus the arrow keys to move between rows) and screen readers
  // get the same words the eye gets.
  import { m } from "$lib/paraglide/messages";
  import { formatBRL } from "$lib/format";
  import { tagColor } from "./chartColors";
  import { formatShare, nextIndex, sumValues, type BarListItem, type ChartSelection } from "./chartData";

  interface Props {
    items: BarListItem[];
    /** What the shares are measured against; defaults to the sum of the items. */
    total?: number;
    /** Called with the picked item (click, Enter or Space). Without it the rows are not buttons. */
    onselect?: (selection: ChartSelection) => void;
    /** Amount formatter, centavos in. */
    format?: (centavos: number) => string;
    ariaLabel?: string;
  }

  let { items, total, onselect, format = (c) => formatBRL(c), ariaLabel }: Props = $props();

  const ranked = $derived([...items].sort((a, b) => b.value - a.value));
  const grandTotal = $derived(total ?? sumValues(items.map((i) => i.value)));
  const largest = $derived(Math.max(0, ...ranked.map((i) => Math.abs(i.value))));

  let list: HTMLUListElement | undefined = $state();

  function width(item: BarListItem): string {
    return largest > 0 ? `${Math.max(2, (Math.abs(item.value) / largest) * 100)}%` : "0%";
  }

  function onkeydown(event: KeyboardEvent) {
    if (!onselect || !list) return;
    const rows = Array.from(list.querySelectorAll<HTMLButtonElement>("button.row"));
    const current = rows.indexOf(document.activeElement as HTMLButtonElement);
    const target = nextIndex(event.key, current < 0 ? null : current, rows.length);
    if (target == null) return;
    event.preventDefault();
    rows[target]?.focus();
  }
</script>

<!-- The arrow keys only move focus between the row buttons inside (they are the interactive parts). -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<ul class="list" bind:this={list} aria-label={ariaLabel} {onkeydown}>
  {#each ranked as item (item.key)}
    {@const share = formatShare(item.value, grandTotal)}
    {@const text = m.chart_item_label({ label: item.label, value: format(item.value), share })}
    <li>
      {#if onselect}
        <button type="button" class="row" aria-label={text} onclick={() => onselect({ key: item.key })}>
          {@render row(item, share)}
        </button>
      {:else}
        <div class="row" role="group" aria-label={text}>
          {@render row(item, share)}
        </div>
      {/if}
    </li>
  {/each}
</ul>

{#snippet row(item: BarListItem, share: string)}
  <span class="top" aria-hidden="true">
    <span class="label">{item.label}</span>
    <span class="value">{format(item.value)}</span>
    <span class="share">{share}</span>
  </span>
  <span class="track" aria-hidden="true">
    <span class="fill" style:width={width(item)} style:background={item.color ?? tagColor(1)}></span>
  </span>
{/snippet}

<style>
  .list {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .row {
    display: flex;
    flex-direction: column;
    gap: 6px;
    width: 100%;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--ink);
    font: inherit;
    text-align: left;
  }
  button.row {
    cursor: pointer;
  }
  button.row:hover {
    background: var(--surface-hover);
  }
  button.row:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  .top {
    display: flex;
    align-items: baseline;
    gap: var(--space-3);
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 13px;
    font-weight: 700;
  }
  .value {
    font-size: 13px;
    font-weight: 800;
    font-variant-numeric: tabular-nums;
  }
  .share {
    min-width: 48px;
    text-align: right;
    font-size: 12px;
    font-weight: 600;
    color: var(--ink-muted);
    font-variant-numeric: tabular-nums;
  }
  .track {
    display: block;
    height: 8px;
    border-radius: var(--radius-pill);
    background: var(--surface-sunken);
    overflow: hidden;
  }
  .fill {
    display: block;
    height: 100%;
    border-radius: var(--radius-pill);
  }
</style>
