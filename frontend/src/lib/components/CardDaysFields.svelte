<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import Select from "$lib/components/Select.svelte";

  /** 0 means "not set yet"; 1 to 31 are the days of the month. */
  let { closingDay = $bindable(0), dueDay = $bindable(0) }: { closingDay?: number; dueDay?: number } = $props();

  const days = $derived([
    { value: 0, label: m.card_day_none() },
    ...Array.from({ length: 31 }, (_, i) => ({ value: i + 1, label: String(i + 1) })),
  ]);
</script>

<div class="days">
  <Select label={m.card_closing_day_label()} options={days} bind:value={closingDay} id="card-closing-day" />
  <Select label={m.card_due_day_label()} options={days} bind:value={dueDay} id="card-due-day" />
</div>
<p class="fp-hint hint">{m.card_days_hint()}</p>

<style>
  .days {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-4);
  }
  .hint {
    margin: 0;
  }
</style>
