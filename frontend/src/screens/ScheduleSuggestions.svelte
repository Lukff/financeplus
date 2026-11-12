<script lang="ts">
  import Lightbulb from "@lucide/svelte/icons/lightbulb";
  import { ScheduleService } from "$bindings";
  import type { DismissedView, ScheduleSuggestionView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import type { Rule } from "$lib/recurrence";
  import { describeRule, type Adjust } from "$lib/schedule";
  import { toasts } from "$lib/toasts.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ListRow from "$lib/components/ListRow.svelte";
  import ScheduleDialog from "./ScheduleDialog.svelte";

  interface Props {
    /** Tells the screen how many suggestions there are, for the tab label. */
    oncount?: (n: number) => void;
  }

  let { oncount }: Props = $props();

  let found = $state<ScheduleSuggestionView[]>([]);
  let dismissed = $state<DismissedView[]>([]);
  let searched = $state(false);
  let searching = $state(false);
  let error = $state("");
  let formOpen = $state(false);
  let picked = $state.raw<ScheduleSuggestionView | null>(null);

  async function search() {
    searching = true;
    error = "";
    try {
      [found, dismissed] = await Promise.all([ScheduleService.Suggestions().then((r) => r ?? []), ScheduleService.Dismissed().then((r) => r ?? [])]);
      searched = true;
      oncount?.(found.length);
    } catch (e) {
      error = errorMessage(e);
    } finally {
      searching = false;
    }
  }

  // The search runs when the tab opens: it only reads.
  $effect(() => {
    void quickEntry.saved;
    search();
  });

  function name(s: ScheduleSuggestionView): string {
    return s.payeeName || s.description;
  }

  function amountText(s: ScheduleSuggestionView): string {
    return s.amountState === "estimated" ? m.sugg_amount_estimated({ amount: formatBRL(s.amount) }) : formatBRL(s.amount);
  }

  const confidence: Record<string, () => string> = {
    high: () => m.sugg_confidence_high(),
    medium: () => m.sugg_confidence_medium(),
    low: () => m.sugg_confidence_low(),
  };

  function create(s: ScheduleSuggestionView) {
    picked = s;
    formOpen = true;
  }

  async function ignore(s: ScheduleSuggestionView) {
    try {
      await ScheduleService.Dismiss(s.key, name(s));
      toasts.push({ title: m.sugg_toast_dismissed(), tone: "success" });
      await search();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function restore(d: DismissedView) {
    try {
      await ScheduleService.Restore(d.key);
      toasts.push({ title: m.sugg_toast_restored(), tone: "success" });
      await search();
    } catch (e) {
      error = errorMessage(e);
    }
  }
</script>

<div class="fp-card block" data-testid="suggestions">
  <div class="head">
    <h2 class="text-title-3">{m.sugg_title()}</h2>
    <p class="fp-muted">{m.sugg_text()}</p>
  </div>
  <div><Button variant="secondary" onclick={search} disabled={searching}>{m.sugg_find()}</Button></div>

  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if searched && found.length === 0}
    <div class="center"><EmptyState icon={Lightbulb} tone="neutral" title={m.sugg_empty()} /></div>
  {:else}
    <ul class="list">
      {#each found as s (s.key)}
        <ListRow data-testid="suggestion-row">
          {#snippet start()}
            <span class="what">
              <strong>{name(s)}</strong>
              <span class="fp-muted">{describeRule(s.rule as unknown as Rule, s.adjust as Adjust)}</span>
              <span class="fp-muted">{m.sugg_count({ count: String(s.count) })} · {m.sugg_next({ date: formatDate(s.next) })}</span>
            </span>
          {/snippet}
          {#snippet middle()}
            <Badge>{confidence[s.confidence]?.() ?? s.confidence}</Badge>
          {/snippet}
          {#snippet end()}
            <Amount class="fp-num" text={amountText(s)} />
            <span class="btns">
              <Button variant="primary" size="sm" onclick={() => create(s)} aria-label={m.sugg_create_aria({ name: name(s) })}>{m.sugg_create()}</Button>
              <Button variant="ghost" size="sm" onclick={() => ignore(s)} aria-label={m.sugg_ignore_aria({ name: name(s) })}>{m.sugg_ignore()}</Button>
            </span>
          {/snippet}
        </ListRow>
      {/each}
    </ul>
  {/if}

  {#if dismissed.length > 0}
    <h3 class="text-title-3">{m.sugg_dismissed_title()}</h3>
    <ul class="list" data-testid="dismissed">
      {#each dismissed as d (d.key)}
        <ListRow>
          {#snippet start()}<span class="what">{d.label}</span>{/snippet}
          {#snippet end()}
            <Button variant="ghost" size="sm" onclick={() => restore(d)} aria-label={m.sugg_restore_aria({ name: d.label })}>{m.sugg_restore()}</Button>
          {/snippet}
        </ListRow>
      {/each}
    </ul>
  {/if}
</div>

<ScheduleDialog bind:open={formOpen} schedule={null} suggestion={picked} onsaved={() => quickEntry.saved++} />

<style>
  .center {
    display: flex;
    justify-content: center;
  }
  .block {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .head h2,
  .head p,
  h3 {
    margin: 0;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .what {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .btns {
    display: inline-flex;
    gap: var(--space-2);
  }
</style>
