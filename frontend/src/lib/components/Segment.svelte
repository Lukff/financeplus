<script lang="ts" module>
  export interface SegmentOption {
    value: string;
    label: string;
  }
</script>

<script lang="ts">
  // Up to five short options; the group is as wide as its buttons, never stretched.
  interface Props {
    options: SegmentOption[];
    value: string;
    labelledby?: string;
    label?: string;
    onchange?: (value: string) => void;
  }

  let { options, value = $bindable(), labelledby, label, onchange }: Props = $props();
</script>

<div class="fp-segment segment" role="group" aria-labelledby={labelledby} aria-label={labelledby ? undefined : label}>
  {#each options as o (o.value)}
    <button
      type="button"
      aria-pressed={o.value === value}
      onclick={() => {
        value = o.value;
        onchange?.(o.value);
      }}>{o.label}</button
    >
  {/each}
</div>

<style>
  .segment {
    width: max-content;
    max-width: 100%;
  }
</style>
