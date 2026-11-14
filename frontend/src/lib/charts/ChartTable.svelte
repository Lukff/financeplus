<script lang="ts">
  import TextLink from "$lib/components/TextLink.svelte";
  import type { ChartTable } from "./chartData";

  interface Props {
    table: ChartTable;
    label: string;
    /** Called with the row key when a row is activated; makes rows keyboard reachable buttons. */
    onselect?: (key: string) => void;
  }

  let { table, label, onselect }: Props = $props();
</script>

<div class="wrap">
  <table class="fp-htable" aria-label={label}>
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
              <TextLink onclick={() => onselect(row.key)}>{row.label}</TextLink>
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
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  td.num {
    color: var(--ink);
  }
</style>
