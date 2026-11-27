<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import ClockFading from "@lucide/svelte/icons/clock-fading";
  import Plus from "@lucide/svelte/icons/plus";
  import { ScheduleService } from "$bindings";
  import type { OneOffView, OneOffsView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { tagState } from "$lib/tags.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ForecastActions from "$lib/components/ForecastActions.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import Metric from "$lib/components/Metric.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextLink from "$lib/components/TextLink.svelte";

  let view = $state.raw<OneOffsView | null>(null);
  let tagIds = $state<number[]>([]);
  let error = $state("");

  const tagId = $derived(tagIds[0] ?? 0);

  async function load() {
    try {
      view = await ScheduleService.OneOffs(tagId);
      error = "";
    } catch (e) {
      error = errorMessage(e);
    }
  }

  $effect(() => {
    void ledgerActivity.changes;
    void tagId;
    load();
  });

  $effect(() => {
    tagState.refresh().catch(() => {});
  });

  const items = $derived(view?.items ?? []);
  const overdue = $derived(items.filter((i) => i.overdue));
  const next = $derived(items.filter((i) => !i.overdue));
  /** Nothing planned at all: the empty state replaces the filter and the list. */
  const empty = $derived(view !== null && items.length === 0 && tagId === 0);

  const forecastActions: Record<number, ForecastActions> = {};

  function newForecast() {
    quickEntry.show({ forecast: true });
  }

  /** Expenses read negative, incomes positive, transfers unsigned; an estimate starts with "≈". */
  function amountText(i: OneOffView): string {
    const signed = i.kind === "expense" ? -i.amount : i.amount;
    return (i.estimated ? "≈ " : "") + formatBRL(signed);
  }

  const plannedCaption = $derived.by(() => {
    if (!view) return "";
    const count = items.length === 1 ? m.oneoff_count_one() : m.oneoff_count_many({ count: String(items.length) });
    return view.unknown > 0 ? `${count} · ${m.oneoff_unknown_count({ count: String(view.unknown) })}` : count;
  });

  usePageSlot(() => ({ primary: empty ? null : newButton }));
</script>

{#snippet newButton()}<Button variant="primary" icon={Plus} onclick={newForecast}>{m.oneoff_new()}</Button>{/snippet}

{#snippet row(i: OneOffView)}
  {@const name = i.payee || i.description}
  <div class="fp-tr fp-tr--body fp-tr--forecast" role="row" data-testid="oneoff-row">
    <span role="cell" class={["fp-tnum", i.overdue && "late"]}>{formatDate(i.date)}</span>
    <span role="cell" class="name">
      <span class="label" title={name}>{name}</span>
      {#if i.estimated}<Badge tone="dashed">{m.oneoff_estimated()}</Badge>{/if}
      {#if i.overdue}<span class="fp-sr">{m.sched_overdue()}</span>{/if}
    </span>
    <span role="cell" class="tags">
      {#each i.tags ?? [] as t (t.id)}<TagChip tag={t} showParent={false} />{/each}
    </span>
    <span role="cell" class="fp-muted label" title={i.account}>{i.account}</span>
    <span role="cell" class="fp-num">
      {#if i.unknown}<TextLink onclick={() => forecastActions[i.transactionId]?.openChange()}
          >{m.sched_set_value()}</TextLink
        >{:else}<Amount
          value={i.kind === "expense" ? -i.amount : i.amount}
          text={amountText(i)}
          tone={i.kind === "transfer" ? "transfer" : "forecast"}
        />{/if}
    </span>
    <span role="cell">
      <IconButton
        icon={ClockFading}
        size="sm"
        label="{m.sched_realize()}: {name}"
        onclick={() => forecastActions[i.transactionId]?.openRealize()}
      />
    </span>
    <span role="cell">
      <ForecastActions
        compact
        bind:this={forecastActions[i.transactionId]}
        transactionId={i.transactionId}
        {name}
        date={i.date}
        amount={i.unknown ? null : i.amount}
        estimate={0}
        oneOff
        onchanged={load}
      />
    </span>
  </div>
{/snippet}

<section class="fp-screen">
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#if empty}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={CalendarClock}
        title={m.oneoff_empty_title()}
        text={m.oneoff_empty_text()}
        actions={[{ label: m.oneoff_new(), variant: "primary", onclick: newForecast }]}
      />
    </div>
  {:else if view}
    <div class="filter">
      <TagPicker label={m.oneoff_tag_filter()} bind:selected={tagIds} placeholder={m.oneoff_tag_all()} />
    </div>

    {#if tagId > 0}
      <div class="fp-card sum" data-testid="oneoff-totals">
        <Metric label={m.oneoff_planned()} value={-view.planned} valueTestid="oneoff-planned">
          {#snippet caption()}<span class="fp-hint">{plannedCaption}</span>{/snippet}
        </Metric>
        <Metric label={m.oneoff_posted()} value={-view.posted} valueTestid="oneoff-posted">
          {#snippet caption()}<span class="fp-hint"
              >{view?.postedCount === 1
                ? m.oneoff_posted_one()
                : m.oneoff_posted_many({ count: String(view?.postedCount ?? 0) })}</span
            >{/snippet}
        </Metric>
      </div>
    {/if}

    <div
      class="fp-card fp-table-card"
      style="--cols: 92px minmax(160px, 1fr) 160px 140px 130px 40px 64px"
      data-testid="oneoff-list"
    >
      <div class="fp-table" role="table" aria-label={m.oneoff_list_label()}>
        <div role="rowgroup">
          <div class="fp-tr fp-tr--head" role="row">
            <span role="columnheader">{m.register_col_date()}</span>
            <span role="columnheader">{m.register_col_description()}</span>
            <span role="columnheader">{m.register_col_tags()}</span>
            <span role="columnheader">{m.oneoff_col_account()}</span>
            <span role="columnheader" class="fp-num">{m.register_col_amount()}</span>
            <span role="columnheader"></span>
            <span role="columnheader"></span>
          </div>
        </div>
        {#if items.length === 0}
          <EmptyState compact tone="neutral" icon={CalendarClock} title={m.oneoff_empty_filtered()} />
        {/if}
        {#if overdue.length > 0}
          <div role="rowgroup" data-testid="oneoff-overdue">
            <div class="fp-group late" role="row">
              <span role="cell"
                ><TriangleAlert size={14} aria-hidden="true" />
                {overdue.length === 1
                  ? m.oneoff_overdue_one()
                  : m.oneoff_overdue_many({ count: String(overdue.length) })}</span
              >
            </div>
            {#each overdue as i (i.transactionId)}{@render row(i)}{/each}
          </div>
        {/if}
        {#if next.length > 0}
          <div role="rowgroup">
            {#if overdue.length > 0}<div class="fp-group" role="row">
                <span role="cell">{m.oneoff_next()}</span>
              </div>{/if}
            {#each next as i (i.transactionId)}{@render row(i)}{/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}
</section>

<style>
  .late {
    color: var(--negative);
  }
  .filter {
    width: 280px;
  }
  .sum {
    display: flex;
    gap: var(--space-6);
  }
  .name,
  .tags {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
