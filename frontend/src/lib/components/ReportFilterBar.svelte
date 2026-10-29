<script lang="ts">
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ListFilter from "@lucide/svelte/icons/list-filter";
  import { accountState } from "$lib/accounts.svelte";
  import { m } from "$lib/paraglide/messages";
  import {
    isFiltered,
    withCustomRange,
    withPeriod,
    type ReportFilterState,
    type ReportPeriod,
  } from "$lib/reportFilter";
  import Button from "./Button.svelte";
  import TagPicker from "./TagPicker.svelte";

  interface Props {
    filter: ReportFilterState;
    /** Today as YYYY-MM-DD: the period shortcuts are relative to it. */
    today: string;
    /** The net worth report ignores tags: its tab hides the tag filter and the "Sem tags" switch. */
    showTags?: boolean;
    onchange: (filter: ReportFilterState) => void;
  }

  let { filter, today, showTags = true, onchange }: Props = $props();

  const uid = $props.id();
  const periodId = `report-period-${uid}`;
  const fromId = `report-from-${uid}`;
  const toId = `report-to-${uid}`;
  const accountsId = `report-accounts-${uid}`;

  const periods: { value: ReportPeriod; label: () => string }[] = [
    { value: "este-mes", label: () => m.reports_period_this_month() },
    { value: "mes-passado", label: () => m.reports_period_last_month() },
    { value: "3-meses", label: () => m.reports_period_3_months() },
    { value: "6-meses", label: () => m.reports_period_6_months() },
    { value: "12-meses", label: () => m.reports_period_12_months() },
    { value: "este-ano", label: () => m.reports_period_this_year() },
    { value: "personalizado", label: () => m.reports_period_custom() },
  ];

  // Real accounts only (bank, wallet, card, loan...); the groups that only hold other accounts and
  // the Income/Expenses sides are not something an entry sits on. Closed and hidden ones stay: their
  // history is still in the reports.
  const accounts = $derived(
    accountState.list.filter((a) => (a.type === "asset" || a.type === "liability") && !a.root && !a.placeholder),
  );
  const accountSummary = $derived.by(() => {
    const picked = accounts.filter((a) => filter.accountIds.includes(a.id));
    if (picked.length === 0) return m.reports_accounts_all();
    return picked.length === 1 ? picked[0].name : m.reports_accounts_n({ count: String(picked.length) });
  });

  let rangeError = $state(false);
  let panel = $state<HTMLDetailsElement>();

  const filtered = $derived(isFiltered(filter, today));

  function pickPeriod(event: Event & { currentTarget: HTMLSelectElement }) {
    rangeError = false;
    onchange(withPeriod(filter, event.currentTarget.value as ReportPeriod, today));
  }

  function changeRange(from: string, to: string) {
    const next = withCustomRange(filter, from, to);
    rangeError = !next;
    if (next) onchange(next);
  }

  function toggleAccount(id: number, checked: boolean) {
    const ids = checked ? [...filter.accountIds, id] : filter.accountIds.filter((x) => x !== id);
    onchange({ ...filter, accountIds: ids });
  }

  function closePanelOnLeave(event: FocusEvent) {
    if (panel?.open && !panel.contains(event.relatedTarget as Node | null)) panel.open = false;
  }

  function closePanelOnEscape(event: KeyboardEvent) {
    if (event.key === "Escape" && panel?.open) {
      event.stopPropagation();
      panel.open = false;
      panel.querySelector("summary")?.focus();
    }
  }

  function clear() {
    rangeError = false;
    onchange(withPeriod({ ...filter, tagIds: [], accountIds: [], includeUntagged: false }, "12-meses", today));
  }
</script>

<div class="bar" role="group" aria-label={m.reports_filters_label()} data-testid="report-filters">
  <div class="fp-field">
    <label class="fp-label" for={periodId}>{m.reports_period_label()}</label>
    <div class="fp-control fp-control--sm">
      <select id={periodId} class="fp-input select" value={filter.period} onchange={pickPeriod}>
        {#each periods as p (p.value)}
          <option value={p.value} selected={p.value === filter.period}>{p.label()}</option>
        {/each}
      </select>
    </div>
  </div>

  {#if filter.period === "personalizado"}
    <div class="fp-field">
      <label class="fp-label" for={fromId}>{m.reports_from()}</label>
      <div class="fp-control fp-control--sm">
        <input id={fromId} class="fp-input" type="date" value={filter.from} max={filter.to} onchange={(e) => changeRange(e.currentTarget.value, filter.to)} />
      </div>
    </div>
    <div class="fp-field">
      <label class="fp-label" for={toId}>{m.reports_to()}</label>
      <div class="fp-control fp-control--sm">
        <input id={toId} class="fp-input" type="date" value={filter.to} min={filter.from} onchange={(e) => changeRange(filter.from, e.currentTarget.value)} />
      </div>
    </div>
  {/if}

  {#if showTags}
    <div class="tags">
      <TagPicker
        label={m.reports_tags_label()}
        multiple
        allowSameTree
        selected={filter.tagIds}
        placeholder={m.reports_tags_placeholder()}
        hint={m.reports_tags_hint()}
        onchange={(ids) => onchange({ ...filter, tagIds: ids })}
      />
    </div>
  {/if}

  <div class="fp-field accounts">
    <span class="fp-label" id={`${accountsId}-label`}>{m.reports_accounts_label()}</span>
    <!-- Focus and Escape handling for the whole panel; the interactive parts are the summary and the checkboxes. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <details bind:this={panel} class="picker" onfocusout={closePanelOnLeave} onkeydown={closePanelOnEscape}>
      <summary class="fp-input fp-control--sm summary" aria-labelledby={`${accountsId}-label ${accountsId}-value`} data-testid="report-accounts">
        <span id={`${accountsId}-value`} class="value">{accountSummary}</span>
        <ChevronDown class="fp-ico fp-ico--sm" aria-hidden="true" />
      </summary>
      <div class="fp-popover list" role="group" aria-label={m.reports_accounts_panel()}>
        {#each accounts as a (a.id)}
          <label class="fp-check item" style:padding-left="{a.depth * 14}px">
            <input type="checkbox" checked={filter.accountIds.includes(a.id)} onchange={(e) => toggleAccount(a.id, e.currentTarget.checked)} />
            {a.name}
            {#if a.closed}<span class="fp-muted">{m.reports_account_closed()}</span>{/if}
            {#if a.hidden}<span class="fp-muted">{m.reports_account_hidden()}</span>{/if}
          </label>
        {:else}
          <p class="fp-muted empty">{m.reports_accounts_empty()}</p>
        {/each}
      </div>
    </details>
  </div>

  {#if showTags}
    <label class="switch">
      <input
        type="checkbox"
        class="fp-switch"
        role="switch"
        checked={filter.includeUntagged}
        onchange={(e) => onchange({ ...filter, includeUntagged: e.currentTarget.checked })}
      />
      {m.reports_untagged_label()}
    </label>
  {/if}

  {#if filtered}
    <Button variant="quiet" icon={ListFilter} onclick={clear}>{m.reports_clear()}</Button>
  {/if}

  {#if rangeError}
    <p class="fp-hint fp-hint--error range" role="alert">{m.reports_range_invalid()}</p>
  {/if}
</div>

<style>
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-3);
  }
  .select {
    cursor: pointer;
    appearance: auto;
  }
  .tags {
    min-width: 220px;
    flex: 1 1 220px;
    max-width: 360px;
  }
  .accounts {
    position: relative;
    min-width: 200px;
  }
  .picker {
    position: relative;
  }
  .summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    cursor: pointer;
    list-style: none;
  }
  .summary::-webkit-details-marker {
    display: none;
  }
  .summary:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .list {
    position: absolute;
    z-index: 20;
    top: calc(100% + 4px);
    left: 0;
    min-width: 100%;
    max-height: 280px;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    padding: var(--space-2);
  }
  .item {
    white-space: nowrap;
  }
  .empty {
    margin: 0;
    padding: var(--space-2);
  }
  .switch {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    height: 34px;
    font-size: 13px;
    cursor: pointer;
  }
  .range {
    flex-basis: 100%;
    margin: 0;
  }
</style>
