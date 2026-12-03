<script lang="ts" module>
  export interface SelectOption {
    value: number | string;
    label: string;
    /** Options with the same group are listed together under that label. */
    group?: string;
  }
</script>

<script lang="ts">
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Field from "./Field.svelte";

  interface Props {
    label: string;
    options: SelectOption[];
    value: number | string;
    hint?: string;
    error?: string;
    id?: string;
    hideLabel?: boolean;
    size?: "sm" | "md";
    class?: string;
  }

  let {
    label,
    options,
    value = $bindable(),
    hint,
    error,
    id: idProp,
    hideLabel = false,
    size = "md",
    class: className,
  }: Props = $props();

  const ungrouped = $derived(options.filter((o) => !o.group));
  const groups = $derived([...new Set(options.filter((o) => o.group).map((o) => o.group as string))]);
  // The options' `selected` stops counting once the user has chosen; the select's own value does not.
  // Left unset when nothing matches, so the first option keeps showing.
  const current = $derived(options.some((o) => o.value === value) ? String(value) : undefined);

  function onchange(event: Event & { currentTarget: HTMLSelectElement }) {
    const chosen = options.find((o) => String(o.value) === event.currentTarget.value);
    if (chosen) value = chosen.value;
  }
</script>

<Field {label} {hint} {error} id={idProp} {hideLabel} class={className}>
  {#snippet children(c)}
    <div class={["fp-control", size === "sm" && "fp-control--sm", error && "fp-control--error"]}>
      <select
        id={c.id}
        class="fp-input"
        value={current}
        {onchange}
        aria-invalid={c.invalid}
        aria-describedby={c.describedBy}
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
      <ChevronDown class="fp-ico fp-ico--sm" aria-hidden="true" />
    </div>
  {/snippet}
</Field>
