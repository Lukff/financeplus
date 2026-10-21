<script lang="ts">
  export interface SelectOption {
    value: number | string;
    label: string;
    /** Options with the same group are listed together under that label. */
    group?: string;
  }

  interface Props {
    label: string;
    options: SelectOption[];
    value: number | string;
    hint?: string;
    error?: string;
    id?: string;
  }

  let { label, options, value = $bindable(), hint, error, id: idProp }: Props = $props();

  const uid = $props.id();
  const id = $derived(idProp ?? `select-${uid}`);
  const messageId = $derived(`${id}-msg`);

  const ungrouped = $derived(options.filter((o) => !o.group));
  const groups = $derived([...new Set(options.filter((o) => o.group).map((o) => o.group as string))]);

  // A native <select>: keyboard, focus and screen readers for free. The design system's searchable
  // combobox arrives with the first screen that needs search (M1-S5).
  function onchange(event: Event & { currentTarget: HTMLSelectElement }) {
    const chosen = options.find((o) => String(o.value) === event.currentTarget.value);
    if (chosen) value = chosen.value;
  }
</script>

<div class="fp-field">
  <label class="fp-label" for={id}>{label}</label>
  <div class={["fp-control", error && "fp-control--error"]}>
    <select
      {id}
      class="fp-input select"
      {onchange}
      aria-invalid={error ? true : undefined}
      aria-describedby={error || hint ? messageId : undefined}
    >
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
  {#if error}
    <span class="fp-hint fp-hint--error" id={messageId}>{error}</span>
  {:else if hint}
    <span class="fp-hint" id={messageId}>{hint}</span>
  {/if}
</div>

<style>
  .select {
    cursor: pointer;
    appearance: auto;
  }
</style>
