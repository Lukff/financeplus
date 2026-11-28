<script module lang="ts">
  /** Whether "Mais opções" was left open; kept for the session (until the app closes), never saved. */
  let moreRemembered = false;
</script>

<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import DateInput from "$lib/components/DateInput.svelte";
  import { untrack } from "svelte";
  import { ScheduleService } from "$bindings";
  import type { DateView, ScheduleSuggestionView, ScheduleView } from "$bindings";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import { rootLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { payeeFields, selectionFromDetail, type PayeeSelection } from "$lib/payees";
  import type { Rule } from "$lib/recurrence";
  import {
    describeRule,
    emptyForm,
    formFromRule,
    joinNames,
    monthName,
    ruleFromForm,
    weekdayDate,
    weekdayName,
    RECURRENCE_MODES,
    type AmountState,
    type Adjust,
    type Pattern,
    type RuleForm,
  } from "$lib/schedule";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    /** Null creates a new schedule. */
    schedule: ScheduleView | null;
    /** Prefills the form and links past occurrences on save. */
    suggestion?: ScheduleSuggestionView | null;
    onsaved?: (info?: { linked: number }) => void;
  }

  let { open = $bindable(), schedule, suggestion = null, onsaved }: Props = $props();

  type Kind = "expense" | "income" | "transfer";

  let name = $state("");
  let kind = $state<Kind>("expense");
  let fromId = $state(0);
  let toId = $state(0);
  let amountState = $state<AmountState>("fixed");
  let amount = $state<number | null>(null);
  let payee = $state.raw<PayeeSelection>(null);
  let tagIds = $state<number[]>([]);
  let adjust = $state<Adjust>("none");
  let form = $state<RuleForm>(emptyForm(isoToday()));
  let preview = $state<DateView[]>([]);
  let previewError = $state("");
  let error = $state("");
  let scopeAsk = $state(false);
  let moreOpen = $state(false);
  let monthsOpen = $state(false);

  function isoToday(): string {
    const override = (globalThis as { __mockToday?: string }).__mockToday;
    if (override) return override;
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  // The amount is in the currency of the real account the money leaves (or, for income, enters).
  const amountCurrency = $derived(
    accountState.list.find((a) => a.id === (kind === "income" ? toId : fromId))?.currency || undefined,
  );
  const usable = $derived(accountState.list.filter((a) => !a.root && !a.placeholder && !a.closed && !a.hidden));
  const real = $derived(
    usable.filter((a) => a.type === "asset" || a.type === "liability").map((a) => ({ value: a.id, label: a.name })),
  );
  const expenseTargets = $derived([
    { value: 0, label: rootLabel("expense") },
    ...usable.filter((a) => a.type === "expense").map((a) => ({ value: a.id, label: a.name })),
  ]);
  const incomeSources = $derived([
    { value: 0, label: rootLabel("income") },
    ...usable.filter((a) => a.type === "income").map((a) => ({ value: a.id, label: a.name })),
  ]);
  const fromOptions = $derived(kind === "income" ? incomeSources : real);
  const toOptions = $derived(kind === "expense" ? expenseTargets : real);

  // A fresh form each time the dialog opens; only `open` and `schedule` start it (it reads the account
  // list to pick defaults, and refreshing that list must not start it again).
  $effect(() => {
    if (!open) return;
    const editing = schedule;
    const from = suggestion;
    untrack(() => start(editing, from));
  });

  function start(schedule: ScheduleView | null, from: ScheduleSuggestionView | null) {
    error = "";
    scopeAsk = false;
    scopeChoice = "next";
    moreOpen = moreRemembered;
    monthsOpen = false;
    accountState.refresh().catch(logFailure);
    tagState.refresh().catch(logFailure);
    if (schedule) {
      name = schedule.name;
      kind = schedule.kind as Kind;
      fromId = schedule.fromId;
      toId = schedule.toId;
      amountState = schedule.amountState as AmountState;
      amount = schedule.amount || null;
      payee = selectionFromDetail({ payeeId: schedule.payeeId, payeeName: schedule.payeeName });
      tagIds = [...(schedule.tagIds ?? [])];
      adjust = schedule.adjust as Adjust;
      form = formFromRule(schedule.rule as unknown as Rule, isoToday());
      monthsOpen = form.months.length > 0;
      moreOpen =
        moreRemembered ||
        tagIds.length > 0 ||
        !!payee ||
        adjust !== "none" ||
        form.months.length > 0 ||
        form.end !== "never";
    } else if (from) {
      name = from.payeeName || from.description;
      kind = from.kind as Kind;
      fromId = from.fromId;
      toId = from.toId;
      amountState = from.amountState as AmountState;
      amount = from.amount || null;
      payee = from.payeeId ? { id: from.payeeId, name: from.payeeName } : null;
      tagIds = [];
      adjust = from.adjust as Adjust;
      form = formFromRule({ ...(from.rule as unknown as Rule), start: from.next }, from.next);
    } else {
      name = "";
      kind = "expense";
      amountState = "fixed";
      amount = null;
      payee = null;
      tagIds = [];
      adjust = "none";
      form = emptyForm(isoToday());
      fromId = real[0]?.value ?? 0;
      toId = 0;
    }
  }

  // The accounts may arrive after the form opened (the list loads in the background): the account a
  // side needs but has none yet takes the first one, as the select already shows it.
  $effect(() => {
    if (!open || real.length === 0) return;
    const first = real[0].value;
    untrack(() => {
      const known = (id: number) => real.some((o) => o.value === id);
      if (kind !== "income" && !known(fromId)) fromId = first;
      if (kind !== "expense" && !known(toId))
        toId = kind === "income" ? first : (real.find((o) => o.value !== fromId)?.value ?? 0);
    });
  });

  function pickKind(next: Kind) {
    kind = next;
    tagIds = next === "transfer" ? [] : tagIds;
    if (next === "income") {
      fromId = 0;
      toId = real[0]?.value ?? 0;
    } else if (next === "expense") {
      fromId = real[0]?.value ?? 0;
      toId = 0;
    } else {
      fromId = real[0]?.value ?? 0;
      toId = real.find((o) => o.value !== fromId)?.value ?? 0;
    }
  }

  const rule = $derived(ruleFromForm(form));

  const endOptions = [
    { value: "never", label: m.sched_form_end_never() },
    { value: "date", label: m.sched_form_end_date() },
    { value: "count", label: m.sched_form_end_count() },
  ];

  const summary = $derived.by(() => {
    if (!name.trim() || !rule) return "";
    const parts = [name.trim()];
    if (amountState === "fixed" && amount) parts.push(formatBRL(amount, { currency: amountCurrency }));
    else if (amountState === "estimated" && amount)
      parts.push(m.sched_amount_estimated({ amount: formatBRL(amount, { currency: amountCurrency }) }));
    parts.push(describeRule(rule as unknown as Rule, adjust));
    return parts.join(" · ");
  });
  const monthsText = $derived(
    form.months.length === 0
      ? m.sched_form_months_all()
      : m.sched_form_months_some({
          months: [...form.months]
            .sort((a, b) => a - b)
            .map((n) => monthName(n).slice(0, 3).toLowerCase())
            .join(", "),
        }),
  );

  $effect(() => {
    const r = rule;
    const a = adjust;
    if (!open) return;
    if (!r) {
      preview = [];
      previewError = "";
      return;
    }
    const timer = setTimeout(() => {
      ScheduleService.Preview(r as never, a, 5).then(
        (rows) => {
          preview = rows ?? [];
          previewError = "";
        },
        (e) => {
          preview = [];
          previewError = errorMessage(e);
        },
      );
    }, 150);
    return () => clearTimeout(timer);
  });

  function payload() {
    return {
      name,
      description: "",
      kind,
      fromId,
      toId,
      amountState,
      amount: amountState === "unknown" ? 0 : (amount ?? 0),
      tagIds: kind === "transfer" ? [] : tagIds,
      rule: rule as never,
      adjust,
      ...payeeFields(payee, false),
    };
  }

  async function save(scope = "next") {
    error = "";
    if (!rule) return false;
    try {
      if (schedule) await ScheduleService.Update(schedule.id, payload(), scope);
      else if (suggestion) {
        const made = await ScheduleService.CreateFromSuggestion(payload(), suggestion.transactionIds ?? []);
        toasts.push({ title: m.sugg_toast_created({ count: String(made.linked) }), tone: "success" });
        onsaved?.({ linked: made.linked });
        return;
      } else await ScheduleService.Create(payload());
      toasts.push({ title: schedule ? m.sched_toast_saved() : m.sched_toast_created(), tone: "success" });
      onsaved?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }

  // Editing asks which dates change; creating just saves.
  async function confirm() {
    if (schedule && !scopeAsk) {
      scopeAsk = true;
      return false;
    }
    return save(scopeChoice);
  }

  let scopeChoice = $state("next");
  /** What still keeps the form from saving, named as the fields are, so a gray button is never a mystery. */
  const missing = $derived.by(() => {
    const out: string[] = [];
    if (!name.trim()) out.push(m.sched_form_name());
    if (kind !== "income" && !fromId) out.push(m.entry_from_expense());
    if (kind !== "expense" && !toId) out.push(m.entry_to());
    if (amountState !== "unknown" && !amount) out.push(m.sched_form_amount());
    if (!rule) out.push(m.sched_form_repeat());
    return out.map((s) => s.toLowerCase());
  });
  const canSave = $derived(
    !!name.trim() &&
      !!rule &&
      (amountState === "unknown" || !!amount) &&
      !!(kind === "income" || fromId) &&
      !!(kind === "expense" || toId),
  );

  const modeLabels: Record<Pattern, () => string> = {
    monthday: () => m.sched_form_pattern_monthday(),
    lastday: () => m.sched_form_pattern_lastday(),
    interval: () => m.sched_form_pattern_interval(),
    weekdays: () => m.sched_form_pattern_weekdays(),
    nth: () => m.sched_form_pattern_nth(),
  };
  const nthOptions = [
    { value: 1, label: m.sched_form_nth_first() },
    { value: 2, label: m.sched_form_nth_second() },
    { value: 3, label: m.sched_form_nth_third() },
    { value: 4, label: m.sched_form_nth_fourth() },
    { value: -1, label: m.sched_form_nth_last() },
  ];
  const unitOptions = [
    { value: "days", label: m.sched_form_unit_days() },
    { value: "weeks", label: m.sched_form_unit_weeks() },
    { value: "months", label: m.sched_form_unit_months() },
  ];
  const adjustOptions = [
    { value: "none", label: m.sched_form_adjust_none() },
    { value: "previous", label: m.sched_form_adjust_previous() },
    { value: "next", label: m.sched_form_adjust_next() },
  ];
  const weekdayNumbers = [1, 2, 3, 4, 5, 6, 7];
  const monthNumbers = Array.from({ length: 12 }, (_, i) => i + 1);

  function toggle(list: number[], n: number): number[] {
    return list.includes(n) ? list.filter((x) => x !== n) : [...list, n];
  }
</script>

<Dialog
  bind:open
  wide
  title={schedule ? m.sched_form_edit_title() : m.sched_form_new_title()}
  confirmLabel={m.sched_form_save()}
  confirmDisabled={!canSave}
  onconfirm={confirm}
>
  {#if scopeAsk}
    <div class="fp-field" data-testid="sched-scope">
      <span class="fp-label" id="scope-label">{m.sched_form_scope_title()}</span>
      <div class="fp-segment" role="group" aria-labelledby="scope-label">
        <button type="button" aria-pressed={scopeChoice === "next"} onclick={() => (scopeChoice = "next")}
          >{m.sched_form_scope_next()}</button
        >
        <button type="button" aria-pressed={scopeChoice === "all"} onclick={() => (scopeChoice = "all")}
          >{m.sched_form_scope_all()}</button
        >
      </div>
    </div>
  {:else}
    <div class="fp-segment" role="group" aria-label={m.sched_form_kind()}>
      <button type="button" aria-pressed={kind === "expense"} onclick={() => pickKind("expense")}
        >{m.entry_expense()}</button
      >
      <button type="button" aria-pressed={kind === "income"} onclick={() => pickKind("income")}
        >{m.entry_income()}</button
      >
      <button type="button" aria-pressed={kind === "transfer"} onclick={() => pickKind("transfer")}
        >{m.entry_transfer()}</button
      >
    </div>

    <TextField
      label={m.sched_form_name()}
      placeholder={m.sched_form_name_placeholder()}
      bind:value={name}
      autocomplete="off"
      data-autofocus
    />

    <div class="value">
      <div class="kind fp-segment" role="group" aria-label={m.sched_form_amount_state()}>
        <button
          type="button"
          aria-label={m.sched_form_state_fixed()}
          aria-pressed={amountState === "fixed"}
          onclick={() => (amountState = "fixed")}>{m.sched_form_state_fixed_short()}</button
        >
        <button
          type="button"
          aria-label={m.sched_form_state_estimated()}
          aria-pressed={amountState === "estimated"}
          onclick={() => (amountState = "estimated")}>{m.sched_form_state_estimated_short()}</button
        >
        <button
          type="button"
          aria-label={m.sched_form_state_unknown()}
          aria-pressed={amountState === "unknown"}
          onclick={() => (amountState = "unknown")}>{m.sched_form_state_unknown_short()}</button
        >
      </div>
      {#if amountState !== "unknown"}
        <MoneyInput size="lg" label={m.sched_form_amount()} currency={amountCurrency} bind:value={amount} />
      {:else}
        <span class="fp-label">{m.sched_form_amount()}</span>
        <span class="fp-hint">{m.sched_form_amount_unknown_hint()}</span>
      {/if}
    </div>

    <div class="flow">
      <Select
        label={kind === "income" ? m.entry_from_income() : m.entry_from_expense()}
        options={fromOptions}
        bind:value={fromId}
        id="sched-from"
      />
      <Select label={m.entry_to()} options={toOptions} bind:value={toId} id="sched-to" />
    </div>

    <div class="fp-field">
      <span class="fp-label">{m.sched_form_repeat()}</span>
      <div class="sent">
        <div class="fp-control fp-control--sm">
          <select class="fp-input" aria-label={m.sched_form_repeat()} bind:value={form.pattern}>
            {#each RECURRENCE_MODES as mode (mode)}
              <option value={mode}>{modeLabels[mode]()}</option>
            {/each}
          </select>
        </div>
        {#if form.pattern === "monthday"}
          <span>{m.sched_form_day_prefix()}</span>
          <div class="fp-control fp-control--sm days">
            <input
              class="fp-input"
              aria-label={m.sched_form_days()}
              title={m.sched_form_days_hint()}
              placeholder="5, 20"
              autocomplete="off"
              bind:value={form.days}
            />
          </div>
        {:else if form.pattern === "interval"}
          <div class="fp-control fp-control--sm count">
            <input
              class="fp-input fp-input--num"
              type="number"
              min="1"
              max="999"
              aria-label={m.sched_form_every()}
              bind:value={form.every}
            />
          </div>
          <div class="fp-control fp-control--sm">
            <select class="fp-input" aria-label={m.sched_form_unit()} bind:value={form.unit}>
              {#each unitOptions as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
            </select>
          </div>
        {:else if form.pattern === "nth"}
          <div class="fp-control fp-control--sm">
            <select class="fp-input" aria-label={m.sched_form_nth()} bind:value={form.nth}>
              {#each nthOptions as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
            </select>
          </div>
        {/if}
      </div>

      {#if form.pattern === "weekdays" || form.pattern === "nth"}
        <div class="dots week" role="group" aria-label={m.sched_form_weekdays()}>
          {#each weekdayNumbers as w (w)}
            <button
              type="button"
              class="dot"
              aria-pressed={form.weekdays.includes(w)}
              aria-label={weekdayName(w)}
              title={weekdayName(w)}
              onclick={() => (form.weekdays = toggle(form.weekdays, w))}
            >
              {weekdayName(w).slice(0, 3)}
            </button>
          {/each}
        </div>
      {/if}

      <div class="preview" data-testid="sched-preview" aria-live="polite">
        {#if previewError}
          <span class="fp-hint fp-hint--error" role="alert">{previewError}</span>
        {:else if preview.length === 0}
          <span class="fp-hint">{m.sched_form_incomplete()}</span>
        {:else}
          <span>{m.sched_form_next_dates()}</span>
          <ul>
            {#each preview as p (p.nominal)}
              <li>
                {weekdayDate(p.date)}{#if p.adjusted}
                  <span class="fp-muted">({m.sched_form_preview_adjusted({ date: weekdayDate(p.nominal) })})</span>{/if}
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    </div>

    <div class="morebar">
      <button
        type="button"
        class="fp-btn fp-btn--quiet fp-btn--sm more"
        aria-expanded={moreOpen}
        aria-controls="sched-more"
        onclick={() => {
          moreOpen = !moreOpen;
          moreRemembered = moreOpen;
        }}
      >
        {m.sched_form_more()}
        {#if moreOpen}<ChevronDown size={14} aria-hidden="true" />{:else}<ChevronRight
            size={14}
            aria-hidden="true"
          />{/if}
      </button>
      {#if !moreOpen && summary}<span class="fp-hint" data-testid="sched-summary">{summary}</span>{/if}
    </div>

    {#if moreOpen}
      <div class="options" id="sched-more">
        {#if kind !== "transfer"}
          <TagPicker
            label={m.entry_tags()}
            bind:selected={tagIds}
            multiple
            placeholder={m.entry_tags_placeholder()}
            emptyText={m.entry_tags_empty()}
          />
        {/if}
        <PayeeField
          label={m.payee_field_label()}
          bind:value={payee}
          allowCreate
          placeholder={m.payee_field_placeholder()}
        />

        <div class="row">
          <div class="fp-field">
            <label class="fp-label" for="sched-start">{m.sched_form_start()}</label>
            <DateInput id="sched-start" bind:value={form.start} />
          </div>
          <Select label={m.sched_form_end()} options={endOptions} bind:value={form.end} id="sched-end" />
        </div>
        {#if form.end === "date"}
          <div class="fp-field">
            <label class="fp-label" for="sched-until">{m.sched_form_until()}</label>
            <DateInput id="sched-until" bind:value={form.until} clearable />
          </div>
        {:else if form.end === "count"}
          <label class="fp-field">
            <span class="fp-label">{m.sched_form_count()}</span>
            <span class="fp-control"
              ><input
                class="fp-input"
                type="number"
                min="1"
                max="999"
                bind:value={form.count}
                aria-label={m.sched_form_count()}
              /></span
            >
          </label>
        {/if}

        {#if form.pattern !== "interval"}
          <div class="months" role="group" aria-labelledby="sched-months-label">
            <span class="fp-label" id="sched-months-label">{m.sched_form_months()}</span>
            <button
              type="button"
              class="fp-btn fp-btn--quiet fp-btn--sm monthsbtn"
              aria-expanded={monthsOpen}
              aria-controls="sched-months"
              onclick={() => (monthsOpen = !monthsOpen)}
            >
              {monthsText} · {m.sched_form_months_pick()}
            </button>
            {#if monthsOpen}
              <div class="dots" id="sched-months">
                {#each monthNumbers as mo (mo)}
                  <button
                    type="button"
                    class="dot"
                    aria-pressed={form.months.includes(mo)}
                    aria-label={monthName(mo)}
                    title={monthName(mo)}
                    onclick={() => (form.months = toggle(form.months, mo))}
                  >
                    {monthName(mo).slice(0, 3)}
                  </button>
                {/each}
              </div>
            {/if}
          </div>
        {/if}

        <Select label={m.sched_form_adjust()} options={adjustOptions} bind:value={adjust} id="sched-adjust" />
      </div>
    {/if}
  {/if}
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}

  {#snippet footerNote()}
    {#if !scopeAsk && missing.length > 0}
      <span class="fp-hint" data-testid="sched-missing">{m.sched_form_missing({ fields: joinNames(missing) })}</span>
    {/if}
  {/snippet}
</Dialog>

<style>
  .flow {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-4);
  }
  .value {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  /* The small segmented control rides on the label row of the amount. */
  .kind {
    position: absolute;
    top: -6px;
    right: 0;
    z-index: 1;
    padding: 2px;
    gap: 2px;
    border-radius: var(--radius-md);
  }
  .kind button {
    min-height: 22px;
    padding: 2px 8px;
    font-size: 12px;
  }
  .sent {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    font-size: 14px;
  }
  .sent .days {
    width: 96px;
  }
  .sent .count {
    width: 72px;
  }
  .sent select.fp-input {
    cursor: pointer;
  }
  .preview {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    font-size: 12.5px;
    line-height: 18px;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .preview ul {
    display: contents;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .preview li + li::before {
    content: "·";
    margin-right: 4px;
  }
  .morebar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .more {
    margin-left: -12px;
  }
  .monthsbtn {
    align-self: flex-start;
    margin-left: -12px;
  }
  .options {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-4);
    align-items: end;
  }
  .months {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .dots.week {
    grid-template-columns: repeat(7, 1fr);
    margin-top: var(--space-2);
  }
  .dots {
    display: grid;
    grid-template-columns: repeat(6, 1fr);
    gap: var(--space-2);
    justify-items: center;
  }
  .dot {
    width: 44px;
    height: 44px;
    border-radius: 50%;
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink-muted);
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    text-transform: capitalize;
    cursor: pointer;
  }
  .dot[aria-pressed="true"] {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-accent);
  }
</style>
