<script lang="ts" module>
  export interface GridOption {
    value: string;
    label: string;
    /** Button text when the label is too long; the label becomes the tooltip. */
    short?: string;
  }
</script>

<script lang="ts">
  // Many options that each need a word (account kind). Few short options: Segment; a long list: Select.
  interface Props {
    label: string;
    options: GridOption[];
    value: string;
    columns?: number;
    onchange?: (value: string) => void;
  }

  let { label, options, value = $bindable(), columns = 4, onchange }: Props = $props();
  const uid = $props.id();
</script>

<div class="fp-field">
  <span class="fp-label" id="grid-{uid}">{label}</span>
  <div class="grid" role="group" aria-labelledby="grid-{uid}" style:--cols={columns}>
    {#each options as o (o.value)}
      <button
        type="button"
        class="option"
        aria-pressed={o.value === value}
        aria-label={o.short ? o.label : undefined}
        title={o.short ? o.label : undefined}
        onclick={() => {
          value = o.value;
          onchange?.(o.value);
        }}>{o.short ?? o.label}</button
      >
    {/each}
  </div>
</div>

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(var(--cols), 1fr);
    gap: var(--space-2);
  }
  .option {
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 var(--space-2);
    height: var(--size-control);
    border: 1.5px solid var(--line-strong);
    border-radius: var(--radius-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    text-align: center;
    white-space: nowrap;
    cursor: pointer;
  }
  .option:hover {
    background: var(--surface-hover);
  }
  .option[aria-pressed="true"] {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent-ink);
  }
</style>
