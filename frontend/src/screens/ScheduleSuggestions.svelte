<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import Lightbulb from "@lucide/svelte/icons/lightbulb";
  import CalendarPlus from "@lucide/svelte/icons/calendar-plus";
  import EyeOff from "@lucide/svelte/icons/eye-off";
  import Search from "@lucide/svelte/icons/search";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import { ScheduleService } from "$bindings";
  import type { DismissedView, ScheduleSuggestionView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import type { Rule } from "$lib/recurrence";
  import { describeRule, type Adjust } from "$lib/schedule";
  import { toasts } from "$lib/toasts.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ScheduleDialog from "./ScheduleDialog.svelte";

  interface Props {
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
      [found, dismissed] = await Promise.all([
        ScheduleService.Suggestions().then((r) => r ?? []),
        ScheduleService.Dismissed().then((r) => r ?? []),
      ]);
      searched = true;
      oncount?.(found.length);
    } catch (e) {
      error = errorMessage(e);
    } finally {
      searching = false;
    }
  }

  $effect(() => {
    void ledgerActivity.changes;
    search();
  });

  function name(s: ScheduleSuggestionView): string {
    return s.payeeName || s.description;
  }

  function amountText(s: ScheduleSuggestionView): string {
    return s.amountState === "estimated"
      ? m.sugg_amount_estimated({ amount: formatBRL(s.amount) })
      : formatBRL(s.amount);
  }

  const confidenceShort: Record<string, () => string> = {
    high: () => m.sugg_conf_high(),
    medium: () => m.sugg_conf_medium(),
    low: () => m.sugg_conf_low(),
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

  usePageSlot(() => ({ primary: findButton, help: m.sugg_text() }));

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

{#snippet findButton()}<Button variant="secondary" icon={Search} onclick={search} disabled={searching}
    >{m.sugg_find()}</Button
  >{/snippet}

<section class="fp-screen" data-testid="suggestions">
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if searched && found.length === 0}
    <div class="fp-card fp-card--center"><EmptyState icon={Lightbulb} tone="neutral" title={m.sugg_empty()} /></div>
  {:else if found.length > 0}
    <div
      class="fp-card fp-table-card"
      style="--cols: minmax(160px, 1.4fr) minmax(120px, 1fr) 64px 104px 130px 88px 72px"
    >
      <div class="fp-table" role="table" aria-label={m.sugg_title()}>
        <div role="rowgroup">
          <div class="fp-tr fp-tr--head" role="row">
            <span role="columnheader">{m.sugg_col_name()}</span>
            <span role="columnheader">{m.sugg_col_rule()}</span>
            <span role="columnheader" class="fp-num">{m.sugg_col_count()}</span>
            <span role="columnheader">{m.sched_col_next()}</span>
            <span role="columnheader" class="fp-num">{m.register_col_amount()}</span>
            <span role="columnheader">{m.sugg_col_confidence()}</span>
            <span role="columnheader"></span>
          </div>
        </div>
        <div role="rowgroup">
          {#each found as s (s.key)}
            {@const rule = describeRule(s.rule as unknown as Rule, s.adjust as Adjust)}
            <div class="fp-tr fp-tr--body" role="row" data-testid="suggestion-row">
              <span role="cell" title={name(s)}>{name(s)}</span>
              <span role="cell" class="fp-muted" title={rule}>{rule}</span>
              <span role="cell" class="fp-num fp-tnum">{s.count}</span>
              <span role="cell" class="fp-tnum">{formatDate(s.next)}</span>
              <span role="cell" class="fp-num">{amountText(s)}</span>
              <span role="cell"
                ><Badge tone={s.confidence === "high" ? "positive" : s.confidence === "medium" ? "warning" : undefined}
                  >{confidenceShort[s.confidence]?.() ?? s.confidence}</Badge
                ></span
              >
              <span role="cell">
                <RowActions
                  label={m.row_menu_aria({ name: name(s) })}
                  items={[
                    {
                      label: m.sugg_ignore(),
                      ariaLabel: m.sugg_ignore_aria({ name: name(s) }),
                      icon: EyeOff,
                      onselect: () => ignore(s),
                    },
                  ]}
                >
                  {#snippet primary()}
                    <IconButton
                      icon={CalendarPlus}
                      size="sm"
                      label={m.sugg_create_aria({ name: name(s) })}
                      onclick={() => create(s)}
                    />
                  {/snippet}
                </RowActions>
              </span>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}

  {#if dismissed.length > 0}
    <h2 class="text-title-3">{m.sugg_dismissed_title()}</h2>
    <div class="fp-card fp-table-card" style="--cols: minmax(160px, 1fr) 72px" data-testid="dismissed">
      <div class="fp-table" role="table" aria-label={m.sugg_dismissed_title()}>
        <div role="rowgroup">
          {#each dismissed as d (d.key)}
            <div class="fp-tr fp-tr--body" role="row">
              <span role="cell">{d.label}</span>
              <span role="cell" class="fp-num">
                <IconButton
                  icon={Undo2}
                  size="sm"
                  label={m.sugg_restore_aria({ name: d.label })}
                  onclick={() => restore(d)}
                />
              </span>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</section>

<ScheduleDialog bind:open={formOpen} schedule={null} suggestion={picked} />

<style>
  h2 {
    margin: var(--space-2) 0 0;
  }
</style>
