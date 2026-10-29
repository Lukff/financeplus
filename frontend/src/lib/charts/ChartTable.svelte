<script lang="ts">
  import type { ChartTable } from "./chartData";

  interface Props {
    table: ChartTable;
    /** Accessible name of the table (usually the card title). */
    label: string;
    /** Called with the row key when a row is activated; makes rows keyboard reachable buttons. */
    onselect?: (key: string) => void;
  }

  let { table, label, onselect }: Props = $props();
</script>

<div class="wrap">
  <table aria-label={label}>
    <thead>
      <tr>
        {#each table.columns as column, i (i)}
          <th scope="col" class={i > 0 ? "num" : ""}>{column}</th>
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each table.rows as row (row.key)}
        <tr>
          <th scope="row">
            {#if onselect}
              <button type="button" class="link" onclick={() => onselect(row.key)}>{row.label}</button>
            {:else}
              {row.label}
            {/if}
          </th>
          {#each row.cells as cell, i (i)}
            <td class="num">{cell}</td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .wrap {
    overflow-x: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }
  th,
  td {
    padding: 8px 10px;
    text-align: left;
    border-bottom: 1px solid var(--line);
    white-space: nowrap;
  }
  thead th {
    color: var(--ink-muted);
    font-weight: 700;
    font-size: 12px;
  }
  tbody th {
    font-weight: 600;
    color: var(--ink);
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  td.num {
    color: var(--ink);
  }
  .link {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-weight: 600;
    color: var(--accent-ink);
    cursor: pointer;
    text-decoration: underline;
    text-underline-offset: 2px;
  }
</style>
