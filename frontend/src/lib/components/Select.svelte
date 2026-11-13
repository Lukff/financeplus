<script lang="ts" module>
  export interface SelectOption {
    value: number | string;
    label: string;
    /** Options with the same group are listed together under that label. */
    group?: string;
  }
</script>

<script lang="ts">
  import Field from "./Field.svelte";

  interface Props {
    label: string;
    options: SelectOption[];
    value: number | string;
    hint?: string;
    error?: string;
    id?: string;
  }

  let { label, options, value = $bindable(), hint, error, id: idProp }: Props = $props();

  const ungrouped = $derived(options.filter((o) => !o.group));
  const groups = $derived([...new Set(options.filter((o) => o.group).map((o) => o.group as string))]);

  // A native <select>: keyboard, focus and screen readers for free. The design system's searchable
  // combobox arrives with the first screen that needs search (M1-S5).
  function onchange(event: Event & { currentTarget: HTMLSelectElement }) {
    const chosen = options.find((o) => String(o.value) === event.currentTarget.value);
    if (chosen) value = chosen.value;
  }
</script>

<Field {label} {hint} {error} id={idProp}>
  {#snippet children(c)}
    <div class={["fp-control", error && "fp-control--error"]}>
      <select id={c.id} class="fp-input select" {onchange} aria-invalid={c.invalid} aria-describedby={c.describedBy}>
        {#each ungrouped as option (option.value)}
          <option value={String(option.value)} selected={option.value === value}>{option.label}</option>
        {/each}
        {#each groups as group (group)}
          <optgroup label={group}>
            {#each options.filter((o) => o.group === group) as option (option.value)}
              <option value={String(option.value)} selected={option.value === value}>{option.label}</option>
            {/each}
          </optgroup>
        {/each}
      </select>
    </div>
  {/snippet}
</Field>

<style>
  .select {
    cursor: pointer;
    appearance: auto;
  }
</style>
