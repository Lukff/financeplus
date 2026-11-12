<script lang="ts">
  import Bookmark from "@lucide/svelte/icons/bookmark";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ListFilter from "@lucide/svelte/icons/list-filter";
  import Pencil from "@lucide/svelte/icons/pencil";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Star from "@lucide/svelte/icons/star";
  import StarOff from "@lucide/svelte/icons/star-off";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { ReportFilterService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import {
    isFiltered,
    netWorthOnlyPeriods,
    withCustomRange,
    withPeriod,
    type ReportFilterState,
    type ReportPeriod,
    type ReportTab,
  } from "$lib/reportFilter";
  import { applySet, matchesSet, MAX_SET_NAME, periodWillNotBeSaved, toSetInput, type SavedReportSet } from "$lib/reportSets";
  import { reportSetState } from "$lib/reportSets.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "./Button.svelte";
  import Dialog from "./Dialog.svelte";
  import IconButton from "./IconButton.svelte";
  import TagPicker from "./TagPicker.svelte";
  import TextField from "./TextField.svelte";

  interface Props {
    filter: ReportFilterState;
    /** The report tab: the saved filters ("Filtros salvos") belong to it. */
    tab: ReportTab;
    /** Today as YYYY-MM-DD: the period shortcuts are relative to it. */
    today: string;
    /** The net worth report ignores tags: its tab hides the tag filter and the "Sem tags" switch. */
    showTags?: boolean;
    onchange: (filter: ReportFilterState) => void;
  }

  let { filter, tab, today, showTags = true, onchange }: Props = $props();

  const uid = $props.id();
  const periodId = `report-period-${uid}`;
  const fromId = `report-from-${uid}`;
  const toId = `report-to-${uid}`;
  const accountsId = `report-accounts-${uid}`;
  const setsId = `report-sets-${uid}`;

  const periods: { value: ReportPeriod; label: () => string }[] = [
    { value: "este-mes", label: () => m.reports_period_this_month() },
    { value: "mes-passado", label: () => m.reports_period_last_month() },
    { value: "3-meses", label: () => m.reports_period_3_months() },
    { value: "6-meses", label: () => m.reports_period_6_months() },
    { value: "12-meses", label: () => m.reports_period_12_months() },
    { value: "24-meses", label: () => m.reports_period_24_months() },
    { value: "tudo", label: () => m.reports_period_all() },
    { value: "este-ano", label: () => m.reports_period_this_year() },
    { value: "personalizado", label: () => m.reports_period_custom() },
  ];

  // 24 months and "tudo" exist only on the net worth tab.
  const shownPeriods = $derived(periods.filter((p) => tab === "patrimonio" || !netWorthOnlyPeriods.includes(p.value)));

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

  // Pressing the mouse on something that cannot take focus (the text of a label, a gap) moves the focus
  // to nothing for a moment. Closing a panel from that focusout, with the button still down inside it,
  // crashes the Edge WebView2 renderer (STATUS_BREAKPOINT). So while a press is going on inside a panel
  // it stays open, and a press outside closes it right there instead of waiting for the focus to leave.
  let pressing = false;

  function onPress(event: PointerEvent) {
    const target = event.target as Node;
    pressing = false;
    for (const p of [panel, setsPanel]) {
      if (!p?.open) continue;
      if (p.contains(target)) pressing = true;
      else p.open = false;
    }
  }

  function onRelease() {
    pressing = false;
  }

  function closePanelOnLeave(event: FocusEvent) {
    if (pressing) return;
    if (panel?.open && !panel.contains(event.relatedTarget as Node | null)) panel.open = false;
  }

  function closePanelOnEscape(event: KeyboardEvent) {
    if (event.key === "Escape" && panel?.open) {
      event.stopPropagation();
      panel.open = false;
      panel.querySelector("summary")?.focus();
    }
  }

  // ---- Saved filters (M5-S10) ----

  let setsPanel = $state<HTMLDetailsElement>();
  const sets = $derived(reportSetState.tab === tab ? reportSetState.sets : []);
  const activeSet = $derived(sets.find((s) => s.id === reportSetState.appliedId && matchesSet(filter, s, today)));

  $effect(() => {
    const current = tab;
    reportSetState.load(current).catch((error) => toasts.push({ title: m.reports_sets_load_error(), detail: errorMessage(error), tone: "error" }));
  });

  function closeSetsOnLeave(event: FocusEvent) {
    if (pressing) return;
    if (setsPanel?.open && !setsPanel.contains(event.relatedTarget as Node | null)) setsPanel.open = false;
  }

  function closeSetsOnEscape(event: KeyboardEvent) {
    if (event.key === "Escape" && setsPanel?.open) {
      event.stopPropagation();
      setsPanel.open = false;
      setsPanel.querySelector("summary")?.focus();
    }
  }

  async function runSet(action: () => Promise<void>) {
    try {
      await action();
      await reportSetState.refresh();
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  async function applySaved(set: SavedReportSet) {
    await runSet(async () => {
      const fresh = (await ReportFilterService.Apply(set.id)) as SavedReportSet;
      reportSetState.appliedId = fresh.id;
      rangeError = false;
      onchange(applySet(filter, fresh, today));
      if (setsPanel) setsPanel.open = false;
    });
  }

  async function toggleDefault(set: SavedReportSet) {
    await runSet(async () => {
      if (set.isDefault) await ReportFilterService.ClearDefault(set.id);
      else await ReportFilterService.SetDefault(set.id);
      toasts.push({
        title: set.isDefault ? m.reports_sets_toast_default_cleared({ name: set.name }) : m.reports_sets_toast_default_set({ name: set.name }),
        tone: "success",
      });
    });
  }

  // Save, rename, update and delete each have a dialog; the target is the set it was opened for.
  let saveOpen = $state(false);
  let saveName = $state("");
  let saveError = $state("");
  let renameOpen = $state(false);
  let renameTarget = $state<SavedReportSet | null>(null);
  let renameName = $state("");
  let renameError = $state("");
  let updateOpen = $state(false);
  let updateTarget = $state<SavedReportSet | null>(null);
  let deleteOpen = $state(false);
  let deleteTarget = $state<SavedReportSet | null>(null);

  const customPeriod = $derived(periodWillNotBeSaved(filter));

  function openSave() {
    saveName = "";
    saveError = "";
    saveOpen = true;
  }

  async function confirmSave() {
    try {
      const saved = await ReportFilterService.Save(tab, saveName, toSetInput(filter, { tags: showTags }));
      const name = saveName.trim();
      reportSetState.appliedId = saved.id;
      await reportSetState.refresh();
      toasts.push({
        title: saved.periodSaved ? m.reports_sets_toast_saved({ name }) : m.reports_sets_toast_saved_no_period({ name }),
        tone: "success",
      });
      return true;
    } catch (error) {
      saveError = errorMessage(error);
      return false;
    }
  }

  function openRename(set: SavedReportSet) {
    renameTarget = set;
    renameName = set.name;
    renameError = "";
    renameOpen = true;
  }

  async function confirmRename() {
    if (!renameTarget) return false;
    try {
      await ReportFilterService.Rename(renameTarget.id, renameName);
      await reportSetState.refresh();
      toasts.push({ title: m.reports_sets_toast_renamed({ name: renameName.trim() }), tone: "success" });
      return true;
    } catch (error) {
      renameError = errorMessage(error);
      return false;
    }
  }

  function openUpdate(set: SavedReportSet) {
    updateTarget = set;
    updateOpen = true;
  }

  async function confirmUpdate() {
    const set = updateTarget;
    if (!set) return;
    await runSet(async () => {
      const saved = await ReportFilterService.Update(set.id, toSetInput(filter, { tags: showTags }));
      reportSetState.appliedId = set.id;
      toasts.push({
        title: saved.periodSaved ? m.reports_sets_toast_updated({ name: set.name }) : m.reports_sets_toast_updated_no_period({ name: set.name }),
        tone: "success",
      });
    });
  }

  function openDelete(set: SavedReportSet) {
    deleteTarget = set;
    deleteOpen = true;
  }

  async function confirmDelete() {
    const set = deleteTarget;
    if (!set) return;
    await runSet(async () => {
      await ReportFilterService.Delete(set.id);
      if (reportSetState.appliedId === set.id) reportSetState.appliedId = null;
      toasts.push({ title: m.reports_sets_toast_deleted({ name: set.name }), tone: "success" });
    });
  }

  function clear() {
    rangeError = false;
    onchange(withPeriod({ ...filter, tagIds: [], accountIds: [], includeUntagged: false }, "12-meses", today));
  }
</script>

<svelte:window onpointerdown={onPress} onpointerup={onRelease} onpointercancel={onRelease} />

<div class="bar" role="group" aria-label={m.reports_filters_label()} data-testid="report-filters">
  <div class="fp-field">
    <label class="fp-label" for={periodId}>{m.reports_period_label()}</label>
    <div class="fp-control fp-control--sm">
      <select id={periodId} class="fp-input select" value={filter.period} onchange={pickPeriod}>
        {#each shownPeriods as p (p.value)}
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
    <!-- The invisible label keeps the switch on the same row as the controls of the other fields. -->
    <div class="fp-field">
      <span class="fp-label" aria-hidden="true">&nbsp;</span>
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
    </div>
  {/if}

  <div class="fp-field sets">
    <span class="fp-label" id={`${setsId}-label`}>{m.reports_sets_menu()}</span>
    <!-- Focus and Escape handling for the whole panel; the interactive parts are the summary and the buttons. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <details bind:this={setsPanel} class="picker" onfocusout={closeSetsOnLeave} onkeydown={closeSetsOnEscape}>
      <summary class="fp-input fp-control--sm summary" aria-labelledby={`${setsId}-label`} data-testid="report-sets">
        <Bookmark class="fp-ico fp-ico--sm" aria-hidden="true" />
        <span class="value">{activeSet ? m.reports_sets_active({ name: activeSet.name }) : m.reports_sets_menu()}</span>
        <ChevronDown class="fp-ico fp-ico--sm" aria-hidden="true" />
      </summary>
      <div class="fp-popover list sets-list" role="group" aria-label={m.reports_sets_list_label()}>
        <ul class="sets-items">
          {#each sets as s (s.id)}
            <li class="set" data-testid="report-set">
              <button
                type="button"
                class="apply"
                aria-current={activeSet?.id === s.id ? "true" : undefined}
                aria-label={m.reports_sets_apply({ name: s.name })}
                onclick={() => applySaved(s)}
              >
                <span class="set-name">{s.name}</span>
                {#if s.isDefault}<span class="fp-badge fp-badge--accent">{m.reports_sets_default_badge()}</span>{/if}
              </button>
              <IconButton size="sm" icon={Pencil} label={m.reports_sets_rename_action({ name: s.name })} onclick={() => openRename(s)} />
              <IconButton size="sm" icon={RefreshCw} label={m.reports_sets_update_action({ name: s.name })} onclick={() => openUpdate(s)} />
              <IconButton
                size="sm"
                icon={s.isDefault ? StarOff : Star}
                label={s.isDefault ? m.reports_sets_default_clear_action({ name: s.name }) : m.reports_sets_default_action({ name: s.name })}
                onclick={() => toggleDefault(s)}
              />
              <IconButton size="sm" icon={Trash2} label={m.reports_sets_delete_action({ name: s.name })} onclick={() => openDelete(s)} />
            </li>
          {:else}
            <li class="fp-muted empty">{m.reports_sets_empty()}</li>
          {/each}
        </ul>
        <Button variant="quiet" onclick={openSave}>{m.reports_sets_save()}</Button>
      </div>
    </details>
  </div>

  {#if filtered}
    <Button variant="quiet" icon={ListFilter} onclick={clear}>{m.reports_clear()}</Button>
  {/if}

  {#if rangeError}
    <p class="fp-hint fp-hint--error range" role="alert">{m.reports_range_invalid()}</p>
  {/if}
</div>

<Dialog
  bind:open={saveOpen}
  title={m.reports_sets_save_title()}
  description={m.reports_sets_save_text()}
  confirmLabel={m.reports_sets_save_confirm()}
  onconfirm={confirmSave}
>
  <div class="dialog-form">
    <TextField
      label={m.reports_sets_name_label()}
      placeholder={m.reports_sets_name_placeholder()}
      maxlength={MAX_SET_NAME}
      bind:value={saveName}
      error={saveError}
      data-autofocus
      oninput={() => (saveError = "")}
    />
    {#if customPeriod}<p class="fp-hint" role="note" data-testid="report-sets-period-note">{m.reports_sets_period_not_saved()}</p>{/if}
  </div>
</Dialog>

<Dialog bind:open={renameOpen} title={m.reports_sets_rename_title()} confirmLabel={m.reports_sets_rename_confirm()} onconfirm={confirmRename}>
  <div class="dialog-form">
    <TextField label={m.reports_sets_name_label()} maxlength={MAX_SET_NAME} bind:value={renameName} error={renameError} data-autofocus oninput={() => (renameError = "")} />
  </div>
</Dialog>

<Dialog
  bind:open={updateOpen}
  title={m.reports_sets_update_title({ name: updateTarget?.name ?? "" })}
  description={m.reports_sets_update_text()}
  confirmLabel={m.reports_sets_update_confirm()}
  onconfirm={confirmUpdate}
>
  {#if customPeriod}<p class="fp-hint" role="note">{m.reports_sets_period_not_saved()}</p>{/if}
</Dialog>

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.reports_sets_delete_title({ name: deleteTarget?.name ?? "" })}
  description={m.reports_sets_delete_text()}
  confirmLabel={m.reports_sets_delete_confirm()}
  onconfirm={confirmDelete}
/>

<style>
  /* Every field is label-over-control: the labels share one line at the top and every control has the
     same height, so the controls share one line too (a hint under a field only makes that field taller). */
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--space-3);
  }
  .bar :global(.fp-control--sm) {
    height: var(--size-control);
  }
  .select {
    cursor: pointer;
    appearance: auto;
  }
  .tags {
    align-self: flex-start;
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
    box-sizing: border-box;
    height: var(--size-control);
    padding: 0 12px;
    border: 1.5px solid var(--line-strong);
    border-radius: var(--radius-md);
    background: var(--surface);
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
    height: var(--size-control);
    font-size: 13px;
    cursor: pointer;
  }
  .sets {
    position: relative;
    min-width: 200px;
  }
  .sets-list {
    min-width: 340px;
    gap: var(--space-2);
  }
  .sets-items {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .set {
    display: flex;
    align-items: center;
    gap: var(--space-1);
  }
  .apply {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
    padding: var(--space-1) var(--space-2);
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .apply:hover {
    background: var(--surface-hover);
  }
  .apply:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .apply[aria-current="true"] {
    font-weight: 600;
  }
  .set-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .dialog-form {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
  .range {
    flex-basis: 100%;
    margin: 0;
  }
</style>
