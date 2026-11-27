<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { shortcuts } from "$lib/shortcuts.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import FilterBar, { type FilterPill } from "$lib/components/FilterBar.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import DateInput from "$lib/components/DateInput.svelte";
  import { tick, untrack } from "svelte";
  import Download from "@lucide/svelte/icons/download";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Circle from "@lucide/svelte/icons/circle";
  import ClockFading from "@lucide/svelte/icons/clock-fading";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import Scale from "@lucide/svelte/icons/scale";
  import Info from "@lucide/svelte/icons/info";
  import Lock from "@lucide/svelte/icons/lock";
  import CreditCard from "@lucide/svelte/icons/credit-card";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Search from "@lucide/svelte/icons/search";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import {
    AccountService,
    BatchService,
    PayeeService,
    ReconcileService,
    RegisterService,
    ScheduleService,
    TransactionService,
  } from "$bindings";
  import type { RegisterEntry, RegisterQuery, TagNode, UpcomingEntry } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { statementsPath } from "$lib/cards";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate, formatCount } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { installmentLabel } from "$lib/installments";
  import { planDialog } from "$lib/planDialog.svelte";
  import { canAdjustOpening } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import type { PayeeSelection } from "$lib/payees";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { asState, nextCleared, toggleNeedsConfirmation } from "$lib/reconcile";
  import { importPath } from "$lib/importing";
  import {
    buildRegisterPills,
    entryToForm,
    fetchPages,
    mergeReload,
    pagesFor,
    visibleRange,
    type AccountRef,
  } from "$lib/register";
  import { amountToneClass, amountView, balanceKind } from "$lib/liability";
  import {
    allSelected,
    clampIndex,
    clickSelection,
    emptySelection,
    modsOf,
    selectAll,
    sumKnown,
    toggled,
    type SelectionState,
  } from "$lib/selection";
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
  import { todayISO } from "$lib/dateInput";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import ScheduleBadge from "$lib/components/ScheduleBadge.svelte";
  import Segment, { type SegmentOption } from "$lib/components/Segment.svelte";
  import { upcomingInPeriod } from "$lib/upcomingPeriod";
  import { upcomingView } from "$lib/upcomingPeriod.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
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
    initialTagId?: number;
    initialUntagged?: boolean;
    initialPayeeId?: number;
    initialBatchId?: number;
    initialPlanId?: number;
    initialScheduleId?: number;
    /** Period (YYYY-MM-DD, inclusive) a report link opens with. */
    initialFrom?: string;
    initialTo?: string;
    /** An entry to select (and focus) once the first page shows it. */
    initialTransactionId?: number;
  }

  let {
    accountId,
    initialTagId,
    initialUntagged = false,
    initialPayeeId,
    initialBatchId,
    initialPlanId,
    initialScheduleId,
    initialFrom,
    initialTo,
    initialTransactionId,
  }: Props = $props();
  let pendingFocus = untrack(() => initialTransactionId ?? 0);

  const ROW = 32; // px; every row has the same height, which is what makes windowing cheap
  const PAGE = 100; // rows per List call (the service accepts 1..500)

  let dateFrom = $state(untrack(() => initialFrom ?? ""));
  let dateTo = $state(untrack(() => initialTo ?? ""));
  let text = $state("");
  let debouncedText = $state("");
  let amountMin = $state<number | null>(null);
  let amountMax = $state<number | null>(null);
  let tagIds = $state<number[]>(untrack(() => (initialTagId && !initialUntagged ? [initialTagId] : [])));
  let onlyUntagged = $state(untrack(() => initialUntagged));
  /** "" for all, or none | cleared | reconciled. */
  let reconcileFilter = $state<string | number>("");
  /** Only an existing payee filters; a link carries just the id, so the name is looked up below. */
  let payeeFilter = $state.raw<PayeeSelection>(
    untrack(() => (initialPayeeId ? { id: initialPayeeId, name: "" } : null)),
  );

  let batchFilter = $state<number | null>(untrack(() => initialBatchId ?? null));
  let planFilter = $state<number | null>(untrack(() => initialPlanId ?? null));
  let scheduleFilter = $state<number | null>(untrack(() => initialScheduleId ?? null));
  let scheduleFilterName = $state("");
  $effect(() => {
    const id = scheduleFilter;
    if (id === null) return;
    let live = true;
    ScheduleService.List().then(
      (l) => live && (scheduleFilterName = (l ?? []).find((s) => s.id === id)?.name ?? ""),
      logFailure,
    );
    return () => void (live = false);
  });
  let upcoming = $state<UpcomingEntry[]>([]);
  /** Whether the forecasts group is open; null keeps a long one collapsed until the user toggles. */
  let upcomingChoice = $state<boolean | null>(null);
  const upcomingToday = (globalThis as { __mockToday?: string }).__mockToday ?? todayISO();
  const upcomingShown = $derived(upcomingInPeriod(upcoming, upcomingToday, upcomingView.period));
  const periodOptions: SegmentOption[] = [
    { value: "1", label: m.register_upcoming_period_1() },
    { value: "3", label: m.register_upcoming_period_3() },
    { value: "6", label: m.register_upcoming_period_6() },
    { value: "all", label: m.register_upcoming_period_all() },
  ];
  const forecastActions: Record<number, ForecastActions> = {};
  const upcomingOpen = $derived(upcomingChoice ?? upcomingShown.length <= 3);
  let groupOpen = $state(false);

  $effect(() => {
    const wanted = untrack(() => payeeFilter);
    if (!wanted || wanted.name) return;
    PayeeService.List().then((all) => {
      const hit = (all ?? []).find((p) => p.id === wanted.id);
      if (hit && payeeFilter?.id === wanted.id) payeeFilter = { id: hit.id, name: hit.name };
    }, logFailure);
  });

  $effect(() => {
    tagState.refresh().catch(logFailure);
  });

  $effect(() => {
    const value = text;
    const timer = setTimeout(() => (debouncedText = value.trim()), 250);
    return () => clearTimeout(timer);
  });

  const filtered = $derived(
    !!dateFrom ||
      !!dateTo ||
      !!debouncedText ||
      amountMin !== null ||
      amountMax !== null ||
      tagIds.length > 0 ||
      onlyUntagged ||
      !!payeeFilter ||
      reconcileFilter !== "" ||
      batchFilter !== null ||
      planFilter !== null ||
      scheduleFilter !== null,
  );
  const filterKey = $derived(
    JSON.stringify([
      accountId,
      dateFrom,
      dateTo,
      debouncedText,
      amountMin,
      amountMax,
      tagIds,
      onlyUntagged,
      payeeFilter?.id ?? 0,
      reconcileFilter,
      batchFilter,
      planFilter,
      scheduleFilter,
    ]),
  );

  let pages = $state.raw(new Map<number, RegisterEntry[]>());
  const hasTime = $derived([...pages.values()].some((rows) => rows.some((e) => e.time)));
  let total = $state(0);
  let loadedOnce = $state(false);
  let loadError = $state("");
  let generation = 0;
  const inflight = new Map<number, number>();
  let loadedSince = new Set<number>(); // pages loaded since the last reload began (kept if the user scrolls meanwhile)

  let scroller = $state<HTMLElement>();
  let scrollTop = $state(0);
  let viewport = $state(480);

  const range = $derived(visibleRange(scrollTop, viewport, ROW, total));
  const indexes = $derived(Array.from({ length: range.end - range.start }, (_, k) => range.start + k));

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
      scheduleId: scheduleFilter,
      limit,
      offset,
    };
  }

  async function loadPage(page: number, gen: number) {
    if (inflight.get(page) === gen) return;
    inflight.set(page, gen); // by generation: an older answer finishing late must not clear it
    try {
      const result = await RegisterService.List(queryFor(PAGE, page * PAGE));
      if (gen !== generation) return; // the filters changed meanwhile
      pages = new Map(pages).set(page, result.entries ?? []);
      loadedSince.add(page);
      total = result.total;
      loadedOnce = true;
      loadError = "";
    } catch (error) {
      if (gen === generation) loadError = errorMessage(error);
    } finally {
      if (inflight.get(page) === gen) inflight.delete(page);
    }
  }

  function ensure() {
    for (const page of pagesFor(range.start, range.end, PAGE)) {
      if (!pages.has(page)) loadPage(page, generation);
    }
  }

  // A filter change (or the first load) starts from the top, empty; after a write the rows stay until fresh ones arrive.
  async function reload(resetScroll: boolean): Promise<boolean> {
    const gen = ++generation;
    inflight.clear();
    loadedSince = new Set();
    if (resetScroll || !loadedOnce) {
      pages = new Map();
      if (scroller) scroller.scrollTop = scrollTop = 0;
      await loadPage(0, gen);
    } else {
      const wanted = pagesFor(range.start, range.end, PAGE);
      try {
        const fresh = await fetchPages(wanted.length ? wanted : [0], (p) =>
          RegisterService.List(queryFor(PAGE, p * PAGE)),
        );
        if (gen !== generation) return false;
        const merged = mergeReload(pages, fresh.pages, loadedSince, pagesFor(range.start, range.end, PAGE));
        [pages, total, loadError] = [merged.pages, fresh.total, ""];
        merged.refetch.forEach((p) => loadPage(p, gen));
      } catch (error) {
        if (gen === generation) loadError = errorMessage(error);
      }
    }
    if (gen === generation) ensure();
    return gen === generation;
  }

  let lastKey = "",
    lastSaved = -1;

  // Reload on any filter change (back to the top) and after an entry was saved (keep the place).
  $effect(() => {
    const key = filterKey;
    const saved = ledgerActivity.changes;
    untrack(() => {
      const keyChanged = key !== lastKey;
      if (!keyChanged && saved === lastSaved) return;
      lastKey = key;
      lastSaved = saved;
      accountState.refresh().catch(logFailure);
      const forAccount = accountId;
      RegisterService.Upcoming(forAccount)
        .then(
          (rows) => rows ?? [],
          () => [],
        )
        .then((rows) => forAccount === accountId && (upcoming = rows));
      if (keyChanged) selection = emptySelection;
      reload(keyChanged).then((current) => {
        if (current && pendingFocus) selectLinked();
        else if (current && !keyChanged) pruneSelection();
      });
    });
  });

  $effect(() => {
    void range.start;
    void range.end;
    untrack(ensure);
  });

  /** Selects and focuses the linked entry when it is on the first page; once. */
  function selectLinked() {
    const id = pendingFocus;
    pendingFocus = 0;
    const index = pages.get(0)?.findIndex((e) => e.transactionId === id) ?? -1;
    if (index < 0) return;
    selection = { ids: new Set([id]), anchor: index };
    void tick().then(() => scroller?.querySelector<HTMLElement>(`[data-index="${index}"]`)?.focus());
  }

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

  async function pick(
    index: number,
    entry: RegisterEntry,
    event: Pick<MouseEvent, "shiftKey" | "ctrlKey" | "metaKey">,
  ) {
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

  async function focusRow(index: number) {
    if (!scroller) return;
    const top = index * ROW;
    if (top < scroller.scrollTop) scroller.scrollTop = top;
    else if (top + ROW > scroller.scrollTop + viewport) scroller.scrollTop = top + ROW - viewport;
    scrollTop = scroller.scrollTop;
    await tick();
    scroller.querySelector<HTMLElement>(`[data-index="${index}"]`)?.focus();
  }

  async function onlistkeydown(event: KeyboardEvent) {
    if (event.defaultPrevented) return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    const row = target?.closest<HTMLElement>("[data-index]") ?? null;
    // Inside a field or button of a row only Esc applies; the rest keeps its own meaning.
    if (
      target &&
      target !== row &&
      target !== scroller &&
      ["INPUT", "TEXTAREA", "SELECT", "BUTTON"].includes(target.tagName) &&
      event.key !== "Escape"
    )
      return;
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
          const base =
            selection.anchor === null
              ? clickSelection(selection, index, entry.transactionId, { shift: false, toggle: false }, null)
              : selection;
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

  /** What the reader sees for a line: a liability (card, loan) is shown from the debt's side. */
  const viewOf = (entry: RegisterEntry) =>
    amountView(entry.amount, account, entry.multiple ? undefined : refOf(entry.counterpartId));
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
    return true;
  }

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
    // With a reconcile filter the line may leave the list: the reload that follows the write handles
    // it. Otherwise patch the line now, so the mark shows before that reload arrives.
    if (reconcileFilter !== "") return true;
    const next = new Map(pages);
    for (const [key, rows] of next) {
      const at = rows.findIndex((e) => e.transactionId === entry.transactionId);
      if (at >= 0)
        next.set(key, rows.with(at, { ...rows[at], reconcileState: cleared ? "cleared" : "none", reconcileDate: "" }));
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

  const accCurrency = $derived(account?.currency ?? ledgerState.currency);
  const fmt = (v: number, opts?: Parameters<typeof formatBRL>[1]) => formatBRL(v, { currency: accCurrency, ...opts });

  const pills: FilterPill[] = $derived(
    buildRegisterPills({
      minLabel: amountMin !== null ? `${m.register_filter_min()}: ${fmt(amountMin)}` : null,
      maxLabel: amountMax !== null ? `${m.register_filter_max()}: ${fmt(amountMax)}` : null,
      tagsLabel: tagIds.length
        ? `${m.register_filter_tag()}: ${tagIds.map((id) => tagNames.get(id) ?? "?").join(", ")}`
        : null,
      untaggedLabel: onlyUntagged ? m.register_filter_untagged() : null,
      payeeLabel: payeeFilter ? `${m.register_filter_payee()}: ${payeeFilter.name}` : null,
      reconcileLabel:
        reconcileFilter !== ""
          ? `${m.register_filter_reconcile()}: ${reconcileOptions.find((o) => o.value === reconcileFilter)?.label ?? ""}`
          : null,
      onClearMin: () => (amountMin = null),
      onClearMax: () => (amountMax = null),
      onClearTags: () => (tagIds = []),
      onClearUntagged: () => (onlyUntagged = false),
      onClearPayee: () => (payeeFilter = null),
      onClearReconcile: () => (reconcileFilter = ""),
    }),
  );

  const canReconcile = $derived(account?.type === "asset" || account?.type === "liability");

  function stateLabel(entry: RegisterEntry): string {
    const state = asState(entry.reconcileState);
    if (state === "reconciled")
      return m.reconcile_state_reconciled_aria({ date: formatDate(entry.reconcileDate), description: label(entry) });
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
    scheduleFilter = null;
  }

  const unknownAccount = $derived(accountState.loaded && !account);

  let openingOpen = $state(false);
  /** null until checked so the hint stays hidden while loading. */
  let hasOpening = $state<boolean | null>(null);
  const adjustable = $derived(canAdjustOpening(account));

  $effect(() => {
    const id = accountId;
    void ledgerActivity.changes; // an entry saved, deleted or adjusted may have changed it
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
  <PageHead
    title={account ? m.register_title({ name: displayName(account) }) : m.nav_accounts()}
    back={{ to: m.nav_accounts(), label: m.register_back(), onclick: () => router.go("/contas") }}
  >
    {#snippet sub()}
      {#if account}
        {#if accCurrency !== ledgerState.currency}<Badge>{accCurrency}</Badge>{/if}
        <span class="fp-muted">{owes ? m.register_owe_now() : m.register_balance()}</span>
        <Amount
          class="text-title-3"
          value={account.balance}
          currency={accCurrency}
          data-testid={owes ? "register-owe-now" : "register-balance"}
        />
        {#if adjustable && hasOpening === false}
          <span class="fp-muted" data-testid="opening-hint">
            · {m.opening_register_hint()}
            <TextLink onclick={() => (openingOpen = true)}>{m.opening_register_hint_action()}</TextLink>
          </span>
        {/if}
      {/if}
    {/snippet}
    {#snippet secondary()}
      {#if account}
        {#if account.subtype === "credit_card"}
          <Button variant="secondary" icon={CreditCard} onclick={() => router.go(statementsPath(accountId))}
            >{m.cards_open_faturas()}</Button
          >
        {/if}
        <Button
          variant="secondary"
          icon={Download}
          shortcut={shortcuts.hint("import")}
          onclick={() => router.go(importPath(accountId))}>{m.imp_action()}</Button
        >
      {/if}
    {/snippet}
    {#snippet primary()}
      {#if account}
        <Button variant="primary" icon={Plus} onclick={newEntry}>{m.register_new()}</Button>
        {#if adjustable || canReconcile}
          <Menu
            label={m.register_more_actions()}
            items={[
              ...(adjustable ? [{ label: m.opening_adjust(), icon: Scale, onselect: () => (openingOpen = true) }] : []),
              ...(canReconcile
                ? [{ label: m.reconcile_open(), icon: CircleCheck, onselect: () => (reconcileOpen = true) }]
                : []),
            ]}
          />
        {/if}
      {/if}
    {/snippet}
  </PageHead>

  {#if unknownAccount}
    <p class="fp-hint fp-hint--error" role="alert">{m.register_not_found()}</p>
  {:else}
    {#if planFilter !== null}
      <p class="fp-muted importnote" data-testid="plan-filter">
        {m.register_filter_plan()}
        <Button variant="quiet" size="sm" onclick={() => (planFilter = null)}>{m.register_filter_plan_clear()}</Button>
      </p>
    {/if}
    {#if scheduleFilter !== null}
      <p class="fp-muted importnote" data-testid="schedule-filter">
        {m.register_filter_schedule({ name: scheduleFilterName })}
        <Button variant="quiet" size="sm" onclick={() => (scheduleFilter = null)}
          >{m.register_filter_schedule_clear()}</Button
        >
      </p>
    {/if}
    {#if batchFilter !== null}
      <p class="fp-muted importnote" data-testid="import-filter">
        {m.register_filter_import()}
        <Button variant="quiet" size="sm" onclick={() => (batchFilter = null)}
          >{m.register_filter_import_clear()}</Button
        >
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
            data-filter-text
            shortcut={shortcuts.hint("filter.focus")}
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
        <TagPicker
          label={m.register_filter_tag()}
          bind:selected={tagIds}
          placeholder={m.register_filter_tag_placeholder()}
          disabled={onlyUntagged}
        />
        <Switch label={m.register_filter_untagged()} bind:checked={onlyUntagged} onchange={() => (tagIds = [])} />
        <PayeeField
          label={m.register_filter_payee()}
          bind:value={payeeFilter}
          placeholder={m.register_filter_payee_placeholder()}
        />
        <Select label={m.register_filter_reconcile()} options={reconcileOptions} bind:value={reconcileFilter} />
      {/snippet}
    </FilterBar>

    {#if loadError}
      <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
    {/if}

    {#if loadedOnce && total === 0}
      <div class="fp-card fp-card--center">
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
          <strong data-testid="batch-count"
            >{selectedCount === 1
              ? m.batch_selected_one()
              : m.batch_selected({ count: formatCount(selectedCount) })}</strong
          >
          <span
            class="fp-batchbar-total"
            data-testid="batch-total"
            aria-label={selTotal === null ? undefined : m.batch_total_aria({ total: fmt(selTotal) })}
            >{selTotal === null ? m.batch_total_calculating() : fmt(selTotal)}</span
          >
          {#if !everythingSelected}
            <button type="button" onclick={selectEverything}>{m.batch_select_all({ count: formatCount(total) })}</button
            >
          {/if}
          {#if account?.subtype === "credit_card" && selectedCount >= 2}
            <button type="button" onclick={() => (groupOpen = true)}>{m.inst_group_button()}</button>
          {/if}
          <button type="button" onclick={() => (batchEditOpen = true)}>{m.batch_edit()}</button>
          <button type="button" onclick={() => (batchDeleteOpen = true)}>{m.batch_delete()}</button>
          <button type="button" onclick={clearSelection}>{m.batch_clear()}</button>
        </div>
      {/if}
      <p class="fp-muted total" aria-live="polite">
        {#if loadedOnce}
          {total === 1 ? m.register_count_one() : m.register_count({ count: formatCount(total) })}
        {:else}
          {m.register_loading()}
        {/if}
      </p>
      <!-- A scrollable region must be reachable by keyboard to scroll with the arrow keys. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div class={["regcard fp-card fp-table-card", hasTime && "has-time"]}>
        <div class="fp-table" role="table" aria-rowcount={total + 1}>
          <div class="fp-table-head" role="rowgroup">
            <div class="fp-tr fp-tr--head head" role="row">
              <span role="columnheader" class="check">
                <input
                  type="checkbox"
                  aria-label={m.register_select_all_aria()}
                  checked={everythingSelected}
                  indeterminate={selectedCount > 0 && !everythingSelected}
                  onclick={() => {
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
              <span role="columnheader" class="fp-num c-balance"
                >{owes ? m.register_col_owe_after() : m.register_col_balance()}</span
              >
              <span role="columnheader" class="fp-sr">{m.register_col_state()}</span>
              <span role="columnheader"></span>
            </div>
          </div>
          {#if upcoming.length > 0 && !filtered}
            <div
              class="fp-table-scroll upgroup"
              role="rowgroup"
              aria-label={m.register_upcoming_title()}
              data-testid="upcoming"
            >
              <div class="fp-group" role="row">
                <span role="cell" class="fp-row">
                  <button
                    type="button"
                    class="utoggle"
                    aria-expanded={upcomingOpen}
                    onclick={() => (upcomingChoice = !upcomingOpen)}
                  >
                    {#if upcomingOpen}<ChevronDown class="fp-ico" aria-hidden="true" />{:else}<ChevronRight
                        class="fp-ico"
                        aria-hidden="true"
                      />{/if}
                    {m.register_upcoming_title()}
                  </button>
                  {#if upcomingOpen}
                    <Segment
                      size="sm"
                      options={periodOptions}
                      bind:value={upcomingView.period}
                      onchange={() => (upcomingChoice = true)}
                      label={m.register_upcoming_period_label()}
                    />
                  {/if}
                </span>
                <span role="cell"
                  >{upcomingShown.length < upcoming.length
                    ? m.register_upcoming_window({
                        shown: formatCount(upcomingShown.length),
                        total: formatCount(upcoming.length),
                      })
                    : m.register_upcoming_count({ count: formatCount(upcoming.length) })} · {m.register_upcoming_note()}</span
                >
              </div>
              {#if upcomingOpen}
                {#each upcomingShown as u (u.transactionId)}
                  <div class="fp-tr fp-tr--body urow" role="row" data-testid="upcoming-row">
                    <span role="cell" class="check"></span>
                    <span role="cell" class="fp-tnum">{formatDate(u.date)}</span>
                    <span role="cell" class="desc udesc">
                      <span class="dtext" title={u.payee || u.description}>{u.payee || u.description}</span>
                      <span class="fp-sr">{m.cards_row_forecast()}</span>
                      {#if u.date < upcomingToday}<Badge tone="negative">{m.register_overdue()}</Badge>{/if}
                      {#if u.installmentPlanId}
                        <Badge
                          tone="accent"
                          class="plan-badge"
                          data-testid="plan-badge"
                          aria-label={m.inst_badge_aria({
                            no: String(u.installmentNo),
                            count: String(u.installmentCount),
                          })}
                          onclick={() => planDialog.show(u.installmentPlanId)}
                          >{installmentLabel(u.installmentNo, u.installmentCount)}</Badge
                        >
                      {/if}
                    </span>
                    <span role="cell" class="fp-num uamount">
                      {#if u.amount === null}<TextLink onclick={() => forecastActions[u.transactionId]?.openChange()}
                          >{m.sched_set_value()}</TextLink
                        >{:else}{u.estimated ? "~" : ""}{fmt(owes ? -u.amount : u.amount, {
                          symbol: false,
                          sign: true,
                        })}{/if}
                    </span>
                    <span role="cell" class="state">
                      {#if u.scheduleId || !u.installmentPlanId}
                        <IconButton
                          icon={ClockFading}
                          size="sm"
                          label="{m.sched_realize()}: {u.payee || u.description}"
                          onclick={() => forecastActions[u.transactionId]?.openRealize()}
                        />
                      {:else}
                        <ClockFading class="fp-ico" aria-hidden="true" />
                      {/if}
                    </span>
                    <span role="cell" class="rowact">
                      {#if u.scheduleId || !u.installmentPlanId}
                        <ForecastActions
                          compact
                          oneOff={!u.scheduleId}
                          bind:this={forecastActions[u.transactionId]}
                          transactionId={u.transactionId}
                          name={u.payee || u.description}
                          date={u.date}
                          amount={u.amount === null ? null : Math.abs(u.amount)}
                        />
                      {/if}
                    </span>
                  </div>
                {/each}
              {/if}
            </div>
            <div class="fp-group" role="row"><span role="cell">{m.register_entries_group()}</span></div>
          {/if}
          <div
            class="scroller fp-table-scroll"
            role="rowgroup"
            tabindex="0"
            aria-label={m.register_list_label({ name: account ? displayName(account) : "" })}
            bind:this={scroller}
            bind:clientHeight={viewport}
            onscroll={(event) => (scrollTop = event.currentTarget.scrollTop)}
            onkeydown={onlistkeydown}
          >
            <div class="body" style:height="{total * ROW}px">
              {#each indexes as i (i)}
                {@const entry = pages.get(Math.floor(i / PAGE))?.[i % PAGE]}
                <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                <!-- svelte-ignore a11y_click_events_have_key_events -->
                <div
                  class={[
                    "fp-tr fp-tr--body row",
                    entry && "clickable",
                    entry && selection.ids.has(entry.transactionId) && "fp-tr--selected",
                  ]}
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
                    <span
                      role="cell"
                      class="fp-tnum"
                      title={entry.time ? `${formatDate(entry.date)} ${entry.time}` : undefined}
                      >{formatDate(entry.date)}</span
                    >
                    {#if hasTime}
                      <span role="cell" class="fp-muted fp-tnum c-time">{entry.time}</span>
                    {/if}
                    <span role="cell" class="desc" title={entry.notes || undefined}>
                      <span class="dtext" title={label(entry)}>{label(entry)}</span>
                      {#if entry.installmentPlanId}
                        <Badge
                          tone="accent"
                          class="plan-badge"
                          data-testid="plan-badge"
                          aria-label={entry.installmentNo > 0
                            ? m.inst_badge_aria({
                                no: String(entry.installmentNo),
                                count: String(entry.installmentCount),
                              })
                            : m.inst_discount_badge_aria()}
                          onclick={(event) => {
                            event.stopPropagation();
                            planDialog.show(entry.installmentPlanId);
                          }}
                          >{entry.installmentNo > 0
                            ? installmentLabel(entry.installmentNo, entry.installmentCount)
                            : m.inst_discount_badge()}</Badge
                        >
                      {/if}
                      {#if entry.scheduleId}<ScheduleBadge
                          compact
                          scheduleId={entry.scheduleId}
                          name={entry.scheduleName}
                        />{/if}
                      {#if entry.payee}<span class="fp-muted payee" title={entry.payee.name}>{entry.payee.name}</span
                        >{/if}
                    </span>
                    <span role="cell" class="cats">
                      {#each (entry.tags ?? []).slice(0, 1) as tag (tag.id)}
                        <TagChip {tag} />
                      {/each}
                      {#if (entry.tags ?? []).length > 1}
                        <span
                          class="fp-chip fp-chip--more"
                          data-testid="tags-more"
                          aria-label={(entry.tags ?? [])
                            .slice(1)
                            .map((t) => t.path)
                            .join(", ")}
                          title={(entry.tags ?? [])
                            .slice(1)
                            .map((t) => t.path)
                            .join(", ")}>+{(entry.tags ?? []).length - 1}</span
                        >
                      {/if}
                      {#if entry.untagged}<span class="fp-chip fp-chip--empty">{m.register_untagged()}</span>{/if}
                    </span>
                    <span
                      role="cell"
                      class={[entry.multiple && "fp-muted", "c-counter"]}
                      title={counterpartLabel(entry)}>{counterpartLabel(entry)}</span
                    >
                    <span
                      role="cell"
                      class={["fp-num fp-amount", amountToneClass(viewOf(entry).tone)]}
                      title="{owes ? m.register_col_owe_after() : m.register_col_balance()}: {fmt(entry.balance)}"
                      >{fmt(viewOf(entry).value, { symbol: false, sign: true })}</span
                    >
                    <span role="cell" class={["fp-num c-balance", entry.balance < 0 && "neg"]}
                      >{fmt(entry.balance, { symbol: false })}</span
                    >
                    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_interactive_supports_focus -->
                    <span role="cell" class="state" onclick={(event) => event.stopPropagation()}>
                      {#if entry.reconcileState === "reconciled"}
                        <IconButton
                          icon={Lock}
                          size="sm"
                          label={stateLabel(entry)}
                          onclick={() => toggleCleared(entry)}
                        />
                      {:else if entry.reconcileState === "cleared"}
                        <IconButton
                          icon={CircleCheck}
                          size="sm"
                          label={stateLabel(entry)}
                          onclick={() => toggleCleared(entry)}
                        />
                      {:else}
                        <IconButton
                          icon={Circle}
                          size="sm"
                          label={stateLabel(entry)}
                          onclick={() => toggleCleared(entry)}
                        />
                      {/if}
                    </span>
                    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions, a11y_interactive_supports_focus -->
                    <span role="cell" class="rowact" onclick={(event) => event.stopPropagation()}>
                      <RowActions
                        reveal
                        label={m.row_menu_aria({ name: label(entry) })}
                        items={[
                          {
                            label: m.register_details_item(),
                            ariaLabel: m.register_details_aria({ description: label(entry) }),
                            icon: Info,
                            onselect: () => openDetails(entry),
                          },
                          {
                            label: m.register_delete_item(),
                            ariaLabel: m.register_delete_aria({ description: label(entry) }),
                            icon: Trash2,
                            tone: "negative",
                            onselect: () => startDelete(entry),
                          },
                        ]}
                      >
                        {#snippet primary()}
                          <IconButton
                            icon={Pencil}
                            size="sm"
                            label={form
                              ? m.register_edit_aria({ description: label(entry) })
                              : m.register_edit_parts_aria({ description: label(entry) })}
                            onclick={() => startEdit(entry)}
                          />
                        {/snippet}
                      </RowActions>
                    </span>
                  {:else}
                    <span role="cell" class="skeleton" style:grid-column="1 / -1"></span>
                  {/if}
                </div>
              {/each}
            </div>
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

<BatchDeleteDialog
  bind:open={batchDeleteOpen}
  ids={[...selection.ids]}
  total={selTotal}
  describe={describeTx}
  onapplied={batchApplied}
/>

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.register_delete_title({ description: deleteTarget ? label(deleteTarget) : "" })}
  description={m.register_delete_text()}
  confirmLabel={m.register_delete_confirm()}
  onconfirm={confirmDelete}
/>

<OpeningBalanceDialog bind:open={openingOpen} account={account ?? null} />

<ReconcileDialog bind:open={reconcileOpen} {accountId} accountName={account ? displayName(account) : ""} />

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
    height: calc(100vh - var(--titlebar-height, 0px) - 2 * var(--page-pad));
    min-height: 540px;
    /* The columns adapt to the room the screen has (it depends on the sidebar form), not to the window. */
    container: register / inline-size;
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
  .upgroup {
    max-height: calc(8 * var(--size-row));
    color: var(--ink-muted);
  }
  .udesc {
    grid-column: 3 / -5;
  }
  .urow .state {
    grid-column: -3;
  }
  .uamount {
    grid-column: -5;
    color: inherit;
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
  .regcard {
    display: flex;
    flex: 1;
    flex-direction: column;
    /* Whatever else the screen holds (forecasts, filters), the entries keep room to be seen: a few rows at least. */
    min-height: calc(var(--size-control) + 6 * 32px);
    --cols: 28px 92px minmax(160px, 1fr) minmax(100px, 184px) minmax(80px, 170px) 104px 104px 40px 64px;
  }
  .regcard > .fp-table {
    flex: 1;
    min-height: 0;
  }
  .scroller {
    flex: 1;
  }
  .regcard.has-time {
    --cols: 28px 92px 52px minmax(160px, 1fr) minmax(100px, 184px) minmax(80px, 170px) 104px 104px 40px 64px;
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
  .rowact {
    display: flex;
    justify-content: flex-end;
    gap: 2px;
    overflow: visible;
  }
  .skeleton {
    height: 10px;
    border-radius: var(--radius-sm);
    background: var(--surface-sunken);
  }
  /* Narrower screens drop the least needed columns; their data stays in the details and in tooltips. */
  @container register (max-width: 999px) {
    .c-time {
      display: none;
    }
    .regcard,
    .regcard.has-time {
      --cols: 28px 92px minmax(160px, 1fr) minmax(100px, 184px) minmax(80px, 170px) 104px 104px 40px 64px;
    }
  }
  @container register (max-width: 939px) {
    .c-counter {
      display: none;
    }
    .regcard,
    .regcard.has-time {
      --cols: 28px 92px minmax(160px, 1fr) minmax(100px, 184px) 104px 104px 40px 64px;
    }
  }
  @container register (max-width: 849px) {
    .c-balance {
      display: none;
    }
    .regcard,
    .regcard.has-time {
      --cols: 28px 92px minmax(140px, 1fr) minmax(90px, 184px) 104px 40px 64px;
    }
  }
  @container register (max-width: 679px) {
    .regcard,
    .regcard.has-time {
      --cols: 28px 92px minmax(140px, 1fr) minmax(80px, 150px) 104px 40px 64px;
    }
  }
</style>
