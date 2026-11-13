<script lang="ts">
  import FilterBar, { type FilterPill } from "$lib/components/FilterBar.svelte";
  import DateInput from "$lib/components/DateInput.svelte";
  import { tick, untrack } from "svelte";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import Info from "@lucide/svelte/icons/info";
  import Search from "@lucide/svelte/icons/search";
  import { ImportService, ReviewService } from "$bindings";
  import type { ImportBatchSummary, ReviewEntry } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatCount, formatDate, formatTimestampDate } from "$lib/format";
  import { offerKey, ruleFormFromLine, ruleText } from "$lib/importing";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { registerPath } from "$lib/register";
  import {
    PAGE_SIZE,
    assignmentsFor,
    emptyFilters,
    filtersFromPath,
    isFiltered,
    queryFor,
    selectedTotal,
    type ReviewFilters,
  } from "$lib/review";
  import { reviewState } from "$lib/review.svelte";
  import type { RuleForm } from "$lib/rules";
  import { router } from "$lib/router.svelte";
  import { clampIndex, clickSelection, emptySelection, modsOf, selectAll, type SelectionState } from "$lib/selection";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import { txDetails } from "$lib/txDetails.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import RuleDialog from "./RuleDialog.svelte";
  import RuleOffer from "./RuleOffer.svelte";

  // The filters a link opened the list with (the Início card, the import history); afterwards they live here.
  const start = untrack(() => filtersFromPath(router.path));
  let accountId = $state<number | string>(start.accountId);
  let batchId = $state<number | string>(start.batchId);
  let from = $state(start.from);
  let to = $state(start.to);
  const filters = $derived<ReviewFilters>({ accountId: Number(accountId), batchId: Number(batchId), from, to });
  const filtered = $derived(isFiltered(filters));

  let entries = $state.raw<ReviewEntry[]>([]);
  let total = $state(0);
  let loading = $state(true);
  let loadError = $state("");
  let batches = $state.raw<ImportBatchSummary[]>([]);
  let selection = $state.raw<SelectionState>(emptySelection);
  let editing = $state<number | null>(null);
  /** The tags being picked for the row in `editing`. */
  let rowPick = $state<number[]>([]);
  let busy = $state(false);

  /** The rule offered after a correction (one at a time) and the descriptions the user said no to. */
  let offer = $state.raw<{ entry: ReviewEntry; tagIds: number[] } | null>(null);
  let declined = $state.raw<Set<string>>(new Set());
  let ruleOpen = $state(false);
  let ruleInitial = $state.raw<RuleForm | null>(null);

  let batchOpen = $state(false);
  let batchPick = $state<number[]>([]);

  $effect(() => {
    accountState.refresh().catch(() => {});
    tagState.refresh().catch(() => {});
    ImportService.History().then(
      (list) => (batches = (list ?? []).filter((b) => !b.undoneAt)),
      () => {},
    );
  });

  // ---------- loading ----------

  let loadToken = 0;

  /** Loads the first `want` rows (a reload keeps the place) in pages of the service's limit. */
  async function load(want: number) {
    const token = ++loadToken;
    const f = filters;
    loading = true;
    try {
      const rows: ReviewEntry[] = [];
      let all = 0;
      do {
        const page = await ReviewService.List(queryFor(f, Math.min(500, want - rows.length), rows.length));
        all = page.total;
        rows.push(...(page.entries ?? []));
        if ((page.entries ?? []).length === 0) break;
      } while (rows.length < Math.min(want, all));
      if (token !== loadToken) return;
      entries = rows;
      total = all;
      loadError = "";
      const here = new Set(rows.map((e) => e.transactionId));
      if ([...selection.ids].some((id) => !here.has(id))) selection = { ...selection, ids: new Set([...selection.ids].filter((id) => here.has(id))) };
      reviewState.refresh().catch(() => {});
    } catch (error) {
      if (token === loadToken) loadError = errorMessage(error);
    } finally {
      if (token === loadToken) loading = false;
    }
  }

  // Back to the top on any filter change; reload (keeping the rows shown) after an entry was saved elsewhere.
  let lastKey = "";
  let lastSaved = quickEntry.saved;
  $effect(() => {
    const key = JSON.stringify(filters);
    const saved = quickEntry.saved;
    untrack(() => {
      const changed = key !== lastKey;
      if (!changed && saved === lastSaved) return;
      lastKey = key;
      lastSaved = saved;
      if (changed) selection = emptySelection;
      load(changed ? PAGE_SIZE : Math.max(PAGE_SIZE, entries.length));
    });
  });

  async function more() {
    await load(entries.length + PAGE_SIZE);
  }

  // ---------- header and filters ----------

  const accountOptions = $derived([
    { value: 0, label: m.rev_filter_account_all() },
    ...accountState.list
      .filter((a) => (a.type === "asset" || a.type === "liability") && !a.placeholder)
      .map((a) => ({ value: a.id, label: displayName(a) })),
  ]);
  const batchOptions = $derived([
    { value: 0, label: m.rev_filter_batch_all() },
    ...batches.map((b) => ({
      value: b.id,
      label: m.rev_batch_option({ name: b.fileName || b.sourceName, date: formatTimestampDate(b.createdAt) }),
    })),
  ]);

  const countText = $derived(total === 1 ? m.rev_count_one() : m.rev_count({ count: formatCount(total) }));
  const everything = $derived(reviewState.count);
  const filteredText = $derived(filtered && everything > total ? m.rev_count_of({ count: formatCount(total), all: formatCount(everything) }) : "");

  const pills = $derived.by(() => {
    const out: FilterPill[] = [];
    if (accountId !== emptyFilters.accountId) {
      const label = accountOptions.find((o) => o.value === accountId)?.label ?? "";
      out.push({ key: "account", label: `${m.rev_filter_account()}: ${label}`, onremove: () => (accountId = emptyFilters.accountId) });
    }
    if (batchId !== emptyFilters.batchId) {
      const label = batchOptions.find((o) => o.value === batchId)?.label ?? "";
      out.push({ key: "batch", label: `${m.rev_filter_batch()}: ${label}`, onremove: () => (batchId = emptyFilters.batchId) });
    }
    return out;
  });

  function clearFilters() {
    ({ accountId, batchId, from, to } = { accountId: emptyFilters.accountId, batchId: emptyFilters.batchId, from: "", to: "" });
  }

  // ---------- tagging ----------

  const ids = $derived(entries.map((e) => e.transactionId));
  const byId = $derived(new Map(entries.map((e) => [e.transactionId, e])));
  const selectedIds = $derived([...selection.ids]);
  const selectedEntries = $derived(entries.filter((e) => selection.ids.has(e.transactionId)));
  const suggestible = $derived(assignmentsFor(entries, selection.ids));
  const selTotal = $derived(selectedTotal(entries, selection.ids));

  const tagNames = (tagIds: readonly number[]) => tagIds.map((id) => findTag(tagState.tree, id)?.name ?? "").filter(Boolean).join(", ");

  /** Runs a write, then reloads the list; the rule offer follows a correction. */
  async function tagging(run: () => Promise<number>, done: ReviewEntry[], tagIds: number[]) {
    if (busy) return;
    busy = true;
    try {
      const n = await run();
      toasts.push({ title: n === 1 ? m.rev_done_one() : m.rev_done({ count: formatCount(n) }), tone: "success" });
      editing = null;
      const gone = new Set(done.map((e) => e.transactionId));
      selection = { ...selection, ids: new Set([...selection.ids].filter((id) => !gone.has(id))) };
      await tagState.refresh().catch(() => {});
      offerRule(done, tagIds);
      await load(Math.max(PAGE_SIZE, entries.length));
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    } finally {
      busy = false;
    }
  }

  function setTags(done: ReviewEntry[], tagIds: number[]) {
    return tagging(() => ReviewService.SetTags(done.map((e) => e.transactionId), tagIds), done, tagIds);
  }

  function accept(entry: ReviewEntry) {
    if (!entry.suggestion) return;
    return setTags([entry], [entry.suggestion.tag.id]);
  }

  function acceptSelected() {
    const as = suggestible;
    if (as.length === 0) return;
    const done = as.map((a) => byId.get(a.transactionId)!);
    // Several suggestions at once: one write, each row with its own tag.
    return tagging(() => ReviewService.SetTagsEach(as), done, as.length === 1 ? (as[0].tagIds ?? []) : []);
  }

  function startPick(entry: ReviewEntry) {
    rowPick = [];
    editing = entry.transactionId;
  }

  function applyPick(entry: ReviewEntry) {
    if (rowPick.length > 0) return setTags([entry], rowPick);
  }

  async function applyBatch(): Promise<boolean> {
    if (batchPick.length === 0 || selectedEntries.length === 0) return false;
    await setTags(selectedEntries, batchPick);
    return true;
  }

  // ---------- rule from a correction ----------

  /** One entry, or several that read the same, so the rule means what the user just did. */
  function offerRule(done: ReviewEntry[], tagIds: number[]) {
    offer = null;
    if (tagIds.length === 0 || done.length === 0) return;
    const key = offerKey(done[0]);
    if (declined.has(key) || done.some((e) => offerKey(e) !== key)) return;
    offer = { entry: done[0], tagIds };
  }

  function dismissOffer() {
    if (offer) declined = new Set([...declined, offerKey(offer.entry)]);
    offer = null;
  }

  function createRule() {
    if (!offer) return;
    const { entry, tagIds } = offer;
    ruleInitial = ruleFormFromLine(entry, tagIds, entry.payee ? { id: entry.payee.id, name: entry.payee.name } : null);
    declined = new Set([...declined, offerKey(entry)]);
    offer = null;
    ruleOpen = true;
  }

  // ---------- suggestions ----------

  function why(entry: ReviewEntry): string {
    const s = entry.suggestion;
    if (!s) return "";
    if (s.recorded) return m.rev_why_recorded();
    const n = { support: formatCount(s.support), total: formatCount(s.total) };
    if (s.source === "rule") return m.rev_why_rule();
    if (s.source === "payee") return s.total === 1 ? m.imp_suggestion_why_payee_one() : m.imp_suggestion_why_payee(n);
    return s.total === 1 ? m.imp_suggestion_why_history_one() : m.imp_suggestion_why_history(n);
  }

  // ---------- selection ----------
  // The same behavior as the register and the import review: click toggles, shift extends from the
  // anchor, Space toggles, arrows move (shift extends), Ctrl+A selects the lot, Esc clears.

  let listEl = $state<HTMLElement>();

  function pick(position: number, event: Pick<MouseEvent, "shiftKey" | "ctrlKey" | "metaKey">) {
    selection = clickSelection(selection, position, ids[position], modsOf(event), ids);
  }

  function onrowclick(event: MouseEvent, position: number) {
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest("button, input, a, label, .fp-popover, [data-no-select]")) return;
    pick(position, event);
  }

  async function focusRow(position: number) {
    await tick();
    listEl?.querySelector<HTMLElement>(`[data-position="${position}"]`)?.focus();
  }

  function onlistkeydown(event: KeyboardEvent) {
    if (event.defaultPrevented) return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    const row = target?.closest<HTMLElement>("[data-position]") ?? null;
    if (target && target !== row && ["INPUT", "TEXTAREA", "SELECT", "BUTTON"].includes(target.tagName) && event.key !== "Escape") return;
    const mod = event.ctrlKey || event.metaKey;
    if (event.key === "Escape" && selection.ids.size > 0) {
      event.preventDefault();
      selection = emptySelection;
      return;
    }
    if (mod && event.key.toLowerCase() === "a" && !event.altKey) {
      event.preventDefault();
      selection = selectAll(ids);
      return;
    }
    if (!row || target !== row) return;
    const position = Number(row.dataset.position);
    if (event.key === " ") {
      event.preventDefault();
      pick(position, event);
    } else if ((event.key === "ArrowDown" || event.key === "ArrowUp") && !mod) {
      event.preventDefault();
      const next = clampIndex(position, event.key === "ArrowDown" ? 1 : -1, ids.length);
      if (event.shiftKey) {
        const base = selection.anchor === null ? clickSelection(selection, position, ids[position], { shift: false, toggle: false }, null) : selection;
        selection = clickSelection(base, next, ids[next], { shift: true, toggle: false }, ids);
      }
      focusRow(next);
    } else if (event.key === "Enter") {
      event.preventDefault();
      txDetails.show({ transactionId: ids[position] });
    }
  }

  /** "Selecionar os N": the whole filtered list, also what is not loaded yet. */
  async function selectEverything() {
    try {
      selection = selectAll((await ReviewService.SelectAll(queryFor(filters, 1, 0))) ?? []);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }
</script>

<div class="review">
  <div class="head">
    <div>
      <h2 class="text-title-3" data-testid="review-count">{countText}</h2>
      {#if filteredText}<span class="fp-muted" data-testid="review-count-of">{filteredText}</span>{/if}
    </div>
    <p class="fp-muted intro">{m.rev_text()}</p>
  </div>

  <FilterBar label={m.rev_filters_label()} {pills} {filtered} onclear={clearFilters} testid="review-filters">
    {#snippet main()}
      <DateInput label={m.rev_filter_from()} id="rev-from" bind:value={from} max={to || undefined} clearable />
      <DateInput label={m.rev_filter_to()} id="rev-to" bind:value={to} min={from || undefined} clearable />
    {/snippet}
    {#snippet more()}
      <Select label={m.rev_filter_account()} options={accountOptions} bind:value={accountId} />
      <Select label={m.rev_filter_batch()} options={batchOptions} bind:value={batchId} />
    {/snippet}
  </FilterBar>

  <div class="offerarea" aria-live="polite">
    {#if offer}
      <RuleOffer tag={tagNames(offer.tagIds)} text={ruleText(offer.entry)} oncreate={createRule} ondismiss={dismissOffer} />
    {/if}
  </div>

  {#if selection.ids.size > 0}
    <div class="fp-batchbar bar" role="region" aria-label={m.rev_batch_label()}>
      <strong data-testid="batch-count">{selection.ids.size === 1 ? m.rev_selected_one() : m.rev_selected({ count: formatCount(selection.ids.size) })}</strong>
      <span class="fp-batchbar-total" data-testid="batch-total">{formatBRL(selTotal)}</span>
      <button type="button" disabled={suggestible.length === 0 || busy} onclick={acceptSelected}>
        {m.rev_batch_use({ count: formatCount(suggestible.length) })}
      </button>
      <button type="button" disabled={busy} onclick={() => ((batchPick = []), (batchOpen = true))}>{m.rev_batch_pick()}</button>
      <button type="button" onclick={() => (selection = emptySelection)}>{m.rev_batch_clear()}</button>
    </div>
  {/if}

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{m.rev_load_failed()} {loadError}</p>
  {:else if !loading && entries.length === 0}
    <div class="fp-card center">
      {#if filtered}
        <EmptyState icon={Search} tone="neutral" title={m.rev_empty_filtered_title()} text={m.rev_empty_filtered_text()} actions={[{ label: m.rev_filter_clear(), onclick: clearFilters }]} />
      {:else}
        <EmptyState icon={CircleCheck} tone="neutral" title={m.rev_empty_title()} text={m.rev_empty_text()} />
      {/if}
    </div>
  {:else}
    <!-- A scrollable region must be reachable by keyboard; the rows inside are the focus stops. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div class="fp-card list" role="region" tabindex="0" aria-label={m.rev_list_label()} bind:this={listEl} onkeydown={onlistkeydown}>
      <div class="fp-table" role="table" aria-rowcount={entries.length + 1}>
        <div class="fp-tr fp-tr--head head-row" role="row">
          <span role="columnheader"><span class="fp-sr">{m.rev_col_select()}</span></span>
          <span role="columnheader">{m.rev_col_date()}</span>
          <span role="columnheader">{m.rev_col_description()}</span>
          <span role="columnheader" class="fp-num">{m.rev_col_amount()}</span>
          <span role="columnheader">{m.rev_col_tags()}</span>
        </div>
        {#each entries as entry, position (entry.transactionId)}
          {@const selected = selection.ids.has(entry.transactionId)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            class={["fp-tr fp-tr--body row", selected && "fp-tr--selected"]}
            role="row"
            tabindex="0"
            data-position={position}
            aria-rowindex={position + 2}
            aria-selected={selected}
            onclick={(event) => onrowclick(event, position)}
          >
            <span role="cell" class="check">
              <input
                type="checkbox"
                aria-label={m.rev_select_aria({ description: entry.description })}
                checked={selected}
                onchange={() => pick(position, { shiftKey: false, ctrlKey: true, metaKey: false })}
              />
            </span>
            <span role="cell" class="fp-tnum">{formatDate(entry.date)}</span>
            <span role="cell" class="desc">
              <span class="dtext" title={entry.description}>{entry.description}</span>
              <span class="meta fp-muted">
                {#if entry.payee}<span data-testid="payee">{entry.payee.name}</span>{/if}
                {#if entry.accountName}
                  <a class="account" href={`#${registerPath(entry.accountId, { untagged: true })}`} data-no-select>{entry.accountName}</a>
                {/if}
                {#if entry.importBatchId > 0}<Badge>{m.rev_imported()}</Badge>{/if}
              </span>
              {#if entry.suggestion}
                <span class="suggest" data-testid="suggestion">
                  <Badge tone="dashed" title={why(entry)}>{m.imp_suggestion_label()}</Badge>
                  <TagChip tag={entry.suggestion.tag} />
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={busy}
                    aria-label={m.imp_suggestion_accept_aria({ tag: entry.suggestion.tag.name, description: entry.description })}
                    onclick={() => accept(entry)}
                  >
                    {m.imp_suggestion_accept()}
                  </Button>
                  <span class="fp-muted hint">{why(entry)}</span>
                </span>
              {/if}
            </span>
            <Amount role="cell" class="fp-num" tone={entry.amount > 0 ? "income" : undefined} data-testid="amount" text={formatBRL(entry.amount, { symbol: false, sign: true })} />
            <span role="cell" class="actions" data-no-select>
              {#if editing === entry.transactionId}
                <span class="picker">
                  <TagPicker
                    label={m.rev_pick_label()}
                    bind:selected={rowPick}
                    multiple
                    placeholder={m.rev_pick_placeholder()}
                    emptyText={m.imp_tags_empty()}
                    allowCreate
                  />
                </span>
                <Button variant="primary" size="sm" disabled={busy || rowPick.length === 0} onclick={() => applyPick(entry)}>{m.rev_pick_apply()}</Button>
                <Button variant="quiet" size="sm" onclick={() => (editing = null)}>{m.rev_pick_cancel()}</Button>
              {:else}
                <RowActions
                  label={m.row_menu_aria({ name: entry.description })}
                  items={[
                    {
                      label: m.rev_details(),
                      ariaLabel: m.rev_details_aria({ description: entry.description }),
                      icon: Info,
                      onselect: () => txDetails.show({ transactionId: entry.transactionId }),
                    },
                  ]}
                >
                  {#snippet primary()}
                    <Button variant="secondary" size="sm" aria-label={m.rev_pick_aria({ description: entry.description })} onclick={() => startPick(entry)}>
                      {m.rev_pick()}
                    </Button>
                  {/snippet}
                </RowActions>
              {/if}
            </span>
          </div>
        {/each}
      </div>
      {#if entries.length < total}
        <div class="more">
          <span class="fp-muted">{m.rev_shown({ shown: formatCount(entries.length), total: formatCount(total) })}</span>
          <Button variant="secondary" size="sm" disabled={loading} onclick={more}>{m.rev_more()}</Button>
          <Button variant="quiet" size="sm" onclick={selectEverything}>{m.rev_select_all({ count: formatCount(total) })}</Button>
        </div>
      {/if}
    </div>
  {/if}
</div>

<Dialog
  bind:open={batchOpen}
  title={selectedIds.length === 1 ? m.rev_batch_dialog_title_one() : m.rev_batch_dialog_title({ count: formatCount(selectedIds.length) })}
  description={m.rev_batch_dialog_text()}
  confirmLabel={m.rev_batch_dialog_confirm()}
  confirmDisabled={batchPick.length === 0}
  onconfirm={applyBatch}
>
  <TagPicker
    label={m.rev_pick_label()}
    bind:selected={batchPick}
    multiple
    placeholder={m.rev_pick_placeholder()}
    emptyText={m.imp_tags_empty()}
    allowCreate
  />
</Dialog>

<!-- A new rule changes the live suggestions of the rows (rules come first), so the list is read again. It tags nothing by itself. -->
<RuleDialog bind:open={ruleOpen} initial={ruleInitial} onsaved={() => load(Math.max(PAGE_SIZE, entries.length))} />

<style>
  .review {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    container: rev / inline-size;
  }
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--space-2) var(--space-4);
    flex-wrap: wrap;
  }
  .head h2 {
    margin: 0;
  }
  .intro {
    margin: 0;
    max-width: 62ch;
  }
  .offerarea:empty {
    display: none;
  }
  .bar {
    align-self: flex-start;
    flex-wrap: wrap;
  }
  .bar button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .center {
    display: flex;
    justify-content: center;
  }
  .list {
    padding: var(--space-2);
    --cols: 28px 84px minmax(0, 1fr) 112px 230px;
  }
  .list .row {
    height: auto;
    min-height: var(--size-row);
    padding-top: var(--space-1);
    padding-bottom: var(--space-1);
    align-items: start;
    cursor: pointer;
  }
  .list .row > * {
    white-space: normal;
    overflow: visible;
  }
  .list .row .check,
  .list .row > :nth-child(2),
  .list .row > :nth-child(4),
  .list .row > :nth-child(5) {
    align-self: start;
    line-height: 24px;
  }
  .head-row {
    border-bottom: 1px solid var(--line);
  }
  .check {
    display: flex;
    align-items: center;
    height: 24px;
  }
  .desc {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .dtext {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--space-2);
    align-items: center;
    font-size: 12px;
    line-height: 20px;
  }
  .account {
    color: inherit;
  }
  .suggest {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    font-size: 13px;
    max-width: 100%;
  }
  .hint {
    font-size: 12px;
  }
  .actions {
    display: flex;
    align-items: start;
    gap: var(--space-1);
    flex-wrap: wrap;
  }
  .picker {
    min-width: 150px;
    flex: 1;
  }
  .more {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    flex-wrap: wrap;
    padding: var(--space-3) var(--space-2) var(--space-1);
  }
  @container rev (max-width: 859px) {
    .list {
      --cols: 28px 84px minmax(0, 1fr) 104px;
    }
    .list .row > .actions {
      grid-column: 3 / -1;
    }
    .head-row > :nth-child(5) {
      display: none;
    }
  }
</style>
