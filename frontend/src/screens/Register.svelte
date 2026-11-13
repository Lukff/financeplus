<script lang="ts">
  import FilterBar, { type FilterPill } from "$lib/components/FilterBar.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import DateInput from "$lib/components/DateInput.svelte";
  import { tick, untrack } from "svelte";
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import Download from "@lucide/svelte/icons/download";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Circle from "@lucide/svelte/icons/circle";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import Scale from "@lucide/svelte/icons/scale";
  import Info from "@lucide/svelte/icons/info";
  import Lock from "@lucide/svelte/icons/lock";
  import CreditCard from "@lucide/svelte/icons/credit-card";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Search from "@lucide/svelte/icons/search";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { AccountService, BatchService, InstallmentService, PayeeService, ReconcileService, RegisterService, TransactionService } from "$bindings";
  import type { RegisterEntry, RegisterQuery, TagNode, UpcomingEntry } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { statementsPath } from "$lib/cards";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { installmentLabel } from "$lib/installments";
  import { planDialog } from "$lib/planDialog.svelte";
  import { canAdjustOpening } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import type { PayeeSelection } from "$lib/payees";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { asState, nextCleared, toggleNeedsConfirmation } from "$lib/reconcile";
  import { importPath } from "$lib/importing";
  import { entryToForm, pagesFor, visibleRange, type AccountRef } from "$lib/register";
  import { amountToneClass, amountView, balanceKind } from "$lib/liability";
  import { allSelected, clampIndex, clickSelection, emptySelection, modsOf, selectAll, sumKnown, toggled, type SelectionState } from "$lib/selection";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import { txDetails } from "$lib/txDetails.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import Menu from "$lib/components/Menu.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import ForecastActions from "$lib/components/ForecastActions.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import BatchDeleteDialog from "./BatchDeleteDialog.svelte";
  import GroupInstallmentsDialog from "./GroupInstallmentsDialog.svelte";
  import BatchEditDialog from "./BatchEditDialog.svelte";
  import OpeningBalanceDialog from "./OpeningBalanceDialog.svelte";
  import ReconcileDialog from "./ReconcileDialog.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Amount from "$lib/components/Amount.svelte";

  interface Props {
    accountId: number;
    /** Open with this tag (and its descendants) filtered, e.g. from a link. */
    initialTagId?: number;
    /** Open showing only the entries without tags, e.g. from the Home summary. */
    initialUntagged?: boolean;
    /** Open showing only the entries of this payee, e.g. from a link. */
    initialPayeeId?: number;
    /** Open showing only the entries created by this import batch, e.g. after an import. */
    initialBatchId?: number;
    /** Open showing only the transactions of this installment plan. */
    initialPlanId?: number;
  }

  let { accountId, initialTagId, initialUntagged = false, initialPayeeId, initialBatchId, initialPlanId }: Props = $props();

  const HEAD = 30; // px; the sticky header row of the list
  const ROW = 32; // px; every row has the same height, which is what makes windowing cheap
  const PAGE = 100; // rows per List call (the service accepts 1..500)
  const count = new Intl.NumberFormat("pt-BR");

  // Filters. The text is debounced so typing does not fire a query per key.
  let dateFrom = $state("");
  let dateTo = $state("");
  let text = $state("");
  let debouncedText = $state("");
  let amountMin = $state<number | null>(null);
  let amountMax = $state<number | null>(null);
  let tagIds = $state<number[]>(untrack(() => (initialTagId && !initialUntagged ? [initialTagId] : [])));
  let onlyUntagged = $state(untrack(() => initialUntagged));
  /** "" for all, or none | cleared | reconciled. */
  let reconcileFilter = $state<string | number>("");
  /** Only an existing payee filters; a link carries just the id, so the name is looked up below. */
  let payeeFilter = $state.raw<PayeeSelection>(untrack(() => (initialPayeeId ? { id: initialPayeeId, name: "" } : null)));

  /** Only the entries of one import batch; set by a link, cleared with the other filters. */
  let batchFilter = $state<number | null>(untrack(() => initialBatchId ?? null));

  /** Only the transactions of one installment plan; set by a link, cleared with the other filters. */
  let planFilter = $state<number | null>(untrack(() => initialPlanId ?? null));

  /** The forecast entries of the account, shown apart above the list (they never enter the balance). */
  let upcoming = $state<UpcomingEntry[]>([]);
  /** Whether the list of forecasts is open; until the user chooses, a long one starts closed so it does not push the real entries off the screen. */
  let upcomingChoice = $state<boolean | null>(null);
  const upcomingOpen = $derived(upcomingChoice ?? upcoming.length <= 3);
  let groupOpen = $state(false);

  $effect(() => {
    const wanted = untrack(() => payeeFilter);
    if (!wanted || wanted.name) return;
    PayeeService.List().then(
      (all) => {
        const hit = (all ?? []).find((p) => p.id === wanted.id);
        if (hit && payeeFilter?.id === wanted.id) payeeFilter = { id: hit.id, name: hit.name };
      },
      () => {},
    );
  });

  $effect(() => {
    tagState.refresh().catch(() => {});
  });

  $effect(() => {
    const value = text;
    const timer = setTimeout(() => (debouncedText = value.trim()), 250);
    return () => clearTimeout(timer);
  });

  const filtered = $derived(
    !!dateFrom || !!dateTo || !!debouncedText || amountMin !== null || amountMax !== null || tagIds.length > 0 || onlyUntagged || !!payeeFilter || reconcileFilter !== "" || batchFilter !== null || planFilter !== null,
  );
  const filterKey = $derived(
    JSON.stringify([accountId, dateFrom, dateTo, debouncedText, amountMin, amountMax, tagIds, onlyUntagged, payeeFilter?.id ?? 0, reconcileFilter, batchFilter, planFilter]),
  );

  // The windowed list: pages of PAGE rows are fetched when they come into view.
  let pages = $state.raw(new Map<number, RegisterEntry[]>());
  /** The "Hora" column exists only while some loaded entry has a time (UX1-S4). */
  const hasTime = $derived([...pages.values()].some((rows) => rows.some((e) => e.time)));
  let total = $state(0);
  let loadedOnce = $state(false);
  let loadError = $state("");
  let generation = 0;
  const inflight = new Set<number>();

  let scroller = $state<HTMLElement>();
  let scrollTop = $state(0);
  let viewport = $state(480);

  const range = $derived(visibleRange(scrollTop, viewport, ROW, total));
  const indexes = $derived(Array.from({ length: range.end - range.start }, (_, k) => range.start + k));

  /** The service query for the current filters. */
  function queryFor(limit: number, offset: number): RegisterQuery {
    return {
      accountId,
      dateFrom,
      dateTo,
      text: debouncedText,
      amountMin,
      amountMax,
      tagId: onlyUntagged ? null : (tagIds[0] ?? null),
      untagged: onlyUntagged,
      payeeId: payeeFilter?.id ?? null,
      reconcile: String(reconcileFilter),
      importBatchId: batchFilter,
      installmentPlanId: planFilter,
      limit,
      offset,
    };
  }

  async function loadPage(page: number, gen: number) {
    if (inflight.has(page)) return;
    inflight.add(page);
    try {
      const result = await RegisterService.List(queryFor(PAGE, page * PAGE));
      if (gen !== generation) return; // the filters changed meanwhile
      pages = new Map(pages).set(page, result.entries ?? []);
      total = result.total;
      loadedOnce = true;
      loadError = "";
    } catch (error) {
      if (gen === generation) loadError = errorMessage(error);
    } finally {
      inflight.delete(page);
    }
  }

  /** Fetches the pages that cover the rows on screen and are not loaded yet. */
  function ensure() {
    for (const page of pagesFor(range.start, range.end, PAGE)) {
      if (!pages.has(page)) loadPage(page, generation);
    }
  }

  async function reload(resetScroll: boolean) {
    generation++;
    inflight.clear();
    pages = new Map();
    if (resetScroll && scroller) {
      scroller.scrollTop = 0;
      scrollTop = 0;
    }
    await loadPage(Math.floor(scrollTop / ROW / PAGE), generation);
    ensure();
  }

  let lastKey = "";
  let lastSaved = -1;

  // Reload on any filter change (back to the top) and after an entry was saved (keep the place).
  $effect(() => {
    const key = filterKey;
    const saved = quickEntry.saved;
    untrack(() => {
      const keyChanged = key !== lastKey;
      if (!keyChanged && saved === lastSaved) return;
      lastKey = key;
      lastSaved = saved;
      accountState.refresh().catch(() => {});
      RegisterService.Upcoming(accountId).then((rows) => (upcoming = rows ?? []), () => (upcoming = []));
      if (keyChanged) selection = emptySelection;
      reload(keyChanged).then(() => {
        if (!keyChanged) pruneSelection();
      });
    });
  });

  // Scrolling reveals rows whose page may not be loaded yet.
  $effect(() => {
    void range.start;
    void range.end;
    untrack(ensure);
  });

  // Multi-selection. The ids are what is selected; rows are positions in register order, so a
  // range works even over rows that are not loaded (the ordered ids come from the backend).
  let selection = $state.raw<SelectionState>(emptySelection);
  let selTotal = $state<number | null>(0);
  /** Every id matching the filters, in order, with their total; refreshed after each reload. */
  let everything: { generation: number; ids: number[]; total: number } | null = null;
  let summarySeq = 0;
  let batchEditOpen = $state(false);
  let batchDeleteOpen = $state(false);

  async function loadEverything() {
    if (everything && everything.generation === generation) return everything;
    const gen = generation;
    const result = await RegisterService.SelectAll(queryFor(1, 0));
    const loaded = { generation: gen, ids: result.transactionIds ?? [], total: result.total };
    if (gen === generation) everything = loaded;
    return loaded;
  }

  const selectedCount = $derived(selection.ids.size);
  const everythingSelected = $derived(total > 0 && selectedCount === total);

  /** The live total: summed from the loaded rows when it can be, asked of the backend otherwise. */
  $effect(() => {
    const ids = selection.ids;
    void pages;
    untrack(() => {
      if (ids.size === 0) {
        selTotal = 0;
        return;
      }
      const amounts = new Map<number, number>();
      for (const rows of pages.values()) for (const e of rows) amounts.set(e.transactionId, e.amount);
      const known = sumKnown(ids, amounts);
      if (known.unknown.length === 0) {
        selTotal = known.total;
        return;
      }
      if (everything && everything.generation === generation && allSelected(ids, everything.ids)) {
        selTotal = everything.total;
        return;
      }
      selTotal = null;
      const seq = ++summarySeq;
      BatchService.Summary(accountId, [...ids]).then(
        (summary) => {
          if (seq === summarySeq) selTotal = summary.total;
        },
        () => {
          if (seq === summarySeq) selTotal = null;
        },
      );
    });
  });

  /** After a reload without a filter change: forget selected rows that no longer exist. */
  async function pruneSelection() {
    if (selection.ids.size === 0) return;
    try {
      const all = await loadEverything();
      const present = new Set(all.ids);
      const kept = [...selection.ids].filter((id) => present.has(id));
      if (kept.length !== selection.ids.size) selection = { ids: new Set(kept), anchor: null };
    } catch {
      // the list shows its own load error
    }
  }

  async function pick(index: number, entry: RegisterEntry, event: Pick<MouseEvent, "shiftKey" | "ctrlKey" | "metaKey">) {
    const mods = modsOf(event);
    let ordered: number[] | null = null;
    if (mods.shift && selection.anchor !== null) {
      try {
        ordered = (await loadEverything()).ids;
      } catch (error) {
        toasts.push({ title: errorMessage(error), tone: "error" });
        return;
      }
    }
    selection = clickSelection(selection, index, entry.transactionId, mods, ordered);
  }

  async function selectEverything() {
    try {
      const all = await loadEverything();
      selection = selectAll(all.ids);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  function clearSelection() {
    selection = emptySelection;
  }

  function onrowclick(event: MouseEvent, index: number, entry: RegisterEntry) {
    const mods = modsOf(event);
    if (mods.shift || mods.toggle || selectedCount > 0) {
      event.preventDefault();
      pick(index, entry, event);
    } else {
      openDetails(entry);
    }
  }

  /** Scrolls the row into the visible part of the list and moves focus to it. */
  async function focusRow(index: number) {
    if (!scroller) return;
    const top = index * ROW;
    if (top < scroller.scrollTop) scroller.scrollTop = top;
    else if (HEAD + top + ROW > scroller.scrollTop + viewport) scroller.scrollTop = HEAD + top + ROW - viewport;
    scrollTop = scroller.scrollTop;
    await tick();
    scroller.querySelector<HTMLElement>(`[data-index="${index}"]`)?.focus();
  }

  async function onlistkeydown(event: KeyboardEvent) {
    if (event.defaultPrevented) return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    const row = target?.closest<HTMLElement>("[data-index]") ?? null;
    // Inside a field or button of a row only Esc applies; the rest keeps its own meaning.
    if (target && target !== row && target !== scroller && ["INPUT", "TEXTAREA", "SELECT", "BUTTON"].includes(target.tagName) && event.key !== "Escape") return;
    const mod = event.ctrlKey || event.metaKey;
    if (event.key === "Escape" && selectedCount > 0) {
      event.preventDefault();
      clearSelection();
      return;
    }
    if (mod && event.key.toLowerCase() === "a" && !event.altKey) {
      event.preventDefault();
      selectEverything();
      return;
    }
    if (event.key === "Delete" && selectedCount > 0) {
      event.preventDefault();
      batchDeleteOpen = true;
      return;
    }
    if (!row || target !== row) return;
    const index = Number(row.dataset.index);
    const entry = pages.get(Math.floor(index / PAGE))?.[index % PAGE];
    if (event.key === "Enter" && entry) {
      event.preventDefault();
      openDetails(entry);
    } else if ((event.key === "c" || event.key === "C") && entry && !mod && !event.altKey) {
      event.preventDefault();
      toggleCleared(entry);
    } else if (event.key === " " && entry) {
      event.preventDefault();
      pick(index, entry, event);
    } else if ((event.key === "ArrowDown" || event.key === "ArrowUp") && !mod) {
      event.preventDefault();
      const next = clampIndex(index, event.key === "ArrowDown" ? 1 : -1, total);
      if (event.shiftKey && entry) {
        try {
          const all = (await loadEverything()).ids;
          const base = selection.anchor === null ? clickSelection(selection, index, entry.transactionId, { shift: false, toggle: false }, null) : selection;
          selection = clickSelection(base, next, all[next], { shift: true, toggle: false }, all);
        } catch (error) {
          toasts.push({ title: errorMessage(error), tone: "error" });
        }
      }
      focusRow(next);
    }
  }

  function removeFromSelection(ids: number[]) {
    let rest: ReadonlySet<number> = selection.ids;
    for (const id of ids) if (rest.has(id)) rest = toggled(rest, id);
    selection = { ids: rest, anchor: null };
  }

  /** "20/10/2026 · Almoço" for a refusal message: from the loaded rows, or looked up. */
  async function describeTx(id: number): Promise<string> {
    for (const rows of pages.values()) {
      const hit = rows.find((e) => e.transactionId === id);
      if (hit) return m.batch_offender({ date: formatDate(hit.date), description: label(hit) });
    }
    try {
      const tx = await TransactionService.Get(id);
      return m.batch_offender({ date: formatDate(tx.date), description: tx.description || m.register_untitled() });
    } catch {
      return m.batch_offender_unknown({ id: String(id) });
    }
  }

  function batchApplied() {
    selection = emptySelection;
    quickEntry.saved++; // reloads this list and the balances
  }

  const account = $derived(accountState.list.find((a) => a.id === accountId));
  const accountRef = $derived<AccountRef>({ id: accountId, type: account?.type ?? "asset", root: false });

  function refOf(id: number): AccountRef | undefined {
    const a = accountState.list.find((x) => x.id === id);
    return a ? { id: a.id, type: a.type, root: a.root } : undefined;
  }

  function counterpartLabel(entry: RegisterEntry): string {
    if (entry.multiple) return m.register_multiple();
    const a = accountState.list.find((x) => x.id === entry.counterpartId);
    return a ? displayName(a) : entry.counterpartName;
  }

  /** What the reader sees for a line: a liability (card, loan) is shown from the debt's side (UX1-S1). */
  const viewOf = (entry: RegisterEntry) => amountView(entry.amount, account, entry.multiple ? undefined : refOf(entry.counterpartId));
  const owes = $derived(balanceKind(account) === "owe");

  const label = (entry: RegisterEntry) => entry.description || m.register_untitled();

  function formFor(entry: RegisterEntry) {
    return entryToForm(entry, accountRef, entry.multiple ? undefined : refOf(entry.counterpartId));
  }

  /** Simple lines edit in the QuickEntry form; anything with more parts opens the details panel. */
  function startEdit(entry: RegisterEntry) {
    const form = formFor(entry);
    if (!form) {
      txDetails.show({ transactionId: entry.transactionId, edit: true });
      return;
    }
    quickEntry.show({ edit: { transactionId: entry.transactionId, form }, accountId });
  }

  function openDetails(entry: RegisterEntry) {
    txDetails.show({ transactionId: entry.transactionId });
  }

  function newEntry() {
    quickEntry.show({ accountId });
  }

  let deleteOpen = $state(false);
  let deleteTarget = $state<RegisterEntry | null>(null);

  function startDelete(entry: RegisterEntry) {
    deleteTarget = entry;
    deleteOpen = true;
  }

  async function confirmDelete(): Promise<boolean> {
    if (!deleteTarget) return false;
    try {
      await RegisterService.Delete(deleteTarget.transactionId, false);
    } catch (error) {
      if (payloadOf(error)?.code === "reconciled_split") {
        // Already reconciled with the statement: ask once more, then delete with the confirmation.
        reconciledDeleteTarget = deleteTarget;
        reconciledDeleteOpen = true;
        return true;
      }
      toasts.push({ title: errorMessage(error), tone: "error" });
      return false;
    }
    toasts.push({ title: m.register_deleted(), tone: "success" });
    removeFromSelection([deleteTarget.transactionId]);
    quickEntry.saved++; // reloads this list and the balances
    return true;
  }

  let reconciledDeleteOpen = $state(false);
  let reconciledDeleteTarget = $state<RegisterEntry | null>(null);

  async function confirmReconciledDelete(): Promise<boolean> {
    if (!reconciledDeleteTarget) return false;
    try {
      await RegisterService.Delete(reconciledDeleteTarget.transactionId, true);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      return false;
    }
    toasts.push({ title: m.register_deleted(), tone: "success" });
    removeFromSelection([reconciledDeleteTarget.transactionId]);
    quickEntry.saved++;
    return true;
  }

  // Reconciliation: the state cell toggles Compensado; undoing a Conciliado asks first.
  let undoOpen = $state(false);
  let undoTarget = $state<RegisterEntry | null>(null);
  let reconcileOpen = $state(false);

  function toggleCleared(entry: RegisterEntry) {
    const state = asState(entry.reconcileState);
    if (toggleNeedsConfirmation(state)) {
      undoTarget = entry;
      undoOpen = true;
      return;
    }
    applyCleared(entry, nextCleared(state), false);
  }

  async function applyCleared(entry: RegisterEntry, cleared: boolean, confirm: boolean): Promise<boolean> {
    try {
      await ReconcileService.SetCleared(accountId, [entry.transactionId], cleared, confirm);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      return false;
    }
    if (reconcileFilter !== "") {
      quickEntry.saved++; // the line may leave the filtered list
      return true;
    }
    // Patch the loaded line in place: no reload, so the list does not flash or lose its place.
    const next = new Map(pages);
    for (const [key, rows] of next) {
      const at = rows.findIndex((e) => e.transactionId === entry.transactionId);
      if (at >= 0) next.set(key, rows.with(at, { ...rows[at], reconcileState: cleared ? "cleared" : "none", reconcileDate: "" }));
    }
    pages = next;
    return true;
  }

  const reconcileOptions = $derived([
    { value: "", label: m.reconcile_filter_all() },
    { value: "none", label: m.reconcile_filter_none() },
    { value: "cleared", label: m.reconcile_filter_cleared() },
    { value: "reconciled", label: m.reconcile_filter_reconciled() },
  ]);

  const tagNames = $derived.by(() => {
    const names = new Map<number, string>();
    const walk = (nodes: TagNode[]) => nodes.forEach((n) => (names.set(n.id, n.name), walk(n.children ?? [])));
    walk(tagState.tree);
    return names;
  });

  const pills = $derived.by(() => {
    const out: FilterPill[] = [];
    if (amountMin !== null) out.push({ key: "min", label: `${m.register_filter_min()}: ${formatBRL(amountMin)}`, onremove: () => (amountMin = null) });
    if (amountMax !== null) out.push({ key: "max", label: `${m.register_filter_max()}: ${formatBRL(amountMax)}`, onremove: () => (amountMax = null) });
    if (tagIds.length) out.push({ key: "tags", label: `${m.register_filter_tag()}: ${tagIds.map((id) => tagNames.get(id) ?? "?").join(", ")}`, onremove: () => (tagIds = []) });
    if (onlyUntagged) out.push({ key: "untagged", label: m.register_filter_untagged(), onremove: () => (onlyUntagged = false) });
    if (payeeFilter) out.push({ key: "payee", label: `${m.register_filter_payee()}: ${payeeFilter.name}`, onremove: () => (payeeFilter = null) });
    if (reconcileFilter !== "") {
      const option = reconcileOptions.find((o) => o.value === reconcileFilter);
      out.push({ key: "state", label: `${m.register_filter_reconcile()}: ${option?.label ?? ""}`, onremove: () => (reconcileFilter = "") });
    }
    return out;
  });

  const canReconcile = $derived(account?.type === "asset" || account?.type === "liability");

  function stateLabel(entry: RegisterEntry): string {
    const state = asState(entry.reconcileState);
    if (state === "reconciled") return m.reconcile_state_reconciled_aria({ date: formatDate(entry.reconcileDate), description: label(entry) });
    if (state === "cleared") return m.reconcile_state_cleared_aria({ description: label(entry) });
    return m.reconcile_state_none_aria({ description: label(entry) });
  }

  function clearFilters() {
    dateFrom = dateTo = text = debouncedText = "";
    amountMin = amountMax = null;
    tagIds = [];
    onlyUntagged = false;
    payeeFilter = null;
    reconcileFilter = "";
    batchFilter = null;
    planFilter = null;
  }

  const unknownAccount = $derived(accountState.loaded && !account);

  // Opening balance (M2-S14): the header action, and a quiet hint while the account has none.
  let openingOpen = $state(false);
  /** Whether the account has an opening balance; null while unknown (the hint waits). */
  let hasOpening = $state<boolean | null>(null);
  const adjustable = $derived(canAdjustOpening(account));

  $effect(() => {
    const id = accountId;
    void quickEntry.saved; // an entry saved, deleted or adjusted may have changed it
    if (!adjustable) {
      hasOpening = null;
      return;
    }
    let live = true;
    AccountService.OpeningBalance(id).then(
      (view) => {
        if (live) hasOpening = view.exists;
      },
      () => {
        if (live) hasOpening = null;
      },
    );
    return () => {
      live = false;
    };
  });
</script>

<section class="screen">
  <header class="fp-page-head">
    <div class="title">
      <div>
        <h1 class="text-title-2 fp-page-title">{account ? m.register_title({ name: displayName(account) }) : m.nav_accounts()}</h1>
        {#if account}
          {#if owes}
            <span class="fp-muted">{m.register_owe_now()} <Amount class="text-amount-lg" value={account.balance} data-testid="register-owe-now" /></span>
          {:else}
            <span class="fp-muted">{m.register_balance()} <Amount class="text-amount-lg" value={account.balance} data-testid="register-balance" /></span>
          {/if}
          {#if adjustable && hasOpening === false}
            <!-- Inline, next to the balance: a quiet hint that costs the list no room. -->
            <span class="fp-muted" data-testid="opening-hint">
              · {m.opening_register_hint()}
              <button type="button" class="hintlink" onclick={() => (openingOpen = true)}>{m.opening_register_hint_action()}</button>
            </span>
          {/if}
        {/if}
      </div>
    </div>
    <span class="head-actions">
      <!-- At the end of the title row, so the title keeps the same origin as on every screen. -->
      <IconButton icon={ArrowLeft} label={m.register_back()} onclick={() => router.go("/contas")} />
      {#if account}
        {#if account.subtype === "credit_card"}
          <Button variant="secondary" icon={CreditCard} onclick={() => router.go(statementsPath(accountId))}>{m.cards_open_faturas()}</Button>
        {/if}
        {#if adjustable}
          <Button variant="secondary" icon={Scale} onclick={() => (openingOpen = true)}>{m.opening_adjust()}</Button>
        {/if}
        {#if canReconcile}
          <Button variant="secondary" icon={CircleCheck} onclick={() => (reconcileOpen = true)}>{m.reconcile_open()}</Button>
        {/if}
        <Button variant="secondary" icon={Download} shortcut="I" onclick={() => router.go(importPath(accountId))}>{m.imp_action()}</Button>
        <Button variant="primary" icon={Plus} onclick={newEntry}>{m.register_new()}</Button>
      {/if}
    </span>
  </header>

  {#if unknownAccount}
    <p class="fp-hint fp-hint--error" role="alert">{m.register_not_found()}</p>
  {:else}
    {#if planFilter !== null}
      <p class="fp-muted importnote" data-testid="plan-filter">
        {m.register_filter_plan()}
        <Button variant="quiet" size="sm" onclick={() => (planFilter = null)}>{m.register_filter_plan_clear()}</Button>
      </p>
    {/if}
    {#if batchFilter !== null}
      <p class="fp-muted importnote" data-testid="import-filter">
        {m.register_filter_import()}
        <Button variant="quiet" size="sm" onclick={() => (batchFilter = null)}>{m.register_filter_import_clear()}</Button>
      </p>
    {/if}
    <FilterBar label={m.register_filters_label()} {pills} {filtered} onclear={clearFilters} testid="register-filters">
      {#snippet main()}
        <div class="fp-field grow">
          <TextField
            label={m.register_filter_text()}
            bind:value={text}
            icon={Search}
            placeholder={m.register_filter_text_placeholder()}
            autocomplete="off"
          />
        </div>
        <DateInput label={m.register_filter_from()} id="reg-from" bind:value={dateFrom} clearable />
        <DateInput label={m.register_filter_to()} id="reg-to" bind:value={dateTo} clearable />
      {/snippet}
      {#snippet more()}
        <div class="panel-pair">
          <MoneyInput label={m.register_filter_min()} bind:value={amountMin} />
          <MoneyInput label={m.register_filter_max()} bind:value={amountMax} />
        </div>
        <TagPicker label={m.register_filter_tag()} bind:selected={tagIds} placeholder={m.register_filter_tag_placeholder()} disabled={onlyUntagged} />
        <Switch label={m.register_filter_untagged()} bind:checked={onlyUntagged} onchange={() => (tagIds = [])} />
        <PayeeField label={m.register_filter_payee()} bind:value={payeeFilter} placeholder={m.register_filter_payee_placeholder()} />
        <Select label={m.register_filter_reconcile()} options={reconcileOptions} bind:value={reconcileFilter} />
      {/snippet}
    </FilterBar>

    {#if loadError}
      <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
    {/if}

    {#if loadedOnce && total === 0}
      <div class="fp-card center">
        {#if filtered}
          <EmptyState
            icon={Search}
            tone="neutral"
            title={m.register_empty_filtered_title()}
            text={m.register_empty_filtered_text()}
            actions={[{ label: m.register_filter_clear(), onclick: clearFilters }]}
          />
        {:else}
          <EmptyState
            icon={Plus}
            title={m.register_empty_title()}
            text={m.register_empty_text()}
            actions={[{ label: m.register_new(), variant: "primary", onclick: newEntry }]}
          />
        {/if}
      </div>
    {:else}
      {#if selectedCount > 0}
        <div class="fp-batchbar bar" role="region" aria-label={m.batch_bar_label()}>
          <strong data-testid="batch-count">{selectedCount === 1 ? m.batch_selected_one() : m.batch_selected({ count: count.format(selectedCount) })}</strong>
          <span
            class="fp-batchbar-total"
            data-testid="batch-total"
            aria-label={selTotal === null ? undefined : m.batch_total_aria({ total: formatBRL(selTotal) })}
          >{selTotal === null ? m.batch_total_calculating() : formatBRL(selTotal)}</span>
          {#if !everythingSelected}
            <button type="button" onclick={selectEverything}>{m.batch_select_all({ count: count.format(total) })}</button>
          {/if}
          {#if account?.subtype === "credit_card" && selectedCount >= 2}
            <button type="button" onclick={() => (groupOpen = true)}>{m.inst_group_button()}</button>
          {/if}
          <button type="button" onclick={() => (batchEditOpen = true)}>{m.batch_edit()}</button>
          <button type="button" onclick={() => (batchDeleteOpen = true)}>{m.batch_delete()}</button>
          <button type="button" onclick={clearSelection}>{m.batch_clear()}</button>
        </div>
      {/if}
      {#if upcoming.length > 0 && !filtered}
        <section class="upcoming fp-card" aria-label={m.register_upcoming_title()} data-testid="upcoming">
          <h2 class="text-title-3">
            <button type="button" class="utoggle" aria-expanded={upcomingOpen} onclick={() => (upcomingChoice = !upcomingOpen)}>
              {#if upcomingOpen}<ChevronDown class="fp-ico" aria-hidden="true" />{:else}<ChevronRight class="fp-ico" aria-hidden="true" />{/if}
              {m.register_upcoming_title()}
              <span class="fp-muted">{m.register_upcoming_count({ count: String(upcoming.length) })}</span>
            </button>
            <span class="fp-muted">{m.register_upcoming_note()}</span>
          </h2>
          {#if upcomingOpen}
          <ul>
            {#each upcoming as u (u.transactionId)}
              <li data-testid="upcoming-row">
                <span class="fp-tnum">{formatDate(u.date)}</span>
                <span class="udesc">
                  {u.payee || u.description}
                  <!-- The group says "Previstos": no badge repeated on every row (Pomar: não repita o padrão). -->
                  <span class="fp-sr">{m.cards_row_forecast()}</span>
                  {#if u.installmentPlanId}
                    <Badge tone="accent" class="plan-badge" data-testid="plan-badge"
                      aria-label={m.inst_badge_aria({ no: String(u.installmentNo), count: String(u.installmentCount) })}
                      onclick={() => planDialog.show(u.installmentPlanId)}>{installmentLabel(u.installmentNo, u.installmentCount)}</Badge>
                  {/if}
                </span>
                <span class="fp-num fp-amount">
                  {#if u.amount === null}{m.register_upcoming_unknown()}{:else}{u.estimated ? "~" : ""}{formatBRL(owes ? -u.amount : u.amount)}{/if}
                </span>
                {#if u.scheduleId}
                  <span class="uact"><ForecastActions transactionId={u.transactionId} name={u.payee || u.description} date={u.date} amount={u.amount === null ? null : Math.abs(u.amount)} onchanged={() => quickEntry.saved++} /></span>
                {/if}
              </li>
            {/each}
          </ul>
          {/if}
        </section>
      {/if}
      <p class="fp-muted total" aria-live="polite">
        {#if loadedOnce}
          {total === 1 ? m.register_count_one() : m.register_count({ count: count.format(total) })}
        {:else}
          {m.register_loading()}
        {/if}
      </p>
      <!-- A scrollable region must be reachable by keyboard to scroll with the arrow keys. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div
        class={["scroller fp-card", hasTime && "has-time"]}
        role="region"
        tabindex="0"
        aria-label={m.register_list_label({ name: account ? displayName(account) : "" })}
        bind:this={scroller}
        bind:clientHeight={viewport}
        onscroll={(event) => (scrollTop = event.currentTarget.scrollTop)}
        onkeydown={onlistkeydown}
      >
        <div class="fp-table" role="table" aria-rowcount={total + 1}>
          <div class="fp-tr fp-tr--head head" role="row">
            <span role="columnheader" class="check">
              <input
                type="checkbox"
                aria-label={m.register_select_all_aria()}
                checked={everythingSelected}
                indeterminate={selectedCount > 0 && !everythingSelected}
                onclick={(event) => {
                  if (everythingSelected) clearSelection();
                  else selectEverything();
                }}
              />
            </span>
            <span role="columnheader">{m.register_col_date()}</span>
            {#if hasTime}
              <span role="columnheader" class="c-time">{m.register_col_time()}</span>
            {/if}
            <span role="columnheader">{m.register_col_description()}</span>
            <span role="columnheader">{m.register_col_tags()}</span>
            <span role="columnheader" class="c-counter">{m.register_col_counterpart()}</span>
            <span role="columnheader" class="fp-num">{m.register_col_amount()}</span>
            <span role="columnheader" class="fp-num c-balance">{owes ? m.register_col_owe_after() : m.register_col_balance()}</span>
            <span role="columnheader" class="fp-sr">{m.register_col_state()}</span>
            <span role="columnheader"></span>
          </div>
          <div class="body" style:height="{total * ROW}px">
            {#each indexes as i (i)}
              {@const entry = pages.get(Math.floor(i / PAGE))?.[i % PAGE]}
              <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div
                class={["fp-tr fp-tr--body row", entry && "clickable", entry && selection.ids.has(entry.transactionId) && "fp-tr--selected"]}
                role="row"
                tabindex={entry ? 0 : undefined}
                data-index={i}
                aria-rowindex={i + 2}
                aria-selected={entry ? selection.ids.has(entry.transactionId) : undefined}
                style:top="{i * ROW}px"
                style:height="{ROW}px"
                onclick={entry ? (event) => onrowclick(event, i, entry) : undefined}
              >
                {#if entry}
                  {@const form = formFor(entry)}
                  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_interactive_supports_focus -->
                  <span role="cell" class="check" onclick={(event) => event.stopPropagation()}>
                    <input
                      type="checkbox"
                      aria-label={m.register_select_row_aria({ description: label(entry) })}
                      checked={selection.ids.has(entry.transactionId)}
                      onclick={(event) => {
                        pick(i, entry, event);
                      }}
                    />
                  </span>
                  <span role="cell" class="fp-tnum" title={entry.time ? `${formatDate(entry.date)} ${entry.time}` : undefined}>{formatDate(entry.date)}</span>
                  {#if hasTime}
                    <span role="cell" class="fp-muted fp-tnum c-time">{entry.time}</span>
                  {/if}
                  <span role="cell" class="desc" title={entry.notes || undefined}>
                    <span class="dtext" title={label(entry)}>{label(entry)}</span>
                    {#if entry.installmentPlanId}
                      <Badge tone="accent" class="plan-badge" data-testid="plan-badge"
                        aria-label={entry.installmentNo > 0 ? m.inst_badge_aria({ no: String(entry.installmentNo), count: String(entry.installmentCount) }) : m.inst_discount_badge_aria()}
                        onclick={(event) => { event.stopPropagation(); planDialog.show(entry.installmentPlanId); }}
                      >{entry.installmentNo > 0 ? installmentLabel(entry.installmentNo, entry.installmentCount) : m.inst_discount_badge()}</Badge>
                    {/if}
                    {#if entry.payee}<span class="fp-muted payee" title={entry.payee.name}>{entry.payee.name}</span>{/if}
                  </span>
                  <span role="cell" class="cats">
                    {#each (entry.tags ?? []).slice(0, 1) as tag (tag.id)}
                      <TagChip {tag} />
                    {/each}
                    {#if (entry.tags ?? []).length > 1}
                      <span class="fp-chip fp-chip--more" data-testid="tags-more" aria-label={(entry.tags ?? []).slice(1).map((t) => t.path).join(", ")} title={(entry.tags ?? []).slice(1).map((t) => t.path).join(", ")}>+{(entry.tags ?? []).length - 1}</span>
                    {/if}
                    {#if entry.untagged}<span class="fp-chip fp-chip--empty">{m.register_untagged()}</span>{/if}
                  </span>
                  <span role="cell" class={[entry.multiple && "fp-muted", "c-counter"]} title={counterpartLabel(entry)}>{counterpartLabel(entry)}</span>
                  <span role="cell" class={["fp-num fp-amount", amountToneClass(viewOf(entry).tone)]} title="{owes ? m.register_col_owe_after() : m.register_col_balance()}: {formatBRL(entry.balance)}">{formatBRL(viewOf(entry).value, { symbol: false, sign: true })}</span>
                  <span role="cell" class={["fp-num c-balance", entry.balance < 0 && "neg"]}>{formatBRL(entry.balance, { symbol: false })}</span>
                  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_interactive_supports_focus -->
                  <span role="cell" class="state" onclick={(event) => event.stopPropagation()}>
                    {#if entry.reconcileState === "reconciled"}
                      <IconButton icon={Lock} size="sm" label={stateLabel(entry)} onclick={() => toggleCleared(entry)} />
                    {:else if entry.reconcileState === "cleared"}
                      <IconButton icon={CircleCheck} size="sm" label={stateLabel(entry)} onclick={() => toggleCleared(entry)} />
                    {:else}
                      <IconButton icon={Circle} size="sm" label={stateLabel(entry)} onclick={() => toggleCleared(entry)} />
                    {/if}
                  </span>
                  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_interactive_supports_focus -->
                  <span role="cell" class="actions reveal" onclick={(event) => event.stopPropagation()}>
                    <IconButton
                      icon={Info}
                      size="sm"
                      label={m.register_details_aria({ description: label(entry) })}
                      onclick={() => openDetails(entry)}
                    />
                    <IconButton
                      icon={Pencil}
                      size="sm"
                      label={form ? m.register_edit_aria({ description: label(entry) }) : m.register_edit_parts_aria({ description: label(entry) })}
                      onclick={() => startEdit(entry)}
                    />
                    <Menu
                      label={m.row_menu_aria({ name: label(entry) })}
                      items={[
                        {
                          label: m.register_delete_item(),
                          ariaLabel: m.register_delete_aria({ description: label(entry) }),
                          icon: Trash2,
                          tone: "negative",
                          onselect: () => startDelete(entry),
                        },
                      ]}
                    />
                  </span>
                {:else}
                  <span role="cell" class="skeleton" style:grid-column="1 / -1"></span>
                {/if}
              </div>
            {/each}
          </div>
        </div>
      </div>
    {/if}
  {/if}
</section>

<BatchEditDialog
  bind:open={batchEditOpen}
  {accountId}
  ids={[...selection.ids]}
  describe={describeTx}
  onapplied={batchApplied}
  onexclude={removeFromSelection}
/>

<GroupInstallmentsDialog bind:open={groupOpen} ids={[...selection.ids]} onapplied={batchApplied} />

<BatchDeleteDialog bind:open={batchDeleteOpen} ids={[...selection.ids]} total={selTotal} describe={describeTx} onapplied={batchApplied} />

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.register_delete_title({ description: deleteTarget ? label(deleteTarget) : "" })}
  description={m.register_delete_text()}
  confirmLabel={m.register_delete_confirm()}
  onconfirm={confirmDelete}
/>

<OpeningBalanceDialog bind:open={openingOpen} account={account ?? null} />

<ReconcileDialog bind:open={reconcileOpen} {accountId} accountName={account ? displayName(account) : ""} onfinished={() => quickEntry.saved++} />

<Dialog
  bind:open={undoOpen}
  tone="danger"
  title={m.reconcile_undo_title()}
  description={m.reconcile_undo_text()}
  confirmLabel={m.reconcile_undo_confirm()}
  onconfirm={() => (undoTarget ? applyCleared(undoTarget, false, true) : false)}
/>

<Dialog
  bind:open={reconciledDeleteOpen}
  tone="danger"
  title={m.register_delete_reconciled_title()}
  description={m.register_delete_reconciled_text()}
  confirmLabel={m.register_delete_reconciled_confirm()}
  onconfirm={confirmReconciledDelete}
/>

<style>
  .hintlink {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent-ink);
    font: inherit;
    font-weight: 700;
    text-decoration: underline;
    cursor: pointer;
  }
  .head-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .state {
    display: flex;
    justify-content: center;
    overflow: visible;
  }
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    /* The list scrolls inside; the page itself does not. On short windows the page scrolls instead of squeezing the list. */
    height: calc(100vh - 2 * var(--page-pad));
    min-height: 540px;
    /* The columns adapt to the room the screen has (it depends on the sidebar form), not to the window. */
    container: register / inline-size;
  }
  .title {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }
  h1 {
    margin: 0;
  }
  .panel-pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-3);
  }
  .importnote {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
  }
  .desc {
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    min-width: 0;
  }
  :global(.plan-badge) {
    border: 0;
    cursor: pointer;
    font: inherit;
    font-size: 11.5px;
    font-weight: 700;
    flex: none;
  }
  .upcoming {
    padding: var(--space-3) var(--space-4);
  }
  .upcoming h2 {
    margin: 0 0 var(--space-2);
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    flex-wrap: wrap;
  }
  .utoggle {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    padding: 0;
    border: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .upcoming ul {
    /* A long list of forecasts scrolls inside its box instead of taking the whole screen. */
    max-height: 30vh;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 0;
    color: var(--ink-muted);
  }
  .upcoming li {
    display: grid;
    grid-template-columns: 90px 1fr auto;
    gap: var(--space-3);
    padding: 4px 0;
    border-top: 1px solid var(--line);
    align-items: center;
  }
  .uact {
    grid-column: 2 / -1;
  }
  .udesc {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    flex-wrap: wrap;
  }
  .dtext {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .payee {
    flex: 0 1 auto;
    min-width: 0;
    max-width: 45%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12.5px;
  }
  .cats {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    overflow: hidden;
  }
  .cats :global(.fp-chip) {
    flex: 0 1 auto;
    min-width: 0;
  }
  .cats :global(.fp-chip--more) {
    flex: 0 0 auto;
  }
  .total {
    margin: 0;
    font-size: 12.5px;
  }
  .bar {
    align-self: flex-start;
    flex-wrap: wrap;
  }
  .check {
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: visible;
  }
  .check input {
    cursor: pointer;
  }
  .row {
    user-select: none;
  }
  .scroller {
    flex: 1;
    /* Whatever else the screen holds (forecasts, filters), the entries keep room to be seen: a few rows at least. */
    min-height: calc(var(--size-control-sm) + 6 * 32px);
    overflow: auto;
    padding: 0;
    --cols: 28px 92px minmax(160px, 1fr) minmax(100px, 240px) minmax(80px, 170px) 120px 120px 40px 100px;
  }
  .scroller.has-time {
    --cols: 28px 92px 52px minmax(160px, 1fr) minmax(100px, 240px) minmax(80px, 170px) 120px 120px 40px 100px;
  }
  .head {
    position: sticky;
    top: 0;
    z-index: 1;
    background: var(--surface);
    border-bottom: 1px solid var(--line);
    border-radius: 0;
  }
  .body {
    position: relative;
  }
  .row {
    position: absolute;
    left: 0;
    right: 0;
  }
  .row.clickable {
    cursor: pointer;
  }
  .row.clickable:hover {
    background: var(--surface-sunken);
  }
  .row.clickable:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: -2px;
  }
  .neg {
    color: var(--negative);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 2px;
    overflow: visible;
  }
  /* Details, edit and the menu show on hover and on focus-within: they stay in the tab order, so a keyboard
     user reaches them with Tab and the row shows them as soon as one has the focus. The state stays visible. */
  .reveal {
    opacity: 0;
  }
  .row:hover .reveal,
  .row:focus-within .reveal,
  .reveal:has(:global([aria-expanded="true"])) {
    opacity: 1;
  }
  @media (hover: none) {
    .reveal {
      opacity: 1;
    }
  }
  .skeleton {
    height: 10px;
    border-radius: var(--radius-sm);
    background: var(--surface-sunken);
  }
  .center {
    display: flex;
    justify-content: center;
  }
  /* Narrower screens drop the least needed columns; their data stays in the details and in tooltips. */
  @container register (max-width: 999px) {
    .c-time {
      display: none;
    }
    .scroller,
    .scroller.has-time {
      --cols: 28px 92px minmax(160px, 1fr) minmax(100px, 240px) minmax(80px, 170px) 120px 120px 40px 100px;
    }
  }
  @container register (max-width: 939px) {
    .c-counter {
      display: none;
    }
    .scroller,
    .scroller.has-time {
      --cols: 28px 92px minmax(160px, 1fr) minmax(100px, 240px) 120px 120px 40px 100px;
    }
  }
  @container register (max-width: 849px) {
    .c-balance {
      display: none;
    }
    .scroller,
    .scroller.has-time {
      --cols: 28px 92px minmax(130px, 1fr) minmax(90px, 200px) 120px 40px 100px;
    }
  }
  @container register (max-width: 679px) {
    .scroller,
    .scroller.has-time {
      --cols: 28px 92px minmax(100px, 1fr) minmax(80px, 160px) 110px 40px 100px;
    }
  }
</style>
