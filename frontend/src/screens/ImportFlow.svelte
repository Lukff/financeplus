<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import type { BadgeTone } from "$lib/atoms";
  import Amount from "$lib/components/Amount.svelte";
  import { onMount, tick, untrack } from "svelte";
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import Download from "@lucide/svelte/icons/download";
  import FileUp from "@lucide/svelte/icons/file-up";
  import Info from "@lucide/svelte/icons/info";
  import Landmark from "@lucide/svelte/icons/landmark";
  import Link2 from "@lucide/svelte/icons/link-2";
  import Search from "@lucide/svelte/icons/search";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { FileService, ImportService } from "$bindings";
  import { pendingDrop } from "$lib/pendingDrop.svelte";
  import { suggestionState } from "$lib/suggestions.svelte";
  import type { ImportFile, ImportForecastCandidate, ImportPlan, ImportPlanLine, ImportSource } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate, formatCount } from "$lib/format";
  import {
    acceptedExtensions,
    applyReevaluation,
    canInclude,
    canLink,
    correctsTags,
    counterpartAccounts,
    counterpartDirection,
    counterpartsFor,
    decisionsFor,
    defaultActions,
    displayOrder,
    extensionsLabel,
    fileToBase64,
    historyPath,
    initialPayeeChoices,
    initialTagChoices,
    initialForecastChoices,
    forecastsFor,
    initialDiscountChoices,
    discountsFor,
    newPlansFor,
    isIncluded,
    isTransfer,
    kindMatches,
    linesToReevaluate,
    matchesFilter,
    offerKey,
    offeredSuggestion,
    offersRemember,
    payeeKind,
    payeesFor,
    prefilledSuggestion,
    proposedTags,
    ruleFormFromLine,
    ruleNames,
    ruleText,
    sameSet,
    selectedTotal,
    statementPattern,
    summarize,
    tagsFor,
    tagsKind,
    targetAccounts,
    withSuggested,
    withCounterpart,
    withIncluded,
    withPayee,
    withRemember,
    type Categorization,
    type LineAction,
    type PayeeChoice,
    type ReviewState,
    type StatusFilter,
  } from "$lib/importing";
  import { m } from "$lib/paraglide/messages";
  import type { PayeeSelection } from "$lib/payees";
  import { registerPath } from "$lib/register";
  import type { RuleForm } from "$lib/rules";
  import { router } from "$lib/router.svelte";
  import { clampIndex, clickSelection, emptySelection, modsOf, selectAll, type SelectionState } from "$lib/selection";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import ImportSourcesDialog from "./ImportSourcesDialog.svelte";
  import RuleDialog from "./RuleDialog.svelte";
  import RuleOffer from "./RuleOffer.svelte";

  type Step = "pick" | "account" | "review";

  interface Props {
    /** Preselected target account ID; 0 for none. */
    preferredAccountId?: number;
  }

  let { preferredAccountId = 0 }: Props = $props();

  let sources = $state.raw<ImportSource[]>([]);
  let sourcesOpen = $state(false);
  const formats = $derived(extensionsLabel(acceptedExtensions(sources)));
  const pattern = $derived(statementPattern(sources) || "*.*");
  onMount(() => {
    ImportService.Sources()
      .then((list) => (sources = list ?? []))
      .catch(logFailure);
  });

  let step = $state<Step>("pick");
  let reading = $state(false);
  let readError = $state<{ file: string; message: string } | null>(null);
  let dragging = $state(false);

  /** Base64 file payload kept on the client because every Go call re-reads it. */
  let file = $state.raw<{ name: string; data: string; info: ImportFile } | null>(null);
  let accountId = $state<number | string>(0);
  let confirmKind = $state(false);
  let planning = $state(false);
  let plan = $state.raw<ImportPlan | null>(null);
  let actions = $state.raw<Record<number, LineAction>>({});
  let payeeChoices = $state.raw<Record<number, PayeeChoice>>({});
  let editingPayee = $state<number | null>(null);
  let tagChoices = $state.raw<Record<number, number[]>>({});
  let editingTags = $state<number | null>(null);
  let counterparts = $state.raw<Record<number, number>>({});
  let forecastChoices = $state.raw<Record<number, number>>({});
  let planChoices = $state.raw<Record<number, boolean>>({});
  let discountChoices = $state.raw<Record<number, number>>({});
  let editingCounterpart = $state<number | null>(null);
  let categories = $state.raw<Record<number, Categorization>>({});
  /** Tracks the payee last sent to SuggestLine so stale responses are discarded. */
  let categorizedPayee = $state.raw<Record<number, number>>({});
  let offer = $state.raw<{ index: number; tagIds: number[] } | null>(null);
  let declined = $state.raw<Set<string>>(new Set());
  let ruleOpen = $state(false);
  /** Source line index for the open rule dialog (-1 when none); preserved when re-evaluating other lines. */
  let ruleSource = -1;
  let ruleInitial = $state.raw<RuleForm | null>(null);
  let filter = $state<StatusFilter>("all");
  let selection = $state.raw<SelectionState>(emptySelection);
  let committing = $state(false);

  $effect(() => {
    accountState.refresh().catch(logFailure);
    tagState.refresh().catch(logFailure);
  });

  function reset() {
    step = "pick";
    file = null;
    plan = null;
    actions = {};
    payeeChoices = {};
    editingPayee = null;
    tagChoices = {};
    editingTags = null;
    counterparts = {};
    forecastChoices = {};
    planChoices = {};
    discountChoices = {};
    editingCounterpart = null;
    resetCategories();
    accountId = 0;
    confirmKind = false;
    filter = "all";
    selection = emptySelection;
    readError = null;
  }

  async function load(name: string, data: string, prefer = preferredAccountId) {
    reading = true;
    readError = null;
    try {
      const info = await ImportService.Read(data, name);
      await accountState.refresh().catch(logFailure);
      file = { name, data, info };
      plan = null;
      confirmKind = false;
      const { matching, other } = targetAccounts(accountState.list, info.statement.accountKind);
      const listed = (id: number) => id > 0 && [...matching, ...other].some((a) => a.id === id);
      accountId = listed(prefer) ? prefer : listed(info.suggestedAccountId) ? info.suggestedAccountId : 0;
      step = "account";
    } catch (error) {
      readError = { file: name, message: errorMessage(error) };
    } finally {
      reading = false;
    }
  }

  async function chooseWithDialog() {
    try {
      const picked = await FileService.PickStatement(m.imp_dialog_title(), m.imp_dialog_filter({ formats }), pattern);
      if (picked.chosen) await load(picked.name, picked.data ?? "");
    } catch (error) {
      readError = { file: "", message: errorMessage(error) };
    }
  }

  $effect(() => {
    const dropped = pendingDrop.file ? untrack(() => pendingDrop.take()) : null;
    if (!dropped) return;
    fileToBase64(dropped.file).then(
      (data) => load(dropped.file.name, data, dropped.accountId || preferredAccountId),
      (error) => (readError = { file: dropped.file.name, message: errorMessage(error) }),
    );
  });

  const hasFiles = (event: DragEvent) => !!event.dataTransfer && [...event.dataTransfer.types].includes("Files");
  const accepting = $derived(step !== "review" && !reading);

  function ondragover(event: DragEvent) {
    if (!hasFiles(event)) return;
    event.preventDefault(); // without this the drop is not delivered, and the webview would open the file
    dragging = accepting;
  }

  function ondragleave(event: DragEvent) {
    const next = event.relatedTarget;
    if (!(next instanceof Node) || !(event.currentTarget as HTMLElement).contains(next)) dragging = false;
  }

  async function ondrop(event: DragEvent) {
    if (!hasFiles(event)) return;
    event.preventDefault();
    dragging = false;
    const dropped = event.dataTransfer?.files[0];
    if (!dropped || !accepting) return;
    try {
      await load(dropped.name, await fileToBase64(dropped));
    } catch (error) {
      readError = { file: dropped.name, message: errorMessage(error) };
    }
  }

  const kind = $derived(file?.info.statement.accountKind ?? "bank");

  function chargeLabel(chargeKind: string): string {
    if (chargeKind === "interest") return m.imp_invoice_only_interest();
    if (chargeKind === "late_fees") return m.imp_invoice_only_late_fees();
    return m.imp_invoice_only_fees();
  }
  const targets = $derived(targetAccounts(accountState.list, kind));
  const chosen = $derived(accountState.list.find((a) => a.id === Number(accountId)));
  const mismatch = $derived(!!chosen && !kindMatches(kind, chosen));
  const kindLabel = $derived(kind === "credit_card" ? m.imp_kind_card() : m.imp_kind_bank());
  const accountOptions = $derived([
    { value: 0, label: m.imp_account_choose() },
    ...targets.matching.map((a) => ({ value: a.id, label: displayName(a) })),
    ...targets.other.map((a) => ({ value: a.id, label: displayName(a), group: m.imp_account_other_group() })),
  ]);
  const suggested = $derived(
    !!file && file.info.suggestedAccountId > 0 && file.info.suggestedAccountId === Number(accountId),
  );
  const noAccount = $derived(accountState.loaded && targets.matching.length === 0 && targets.other.length === 0);

  function request(): { data: string; fileName: string; accountId: number; confirmKind: boolean } {
    return {
      data: file!.data,
      fileName: file!.name,
      accountId: Number(accountId),
      confirmKind: mismatch && confirmKind,
    };
  }

  async function startReview() {
    if (!file || !Number(accountId) || (mismatch && !confirmKind)) return;
    planning = true;
    try {
      const result = await ImportService.Plan(request());
      plan = result;
      actions = defaultActions(result.lines ?? []);
      payeeChoices = initialPayeeChoices(result.lines ?? []);
      editingPayee = null;
      tagChoices = initialTagChoices(result.lines ?? []);
      editingTags = null;
      counterparts = {};
      forecastChoices = initialForecastChoices(result.lines ?? []);
      planChoices = {};
      discountChoices = initialDiscountChoices(result.lines ?? []);
      editingCounterpart = null;
      resetCategories();
      tagState.refresh().catch(logFailure);
      filter = "all";
      selection = emptySelection;
      step = "review";
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    } finally {
      planning = false;
    }
  }

  const lines = $derived<ImportPlanLine[]>(plan?.lines ?? []);
  const byIndex = $derived(new Map(lines.map((l) => [l.index, l])));
  const order = $derived(displayOrder(lines));
  const visible = $derived(order.filter((i) => matchesFilter(byIndex.get(i)!, filter)));
  const summary = $derived(summarize(lines, actions, counterparts));
  const targetName = $derived(chosen ? displayName(chosen) : "");
  const nothing = $derived(summary.create + summary.link === 0);
  const replacing = $derived(forecastsFor(lines, actions, forecastChoices, counterparts).length);

  function forecastName(c: { payee: string; description: string }): string {
    return c.payee || c.description;
  }

  function forecastLabel(c: ImportForecastCandidate): string {
    const amount = c.amount === null ? m.imp_forecast_unknown_amount() : (c.estimated ? "~" : "") + formatBRL(c.amount);
    const base = m.imp_forecast_label({ name: forecastName(c), date: formatDate(c.date), amount });
    return c.installmentNo > 0
      ? `${base} · ${m.imp_forecast_installment({ no: String(c.installmentNo), count: String(c.installmentCount) })}`
      : base;
  }

  const newPlans = $derived(newPlansFor(lines, actions, planChoices, forecastChoices, counterparts).length);
  const discounting = $derived(discountsFor(lines, actions, discountChoices, counterparts).length);

  function chooseDiscount(index: number, planId: number) {
    discountChoices = { ...discountChoices, [index]: planId };
  }

  function choosePlan(index: number, on: boolean) {
    planChoices = { ...planChoices, [index]: on };
  }

  function chooseForecast(index: number, transactionId: number) {
    forecastChoices = { ...forecastChoices, [index]: transactionId };
  }

  const filters = $derived.by(() => {
    const c = plan?.counts;
    const all: { id: StatusFilter; label: string; n: number }[] = [
      { id: "all", label: m.imp_filter_all(), n: lines.length },
      { id: "new", label: m.imp_filter_new(), n: c?.new ?? 0 },
      { id: "duplicate", label: m.imp_filter_duplicate(), n: c?.duplicate ?? 0 },
      { id: "possible_duplicate", label: m.imp_filter_possible_duplicate(), n: c?.possibleDuplicate ?? 0 },
      { id: "transfer_pair", label: m.imp_filter_transfer_pair(), n: c?.transferPair ?? 0 },
    ];
    return all.filter((f) => f.id === "all" || f.n > 0);
  });

  function setFilter(next: StatusFilter) {
    filter = next;
    selection = emptySelection;
  }

  function statusLabel(line: ImportPlanLine): string {
    switch (line.status) {
      case "duplicate":
        return m.imp_status_duplicate();
      case "possible_duplicate":
        return m.imp_status_possible_duplicate();
      case "transfer_pair":
        return m.imp_status_transfer_pair();
      default:
        return m.imp_status_new();
    }
  }

  function badgeTone(line: ImportPlanLine): BadgeTone | undefined {
    switch (line.status) {
      case "duplicate":
        return undefined;
      case "possible_duplicate":
        return "warning";
      case "transfer_pair":
        return "info";
      default:
        return "accent";
    }
  }

  const accountName = (id: number) => {
    const a = accountState.list.find((x) => x.id === id);
    return a ? displayName(a) : "";
  };

  function amountClass(line: ImportPlanLine): string {
    const action = actions[line.index];
    if (action === "link" || !isIncluded(action) || isTransfer(counterparts, line.index)) return "fp-amount--transfer";
    return line.amount > 0 ? "fp-amount--income" : "";
  }

  function toggleInclude(line: ImportPlanLine) {
    actions = withIncluded(actions, lines, [line.index], !isIncluded(actions[line.index]));
  }

  function toggleLink(line: ImportPlanLine) {
    actions = { ...actions, [line.index]: actions[line.index] === "link" ? "create" : "link" };
  }

  const counterpartOptions = $derived([
    { value: 0, label: m.imp_counterpart_choose() },
    ...counterpartAccounts(accountState.list, Number(accountId)).map((a) => ({
      value: a.id,
      label: a.name,
      group: a.type === "asset" ? m.accounts_have() : m.accounts_owe(),
    })),
  ]);

  const counterpartLabel = (line: ImportPlanLine) =>
    counterpartDirection(line.amount) === "from" ? m.entry_from_income() : m.entry_to();

  /**
   * Makes the line a transfer with the account (0 restores an ordinary line). Existing payee and
   * tags stay hidden (not sent) so undoing restores them, and any rule offer clears.
   */
  function setCounterpart(line: ImportPlanLine, accountId: number) {
    counterparts = withCounterpart(counterparts, line.index, accountId);
    if (accountId > 0) editingCounterpart = null;
    if (editingPayee === line.index) editingPayee = null;
    if (editingTags === line.index) editingTags = null;
    if (offer?.index === line.index) offer = null;
  }

  function setPayee(line: ImportPlanLine, selection: PayeeSelection) {
    payeeChoices = withPayee(payeeChoices, line.index, selection);
    const payeeId = selection?.id ?? 0;
    if (payeeId !== (categorizedPayee[line.index] ?? line.payee.payeeId)) recategorize(line, payeeId);
  }

  // Re-apply suggested tags only while the user has not edited them.
  async function recategorize(line: ImportPlanLine, payeeId: number) {
    categorizedPayee = { ...categorizedPayee, [line.index]: payeeId };
    try {
      const next = await ImportService.SuggestLine({
        accountId: Number(accountId),
        description: line.description,
        amount: line.amount,
        payeeId,
      });
      if (categorizedPayee[line.index] !== payeeId) return; // the payee changed again meanwhile
      const untouched = sameSet(tagChoices[line.index] ?? [], proposedTags(catOf(line)));
      categories = { ...categories, [line.index]: next };
      if (untouched) tagChoices = { ...tagChoices, [line.index]: proposedTags(next) };
    } catch {
      // The proposal made with the previous payee stays; nothing is lost.
    }
  }

  function payeeDetail(line: ImportPlanLine): string {
    const { bank, maskedDocument: document } = line.payee;
    if (bank && document) return m.imp_payee_detail_both({ bank, document });
    if (bank) return m.imp_payee_detail_bank({ bank });
    return document ? m.imp_payee_detail_document({ document }) : "";
  }

  function payeeKindLabel(kind: ReturnType<typeof payeeKind>): string {
    switch (kind) {
      case "rule":
        return m.imp_payee_kind_rule();
      case "alias":
        return m.imp_payee_kind_alias();
      case "existing":
        return m.imp_payee_kind_existing();
      case "new":
        return m.imp_payee_kind_new();
      case "changed":
        return m.imp_payee_kind_changed();
      default:
        return "";
    }
  }

  const tagOf = (id: number) => findTag(tagState.tree, id);
  const catOf = (line: ImportPlanLine): Categorization => categories[line.index] ?? line;

  function resetCategories() {
    categories = {};
    categorizedPayee = {};
    offer = null;
    declined = new Set();
  }

  function tagsBadge(line: ImportPlanLine): string {
    const c = catOf(line);
    const kind = tagsKind(c, tagChoices[line.index]);
    if (kind === "rule") return m.imp_tags_from_rule({ names: ruleNames(c.rules).join(", ") });
    return kind === "changed" ? m.imp_tags_changed() : "";
  }

  function suggestedBadge(line: ImportPlanLine): boolean {
    const c = catOf(line);
    const kind = tagsKind(c, tagChoices[line.index]);
    return (kind === "rule" || kind === "suggested") && prefilledSuggestion(c) > 0;
  }

  function suggestionWhy(line: ImportPlanLine): string {
    const { source, support, total } = catOf(line).suggestion;
    const n = { support: formatCount(support), total: formatCount(total) };
    if (source === "payee") return total === 1 ? m.imp_suggestion_why_payee_one() : m.imp_suggestion_why_payee(n);
    if (source === "history") return total === 1 ? m.imp_suggestion_why_history_one() : m.imp_suggestion_why_history(n);
    return "";
  }

  function setTags(line: ImportPlanLine, ids: number[]) {
    const before = tagChoices[line.index];
    tagChoices = { ...tagChoices, [line.index]: ids };
    if (correctsTags(catOf(line), before, ids)) offerRule(line, ids);
  }

  function acceptSuggestion(line: ImportPlanLine, tagId: number) {
    const next = withSuggested(tagChoices[line.index], tagId, tagState.tree);
    tagChoices = { ...tagChoices, [line.index]: next };
    offerRule(line, next);
  }

  function offerRule(line: ImportPlanLine, tagIds: number[]) {
    if (tagIds.length === 0 || declined.has(offerKey(line))) return;
    offer = { index: line.index, tagIds };
  }

  function dismissOffer(line: ImportPlanLine) {
    declined = new Set([...declined, offerKey(line)]);
    offer = null;
  }

  function createRule(line: ImportPlanLine, tagIds: number[]) {
    ruleInitial = ruleFormFromLine(line, tagIds, payeeChoices[line.index]?.selection);
    ruleSource = line.index;
    declined = new Set([...declined, offerKey(line)]);
    offer = null;
    ruleOpen = true;
  }

  /** Re-evaluates untouched lines with the new rule; skips the source line and manual edits. */
  async function reevaluateAfterRule() {
    const source = ruleSource;
    ruleSource = -1;
    if (!plan || source < 0) return;
    const state = reviewState();
    const targets = linesToReevaluate(state, source);
    if (targets.length === 0) return;
    try {
      const answers = await ImportService.SuggestLines({
        accountId: Number(accountId),
        lines: targets.map(({ line, payeeId }) => ({
          index: line.index,
          description: line.description,
          amount: line.amount,
          payeeId,
        })),
      });
      if (!plan) return; // the review was left meanwhile
      const result = applyReevaluation(reviewState(), answers ?? [], source);
      categories = result.categories;
      tagChoices = result.tagChoices;
      payeeChoices = result.payeeChoices;
      if (result.updated.length > 0) {
        const payees = result.payees;
        plan = {
          ...plan,
          lines: (plan.lines ?? []).map((l) => (payees[l.index] ? { ...l, payee: payees[l.index] } : l)),
        };
        const n = result.updated.length;
        toasts.push({
          title: n === 1 ? m.imp_rule_applied_one() : m.imp_rule_applied({ count: formatCount(n) }),
          tone: "success",
        });
      }
    } catch {
      // The review keeps what it had; the rule is saved and applies from the next plan.
    }
  }

  const reviewState = (): ReviewState => ({ lines, actions, counterparts, tagChoices, payeeChoices, categories });

  function selectNew(included: boolean) {
    actions = withIncluded(
      actions,
      lines,
      lines.filter((l) => l.status === "new").map((l) => l.index),
      included,
    );
  }

  const selectedCount = $derived(selection.ids.size);
  const selTotal = $derived(selectedTotal(lines, selection.ids));
  let listEl = $state<HTMLElement>();

  function pick(position: number, event: Pick<MouseEvent, "shiftKey" | "ctrlKey" | "metaKey">) {
    selection = clickSelection(selection, position, visible[position], modsOf(event), visible);
  }

  function onrowclick(event: MouseEvent, position: number) {
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest("button, input, select, a, label")) return;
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
    if (
      target &&
      target !== row &&
      ["INPUT", "TEXTAREA", "SELECT", "BUTTON"].includes(target.tagName) &&
      event.key !== "Escape"
    )
      return;
    const mod = event.ctrlKey || event.metaKey;
    if (event.key === "Escape" && selectedCount > 0) {
      event.preventDefault();
      selection = emptySelection;
      return;
    }
    if (mod && event.key.toLowerCase() === "a" && !event.altKey) {
      event.preventDefault();
      selection = selectAll(visible);
      return;
    }
    if (!row || target !== row) return;
    const position = Number(row.dataset.position);
    if (event.key === " ") {
      event.preventDefault();
      pick(position, event);
    } else if ((event.key === "ArrowDown" || event.key === "ArrowUp") && !mod) {
      event.preventDefault();
      const next = clampIndex(position, event.key === "ArrowDown" ? 1 : -1, visible.length);
      if (event.shiftKey) {
        const base =
          selection.anchor === null
            ? clickSelection(selection, position, visible[position], { shift: false, toggle: false }, null)
            : selection;
        selection = clickSelection(base, next, visible[next], { shift: true, toggle: false }, visible);
      }
      focusRow(next);
    }
  }

  function includeSelected(included: boolean) {
    actions = withIncluded(actions, lines, selection.ids, included);
  }

  const confirmLabel = $derived(
    nothing
      ? m.imp_confirm_none()
      : summary.create === 1 && summary.link === 0
        ? m.imp_confirm_one()
        : m.imp_confirm({ count: formatCount(summary.create + summary.link) }),
  );

  async function confirm() {
    if (!file || !plan || nothing || committing) return;
    committing = true;
    const target = Number(accountId);
    try {
      const result = await ImportService.Commit({
        ...request(),
        decisions: decisionsFor(lines, actions),
        payees: payeesFor(lines, actions, payeeChoices, counterparts),
        tags: tagsFor(lines, actions, tagChoices, counterparts),
        counterparts: counterpartsFor(lines, actions, counterparts),
        forecasts: forecastsFor(lines, actions, forecastChoices, counterparts),
        newPlans: newPlansFor(lines, actions, planChoices, forecastChoices, counterparts),
        discounts: discountsFor(lines, actions, discountChoices, counterparts),
      });
      const n = result.created;
      toasts.push({
        title: n === 1 ? m.imp_done_one() : m.imp_done({ count: formatCount(n) }),
        detail: result.linked > 0 ? m.imp_done_detail({ linked: String(result.linked) }) : undefined,
        tone: "success",
        action: { label: m.imp_done_history(), run: () => router.go(historyPath(result.batchId)) },
      });
      accountState.refresh().catch(logFailure);
      void suggestionState.notifyIfNew();
      reset();
      router.go(registerPath(target, { batchId: result.batchId }));
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      if (payloadOf(error)?.code === "import_plan_stale") await startReview();
    } finally {
      committing = false;
    }
  }

  // Leaving the review (or the file) forgets the selection so it never points at other lines.
  $effect(() => {
    void step;
    untrack(() => (selection = emptySelection));
  });

  const periodText = (from: string, to: string) =>
    from && to ? m.imp_period_range({ from: formatDate(from), to: formatDate(to) }) : "";

  usePageSlot(() => ({ help: step === "pick" ? m.imp_intro() : null }));
</script>

<!-- The window-level drop listener (so the webview never opens the file) lives in App.svelte. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="flow" {ondragover} {ondragleave} {ondrop}>
  {#if step === "pick"}
    <div
      class={["fp-card drop", dragging && "dragging"]}
      role="region"
      aria-label={m.imp_drop_zone_label()}
      data-testid="dropzone"
    >
      {#if reading}
        <p class="fp-muted" role="status">{m.imp_reading()}</p>
      {:else}
        <EmptyState
          icon={dragging ? Download : FileUp}
          title={dragging ? m.imp_drop_active() : m.imp_drop_title()}
          text={formats ? m.imp_drop_text({ formats }) : undefined}
          actions={[
            { label: m.imp_pick(), variant: "primary", onclick: chooseWithDialog },
            { label: m.imp_formats_details(), variant: "ghost", onclick: () => (sourcesOpen = true) },
          ]}
        />
      {/if}
    </div>
    <ImportSourcesDialog bind:open={sourcesOpen} {sources} />
    {#if readError}
      <div class="fp-hint fp-hint--error problem" role="alert" data-testid="read-error">
        <TriangleAlert class="fp-ico" aria-hidden="true" />
        <div>
          {#if readError.file}<strong>{m.imp_read_error_title({ file: readError.file })}</strong><br />{/if}
          {readError.message}
        </div>
      </div>
    {/if}
  {:else if step === "account" && file}
    {@const info = file.info.statement}
    <div class={["fp-card file", dragging && "dragging"]}>
      <h2 class="fp-card-title">{m.imp_file_title()}</h2>
      <dl class="facts">
        <div>
          <dt class="fp-card-label">{m.imp_file_name()}</dt>
          <dd data-testid="file-name">{file.name}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_file_source()}</dt>
          <dd data-testid="file-source">{info.sourceName}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_file_kind()}</dt>
          <dd>{kindLabel}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_file_period()}</dt>
          <dd>{periodText(info.periodStart, info.periodEnd)}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_file_lines()}</dt>
          <dd>{formatCount(info.lineCount)}</dd>
        </div>
      </dl>
    </div>

    <div class="fp-card pickaccount">
      {#if noAccount}
        <EmptyState
          icon={Landmark}
          title={kind === "credit_card" ? m.imp_no_account_card() : m.imp_no_account_bank()}
          actions={[{ label: m.imp_create_account(), variant: "primary", onclick: () => router.go("/contas") }]}
        />
      {:else}
        <Select
          label={m.imp_account_label()}
          options={accountOptions}
          bind:value={accountId}
          hint={suggested ? m.imp_account_suggested() : m.imp_account_hint()}
        />
        {#if mismatch}
          <div class="note note--warning" role="alert">
            <TriangleAlert class="fp-ico" aria-hidden="true" />
            <div>
              <p>{m.imp_kind_warning({ kind: kindLabel })}</p>
              <label class="fp-check"><input type="checkbox" bind:checked={confirmKind} />{m.imp_kind_confirm()}</label>
            </div>
          </div>
        {/if}
      {/if}
    </div>
    {#if readError}
      <div class="fp-hint fp-hint--error problem" role="alert" data-testid="read-error">
        <TriangleAlert class="fp-ico" aria-hidden="true" />
        <div><strong>{m.imp_read_error_title({ file: readError.file })}</strong><br />{readError.message}</div>
      </div>
    {/if}
    <div class="fp-actions">
      <Button variant="ghost" onclick={reset}>{m.imp_cancel()}</Button>
      <Button
        variant="primary"
        disabled={!Number(accountId) || (mismatch && !confirmKind) || planning}
        onclick={startReview}
      >
        {planning ? m.imp_checking() : m.imp_review()}
      </Button>
    </div>
  {:else if step === "review" && plan}
    <div class="reviewbar">
      <div>
        <h2 class="fp-card-title">{m.imp_review_title()}</h2>
        <span class="fp-muted">{m.imp_review_for({ file: plan.fileName, account: targetName })}</span>
      </div>
      <span class="fp-actions">
        <Button variant="ghost" onclick={reset}>{m.imp_cancel()}</Button>
        <Button variant="primary" disabled={nothing || committing} onclick={confirm}
          >{committing ? m.imp_importing() : confirmLabel}</Button
        >
      </span>
    </div>

    <div class="fp-card summary" aria-label={m.imp_review_title()}>
      <dl class="facts">
        <div>
          <dt class="fp-card-label">{m.imp_sum_create()}</dt>
          <dd data-testid="sum-create">{formatCount(summary.create)}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_sum_in()}</dt>
          <dd class="fp-amount fp-amount--income" data-testid="sum-in">{formatBRL(summary.inflow, { sign: true })}</dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_sum_out()}</dt>
          <dd><Amount value={summary.outflow} data-testid="sum-out" /></dd>
        </div>
        <div>
          <dt class="fp-card-label">{m.imp_sum_period()}</dt>
          <dd>{periodText(plan.periodStart, plan.periodEnd)}</dd>
        </div>
      </dl>
      {#if summary.transfer > 0}
        <p class="fp-muted line" data-testid="sum-transfer">
          {summary.transfer === 1
            ? m.imp_sum_transfer_one()
            : m.imp_sum_transfer({ count: formatCount(summary.transfer) })}
        </p>
      {/if}
      {#if replacing > 0}
        <p class="fp-muted line" data-testid="sum-forecast">
          {replacing === 1 ? m.imp_sum_forecast_one() : m.imp_sum_forecast({ count: String(replacing) })}
        </p>
      {/if}
      {#if newPlans > 0}
        <p class="fp-muted line" data-testid="sum-plans">
          {newPlans === 1 ? m.imp_sum_plans_one() : m.imp_sum_plans({ count: String(newPlans) })}
        </p>
      {/if}
      {#if discounting > 0}
        <p class="fp-muted line" data-testid="sum-discounts">
          {discounting === 1 ? m.imp_sum_discount_one() : m.imp_sum_discounts({ count: String(discounting) })}
        </p>
      {/if}
      {#if summary.link > 0}
        <p class="fp-muted line" data-testid="sum-linked">
          {summary.link === 1 ? m.imp_sum_linked_one() : m.imp_sum_linked({ count: String(summary.link) })}
        </p>
      {/if}
      {#if plan.balance}
        {@const b = plan.balance}
        {#if b.difference === 0}
          <p class="fp-muted line" data-testid="balance-check">
            {m.imp_balance_ok({ statement: formatBRL(b.statementBalance), date: formatDate(b.date) })}
          </p>
        {:else}
          <p class="fp-muted line" data-testid="balance-check">
            {m.imp_balance_diff({
              date: formatDate(b.date),
              statement: formatBRL(b.statementBalance),
              ledger: formatBRL(b.ledgerBalance),
              difference: formatBRL(Math.abs(b.difference)),
            })}
          </p>
        {/if}
      {/if}
      {#if (plan.overdueForecasts ?? []).length > 0}
        <div class="note note--info" role="status" data-testid="overdue-forecasts">
          <Info class="fp-ico" aria-hidden="true" />
          <div>
            <p><strong>{m.imp_overdue_title()}</strong></p>
            <p>{m.imp_overdue_text()}</p>
            <ul>
              {#each plan.overdueForecasts ?? [] as c (c.transactionId)}
                <li data-testid="overdue-forecast">
                  {forecastLabel(c)}
                  <Badge tone="negative">{m.sched_overdue()}</Badge>
                </li>
              {/each}
            </ul>
          </div>
        </div>
      {/if}
      {#if plan.sameFileBatchId > 0}
        <div class="note note--info" role="status" data-testid="same-file">
          <Info class="fp-ico" aria-hidden="true" />
          <p>{m.imp_same_file()}</p>
        </div>
      {/if}
    </div>

    {#if plan.statement.cardInvoice}
      {@const inv = plan.statement.cardInvoice}
      <div class="fp-card summary invoice" data-testid="invoice-summary">
        <h2 class="fp-card-title">{m.imp_invoice_title()}</h2>
        <dl class="facts">
          {#if inv.closingDate}<div>
              <dt class="fp-card-label">{m.imp_invoice_closing()}</dt>
              <dd data-testid="invoice-closing">{formatDate(inv.closingDate)}</dd>
            </div>{/if}
          {#if inv.dueDate}<div>
              <dt class="fp-card-label">{m.imp_invoice_due()}</dt>
              <dd data-testid="invoice-due">{formatDate(inv.dueDate)}</dd>
            </div>{/if}
          <div>
            <dt class="fp-card-label">{m.imp_invoice_total()}</dt>
            <dd><Amount value={inv.total} data-testid="invoice-total" /></dd>
          </div>
          <div>
            <dt class="fp-card-label">{m.imp_invoice_previous()}</dt>
            <dd><Amount value={inv.previousTotal} data-testid="invoice-previous" /></dd>
          </div>
        </dl>
        {#if inv.cards?.length}
          <ul class="invoice-cards" aria-label={m.imp_invoice_cards()} data-testid="invoice-cards">
            {#each inv.cards as card (card.last4)}
              <li class="fp-muted">
                {m.imp_invoice_card({ last4: card.last4 })}: {card.lineCount === 1
                  ? m.imp_invoice_card_lines_one()
                  : m.imp_invoice_card_lines({ count: formatCount(card.lineCount) })}{#if card.total !== null}, {formatBRL(
                    card.total,
                  )}{/if}
              </li>
            {/each}
          </ul>
        {/if}
        {#if inv.summaryOnlyCharges?.length}
          <div class="note note--info" role="status" data-testid="invoice-summary-only">
            <Info class="fp-ico" aria-hidden="true" />
            <div>
              <p><strong>{m.imp_invoice_only_title()}</strong></p>
              <p>{m.imp_invoice_only_text()}</p>
              <ul class="invoice-charges">
                {#each inv.summaryOnlyCharges as charge (charge.kind)}
                  <li data-testid="invoice-charge-{charge.kind}">
                    {chargeLabel(charge.kind)}: {formatBRL(charge.amount)}
                  </li>
                {/each}
              </ul>
            </div>
          </div>
        {/if}
      </div>
    {/if}

    <div class="toolbar">
      <div class="fp-tabs" role="tablist" aria-label={m.imp_filter_label()}>
        {#each filters as f (f.id)}
          <button
            type="button"
            class="fp-ftab"
            role="tab"
            aria-selected={filter === f.id}
            onclick={() => setFilter(f.id)}
          >
            {f.label}<span class="fp-ftab-n">{formatCount(f.n)}</span>
          </button>
        {/each}
      </div>
      <span class="bulk">
        <Button variant="quiet" size="sm" onclick={() => selectNew(true)}>{m.imp_select_new()}</Button>
        <Button variant="quiet" size="sm" onclick={() => selectNew(false)}>{m.imp_select_none()}</Button>
      </span>
    </div>

    {#if selectedCount > 0}
      <div class="fp-batchbar bar" role="region" aria-label={m.imp_batch_label()}>
        <strong data-testid="batch-count"
          >{selectedCount === 1 ? m.imp_selected_one() : m.imp_selected({ count: formatCount(selectedCount) })}</strong
        >
        <span class="fp-batchbar-total" data-testid="batch-total">{formatBRL(selTotal)}</span>
        <button type="button" onclick={() => includeSelected(true)}>{m.imp_batch_include()}</button>
        <button type="button" onclick={() => includeSelected(false)}>{m.imp_batch_exclude()}</button>
        <button type="button" onclick={() => (selection = emptySelection)}>{m.imp_batch_clear()}</button>
      </div>
    {/if}

    {#if visible.length === 0}
      <div class="fp-card fp-card--center">
        <EmptyState
          icon={Search}
          tone="neutral"
          title={m.imp_empty_filtered_title()}
          text={m.imp_empty_filtered_text()}
          actions={[{ label: m.imp_filter_all(), onclick: () => setFilter("all") }]}
        />
      </div>
    {:else}
      <!-- A scrollable region must be reachable by keyboard; the rows inside are the focus stops. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div
        class="fp-card fp-table-card list"
        role="region"
        tabindex="0"
        aria-label={m.imp_list_label()}
        bind:this={listEl}
        onkeydown={onlistkeydown}
      >
        <div class="fp-table" role="table" aria-rowcount={visible.length + 1}>
          <div class="fp-tr fp-tr--head head" role="row">
            <span role="columnheader"><span class="fp-sr">{m.imp_col_include()}</span></span>
            <span role="columnheader">{m.imp_col_date()}</span>
            <span role="columnheader">{m.imp_col_description()}</span>
            <span role="columnheader" class="fp-num">{m.imp_col_amount()}</span>
            <span role="columnheader">{m.imp_col_status()}</span>
          </div>
          {#each visible as lineIndex, position (lineIndex)}
            {@const line = byIndex.get(lineIndex)!}
            {@const action = actions[line.index]}
            {@const selected = selection.ids.has(line.index)}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div
              class={["fp-tr fp-tr--body row", selected && "fp-tr--selected"]}
              role="row"
              tabindex="0"
              data-position={position}
              data-status={line.status}
              aria-rowindex={position + 2}
              aria-selected={selected}
              onclick={(event) => onrowclick(event, position)}
            >
              <span role="cell" class="check">
                <input
                  type="checkbox"
                  aria-label={m.imp_include_aria({ description: line.description })}
                  checked={isIncluded(action)}
                  disabled={!canInclude(line)}
                  title={line.status === "duplicate" ? m.imp_locked() : undefined}
                  onchange={() => toggleInclude(line)}
                />
              </span>
              <span role="cell" class="fp-tnum">{formatDate(line.date)}</span>
              <span role="cell" class="desc">
                <span class={["dtext", !isIncluded(action) && "fp-muted"]} title={line.description}
                  >{line.description}</span
                >
                {#if action === "create" && (isTransfer(counterparts, line.index) || editingCounterpart === line.index)}
                  <span class="counterpart" data-testid="counterpart">
                    {#if editingCounterpart === line.index}
                      <span class="cpfield">
                        <Select
                          label={counterpartLabel(line)}
                          options={counterpartOptions}
                          bind:value={
                            () => counterparts[line.index] ?? 0, (value) => setCounterpart(line, Number(value))
                          }
                        />
                      </span>
                      <Button variant="quiet" size="sm" onclick={() => (editingCounterpart = null)}
                        >{m.imp_counterpart_cancel()}</Button
                      >
                    {:else}
                      <span class="fp-muted">{counterpartLabel(line)}:</span>
                      <strong class="pname" data-testid="counterpart-name"
                        >{accountName(counterparts[line.index])}</strong
                      >
                      <Badge tone="info">{m.imp_counterpart_badge()}</Badge>
                      <Button
                        variant="quiet"
                        size="sm"
                        aria-label={m.imp_counterpart_change_aria({ description: line.description })}
                        onclick={() => (editingCounterpart = line.index)}
                      >
                        {m.imp_counterpart_change()}
                      </Button>
                      <Button
                        variant="quiet"
                        size="sm"
                        aria-label={m.imp_counterpart_remove_aria({ description: line.description })}
                        onclick={() => setCounterpart(line, 0)}
                      >
                        {m.imp_counterpart_remove()}
                      </Button>
                    {/if}
                  </span>
                  {#if isTransfer(counterparts, line.index)}<span class="fp-muted hint">{m.imp_counterpart_hint()}</span
                    >{/if}
                {:else if action === "create"}
                  {#if line.forecast}
                    {@const f = line.forecast}
                    <span
                      class="forecast"
                      role="group"
                      aria-label={m.imp_forecast_group()}
                      data-testid="forecast-offer"
                    >
                      <span class="fp-muted">{m.imp_forecast_looks_like()}</span>
                      {#each [f.best, ...(f.alternatives ?? [])] as c (c.transactionId)}
                        <label class="fp-check">
                          <input
                            type="radio"
                            name="forecast-{line.index}"
                            checked={forecastChoices[line.index] === c.transactionId}
                            onchange={() => chooseForecast(line.index, c.transactionId)}
                          />
                          {m.imp_forecast_use()}: {forecastLabel(c)}
                        </label>
                      {/each}
                      <label class="fp-check">
                        <input
                          type="radio"
                          name="forecast-{line.index}"
                          checked={!forecastChoices[line.index]}
                          onchange={() => chooseForecast(line.index, 0)}
                        />
                        {m.imp_forecast_create_new()}
                      </label>
                      {#if f.anticipated}<Badge tone="info">{m.imp_forecast_anticipated()}</Badge>{/if}
                      {#if f.confidence !== "high"}<span class="fp-muted">{m.imp_forecast_low()}</span>{/if}
                    </span>
                  {/if}
                  {#if line.installmentOffer && !forecastChoices[line.index]}
                    {@const o = line.installmentOffer}
                    <label class="fp-check forecast" data-testid="plan-offer">
                      <input
                        type="checkbox"
                        checked={!!planChoices[line.index]}
                        onchange={(e) => choosePlan(line.index, e.currentTarget.checked)}
                      />
                      {m.imp_plan_create({ no: String(o.no), count: String(o.count) })}
                    </label>
                  {/if}
                  {#if line.discount}
                    <span
                      class="forecast"
                      role="group"
                      aria-label={m.imp_discount_group()}
                      data-testid="discount-offer"
                    >
                      <span class="fp-muted">{m.imp_discount_looks_like()}</span>
                      {#each line.discount.plans ?? [] as p (p.planId)}
                        <label class="fp-check">
                          <input
                            type="radio"
                            name="discount-{line.index}"
                            checked={discountChoices[line.index] === p.planId}
                            onchange={() => chooseDiscount(line.index, p.planId)}
                          />
                          {m.imp_discount_use({ name: p.description, count: String(p.count) })}
                        </label>
                      {/each}
                      <label class="fp-check">
                        <input
                          type="radio"
                          name="discount-{line.index}"
                          checked={!discountChoices[line.index]}
                          onchange={() => chooseDiscount(line.index, 0)}
                        />
                        {m.imp_discount_ordinary()}
                      </label>
                    </span>
                  {/if}
                  {@const choice = payeeChoices[line.index]}
                  {@const kind = payeeKind(line.payee, choice)}
                  {@const chosenTags = tagChoices[line.index] ?? []}
                  {@const badge = tagsBadge(line)}
                  {@const offered = offeredSuggestion(catOf(line), chosenTags, tagState.tree)}
                  {@const offeredTag = offered ? tagOf(offered) : undefined}
                  <span class="payee" data-testid="payee">
                    {#if editingPayee === line.index}
                      <span class="payeefield">
                        <PayeeField
                          label={m.imp_payee_label()}
                          value={choice?.selection ?? null}
                          allowCreate
                          placeholder={m.imp_payee_placeholder()}
                          onchange={(value) => setPayee(line, value)}
                        />
                      </span>
                      <Button variant="quiet" size="sm" onclick={() => (editingPayee = null)}
                        >{m.imp_payee_done()}</Button
                      >
                    {:else}
                      <span class="fp-muted">{m.imp_payee_label()}:</span>
                      <strong class="pname" data-testid="payee-name"
                        >{choice?.selection ? choice.selection.name : m.imp_payee_none()}</strong
                      >
                      {#if kind}<Badge data-kind={kind}>{payeeKindLabel(kind)}</Badge>{/if}
                      <Button
                        variant="quiet"
                        size="sm"
                        aria-label={m.imp_payee_change_aria({ description: line.description })}
                        onclick={() => (editingPayee = line.index)}
                      >
                        {m.imp_payee_change()}
                      </Button>
                    {/if}
                  </span>
                  {#if payeeDetail(line)}<span class="fp-muted hint">{payeeDetail(line)}</span>{/if}
                  {#if offersRemember(line.payee, choice)}
                    <label class="fp-check remember">
                      <input
                        type="checkbox"
                        aria-label={m.imp_payee_remember_aria({ description: line.description })}
                        checked={choice?.remember ?? false}
                        onchange={(event) =>
                          (payeeChoices = withRemember(payeeChoices, line.index, event.currentTarget.checked))}
                      />{m.imp_payee_remember()}
                    </label>
                  {/if}
                  <span class="tags" data-testid="tags">
                    {#if editingTags === line.index}
                      <span class="tagfield">
                        <TagPicker
                          label={m.imp_tags_label()}
                          selected={chosenTags}
                          onchange={(ids) => setTags(line, ids)}
                          multiple
                          placeholder={m.imp_tags_placeholder()}
                          emptyText={m.imp_tags_empty()}
                          allowCreate
                        />
                      </span>
                      <Button variant="quiet" size="sm" onclick={() => (editingTags = null)}>{m.imp_tags_done()}</Button
                      >
                    {:else}
                      <span class="fp-muted">{m.imp_tags_label()}:</span>
                      {#if chosenTags.length === 0}
                        <strong class="pname" data-testid="tags-none">{m.imp_tags_none()}</strong>
                      {:else}
                        {#each chosenTags as id (id)}
                          {@const tag = tagOf(id)}
                          {#if tag}<TagChip {tag} />{/if}
                        {/each}
                      {/if}
                      {#if badge}<Badge data-testid="tags-origin">{badge}</Badge>{/if}
                      {#if suggestedBadge(line)}<Badge data-testid="tags-suggested" title={suggestionWhy(line)}
                          >{m.imp_tags_suggested()}</Badge
                        >{/if}
                      <Button
                        variant="quiet"
                        size="sm"
                        aria-label={m.imp_tags_change_aria({ description: line.description })}
                        onclick={() => (editingTags = line.index)}
                      >
                        {m.imp_tags_change()}
                      </Button>
                    {/if}
                  </span>
                  {#if offeredTag}
                    <span class="suggest" data-testid="suggestion">
                      <Badge tone="dashed">{m.imp_suggestion_label()}</Badge>
                      <TagChip tag={offeredTag} />
                      <Button
                        variant="secondary"
                        size="sm"
                        aria-label={m.imp_suggestion_accept_aria({
                          tag: offeredTag.name,
                          description: line.description,
                        })}
                        onclick={() => acceptSuggestion(line, offered)}
                      >
                        {m.imp_suggestion_accept()}
                      </Button>
                      <span class="fp-muted hint">{suggestionWhy(line)}</span>
                    </span>
                  {/if}
                  {#if offer && offer.index === line.index}
                    {@const offerIds = offer.tagIds}
                    <RuleOffer
                      tag={offerIds
                        .map((id) => tagOf(id)?.name ?? "")
                        .filter(Boolean)
                        .join(", ")}
                      text={ruleText(line)}
                      oncreate={() => createRule(line, offerIds)}
                      ondismiss={() => dismissOffer(line)}
                    />
                  {/if}
                  {#if counterpartOptions.length > 1}
                    <span class="linkrow">
                      <Button
                        variant="quiet"
                        size="sm"
                        icon={ArrowLeftRight}
                        aria-label={m.imp_counterpart_open_aria({ description: line.description })}
                        onclick={() => (editingCounterpart = line.index)}
                      >
                        {counterpartDirection(line.amount) === "from"
                          ? m.imp_counterpart_open_from()
                          : m.imp_counterpart_open_to()}
                      </Button>
                    </span>
                  {/if}
                {/if}
                {#if line.status === "possible_duplicate"}
                  <span class="fp-muted hint">{m.imp_possible_hint()}</span>
                {:else if line.status === "duplicate"}
                  <span class="fp-muted hint">{m.imp_locked()}</span>
                {:else if line.status === "transfer_pair"}
                  <span class="fp-muted hint">
                    {line.matchAccountId
                      ? m.imp_pair_hint({ account: accountName(line.matchAccountId) })
                      : m.imp_pair_hint_unknown()}
                    {#if action === "link"}{m.imp_link_hint({ account: accountName(line.matchAccountId) })}{/if}
                  </span>
                  {#if canLink(line) && isIncluded(action)}
                    <span class="linkrow">
                      <Button
                        variant={action === "link" ? "soft" : "secondary"}
                        size="sm"
                        icon={Link2}
                        aria-pressed={action === "link"}
                        onclick={() => toggleLink(line)}
                      >
                        {action === "link" ? m.imp_unlink() : m.imp_link()}
                      </Button>
                    </span>
                  {/if}
                {/if}
              </span>
              <span role="cell" class={["fp-num fp-amount", amountClass(line)]}
                >{formatBRL(line.amount, { symbol: false, sign: true })}</span
              >
              <span role="cell" class="status">
                {#if action === "link"}
                  <Badge tone="info">{m.imp_status_linked()}</Badge>
                {:else}
                  <Badge tone={badgeTone(line)}>{statusLabel(line)}</Badge>
                {/if}
              </span>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  {/if}
</div>

<RuleDialog bind:open={ruleOpen} initial={ruleInitial} onsaved={reevaluateAfterRule} />

<style>
  .flow {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    /* The columns adapt to the room the screen has (it depends on the sidebar form), not to the window. */
    container: imp / inline-size;
  }
  .intro {
    margin: 0;
    max-width: 70ch;
  }
  .drop {
    display: flex;
    justify-content: center;
    padding: var(--space-8) var(--space-6);
    outline: 2px dashed var(--line);
    outline-offset: -8px;
  }
  .drop.dragging,
  .file.dragging {
    outline: 2px dashed var(--accent);
    outline-offset: -8px;
    background: var(--accent-soft);
  }
  .problem {
    align-items: flex-start;
    max-width: 70ch;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-8);
    margin: var(--space-2) 0 0;
  }
  .facts > div {
    min-width: 0;
  }
  .facts dd {
    margin: 0;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .pickaccount {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    max-width: 520px;
  }
  .note {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    padding: var(--space-3);
    border-radius: var(--radius-md);
    font-size: 13px;
    font-weight: 600;
  }
  .note p {
    margin: 0 0 var(--space-2);
  }
  .note p:last-child {
    margin: 0;
  }
  .note--warning {
    background: var(--warning-soft);
    color: var(--warning);
  }
  .note--info {
    background: var(--info-soft);
    color: var(--info);
    margin-top: var(--space-2);
  }
  .reviewbar {
    position: sticky;
    top: calc(-1 * var(--space-4));
    z-index: 2;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    flex-wrap: wrap;
    padding: var(--space-2) 0;
    background: var(--bg);
  }
  .invoice {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .invoice-cards,
  .invoice-charges {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .invoice-charges {
    font-weight: 700;
  }
  .summary .line {
    margin: var(--space-2) 0 0;
  }
  .toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    flex-wrap: wrap;
  }
  .toolbar .fp-tabs {
    gap: var(--space-2);
  }
  .bulk {
    display: flex;
    gap: var(--space-1);
  }
  .bar {
    align-self: flex-start;
  }
  .list {
    --cols: 28px 84px minmax(0, 1fr) 112px 190px;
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
  .check {
    display: flex;
    align-items: center;
    height: 24px;
  }
  .desc {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    line-height: 24px;
  }
  .dtext {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hint {
    font-size: 12px;
    line-height: 16px;
    font-weight: 600;
  }
  .linkrow {
    margin: 2px 0 var(--space-1);
  }
  .payee {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    font-size: 13px;
    max-width: 100%;
  }
  .payee .pname {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .payeefield {
    flex: 1 1 220px;
    min-width: 180px;
  }
  .tags {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    font-size: 13px;
    max-width: 100%;
  }
  .tagfield {
    flex: 1 1 260px;
    min-width: 200px;
  }
  .counterpart {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    font-size: 13px;
    max-width: 100%;
  }
  .counterpart .pname {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cpfield {
    flex: 1 1 220px;
    min-width: 180px;
  }
  .remember {
    font-size: 12px;
    line-height: 16px;
  }
  .suggest {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    font-size: 13px;
    max-width: 100%;
  }
  .status {
    display: flex;
    align-items: center;
    height: 24px;
  }
  @container imp (max-width: 859px) {
    .list {
      --cols: 28px 84px minmax(0, 1fr) 100px 150px;
    }
  }
  @container imp (max-width: 639px) {
    .list {
      --cols: 28px minmax(0, 1fr) auto;
    }
    .list .head {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      padding: 0;
    }
    .list .row {
      grid-template-areas:
        "check date amount"
        "check desc desc"
        "check status status";
      row-gap: 2px;
      padding-top: var(--space-2);
      padding-bottom: var(--space-2);
    }
    .list .row > :nth-child(1) {
      grid-area: check;
    }
    .list .row > :nth-child(2) {
      grid-area: date;
    }
    .list .row > :nth-child(3) {
      grid-area: desc;
    }
    .list .row > :nth-child(4) {
      grid-area: amount;
    }
    .list .row > :nth-child(5) {
      grid-area: status;
    }
  }
</style>
