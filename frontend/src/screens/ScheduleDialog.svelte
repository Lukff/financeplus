<script lang="ts">
  import { untrack } from "svelte";
  import { AccountService, ScheduleService } from "$bindings";
  import type { DateView, ScheduleSuggestionView, ScheduleView } from "$bindings";
  import { pathLabel, rootLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { payeeFields, selectionFromDetail, type PayeeSelection } from "$lib/payees";
  import type { Rule } from "$lib/recurrence";
  import { emptyForm, formFromRule, monthName, ruleFromForm, weekdayName, type AmountState, type Adjust, type Pattern, type RuleForm } from "$lib/schedule";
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
    /** The schedule being edited; null creates a new one. */
    schedule: ScheduleView | null;
    /** A suggestion to start from: the form comes filled in and saving links the past occurrences. */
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

  function isoToday(): string {
    const override = (globalThis as { __mockToday?: string }).__mockToday;
    if (override) return override;
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  const usable = $derived(accountState.list.filter((a) => !a.root && !a.placeholder && !a.closed && !a.hidden));
  const real = $derived(usable.filter((a) => a.type === "asset" || a.type === "liability").map((a) => ({ value: a.id, label: a.name })));
  const expenseTargets = $derived([{ value: 0, label: rootLabel("expense") }, ...usable.filter((a) => a.type === "expense").map((a) => ({ value: a.id, label: a.name }))]);
  const incomeSources = $derived([{ value: 0, label: rootLabel("income") }, ...usable.filter((a) => a.type === "income").map((a) => ({ value: a.id, label: a.name }))]);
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
    accountState.refresh().catch(() => {});
    tagState.refresh().catch(() => {});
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
      if (kind !== "expense" && !known(toId)) toId = kind === "income" ? first : (real.find((o) => o.value !== fromId)?.value ?? 0);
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

  // The next dates follow the rule and the adjustment, a moment after the last change.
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
      ScheduleService.Preview(r as never, a, 6).then(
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
      name, description: "", kind, fromId, toId, amountState, amount: amountState === "unknown" ? 0 : (amount ?? 0),
      tagIds: kind === "transfer" ? [] : tagIds, rule: rule as never, adjust, ...payeeFields(payee, false),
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
    return out;
  });
  const canSave = $derived(!!name.trim() && !!rule && (amountState === "unknown" || !!amount) && !!(kind === "income" || fromId) && !!(kind === "expense" || toId));

  const patterns: { id: Pattern; label: () => string }[] = [
    { id: "monthday", label: () => m.sched_form_pattern_monthday() },
    { id: "lastday", label: () => m.sched_form_pattern_lastday() },
    { id: "interval", label: () => m.sched_form_pattern_interval() },
    { id: "weekdays", label: () => m.sched_form_pattern_weekdays() },
    { id: "nth", label: () => m.sched_form_pattern_nth() },
  ];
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
  confirmLabel={scopeAsk ? m.sched_form_save() : m.sched_form_save()}
  confirmDisabled={!canSave}
  onconfirm={confirm}
>
  {#if scopeAsk}
    <div class="fp-field" data-testid="sched-scope">
      <span class="fp-label" id="scope-label">{m.sched_form_scope_title()}</span>
      <div class="fp-segment" role="group" aria-labelledby="scope-label">
        <button type="button" aria-pressed={scopeChoice === "next"} onclick={() => (scopeChoice = "next")}>{m.sched_form_scope_next()}</button>
        <button type="button" aria-pressed={scopeChoice === "all"} onclick={() => (scopeChoice = "all")}>{m.sched_form_scope_all()}</button>
      </div>
    </div>
  {:else}
    <div class="fp-segment" role="group" aria-label={m.sched_form_kind()}>
      <button type="button" aria-pressed={kind === "expense"} onclick={() => pickKind("expense")}>{m.entry_expense()}</button>
      <button type="button" aria-pressed={kind === "income"} onclick={() => pickKind("income")}>{m.entry_income()}</button>
      <button type="button" aria-pressed={kind === "transfer"} onclick={() => pickKind("transfer")}>{m.entry_transfer()}</button>
    </div>

    <TextField label={m.sched_form_name()} hint={m.sched_form_name_hint()} bind:value={name} autocomplete="off" data-autofocus />

    <div class="flow">
      <Select label={kind === "income" ? m.entry_from_income() : m.entry_from_expense()} options={fromOptions} bind:value={fromId} id="sched-from" />
      <Select label={m.entry_to()} options={toOptions} bind:value={toId} id="sched-to" />
    </div>

    <div class="fp-field">
      <span class="fp-label" id="state-label">{m.sched_form_amount_state()}</span>
      <div class="fp-segment" role="group" aria-labelledby="state-label">
        <button type="button" aria-pressed={amountState === "fixed"} onclick={() => (amountState = "fixed")}>{m.sched_form_state_fixed()}</button>
        <button type="button" aria-pressed={amountState === "estimated"} onclick={() => (amountState = "estimated")}>{m.sched_form_state_estimated()}</button>
        <button type="button" aria-pressed={amountState === "unknown"} onclick={() => (amountState = "unknown")}>{m.sched_form_state_unknown()}</button>
      </div>
    </div>
    {#if amountState !== "unknown"}
      <MoneyInput size="lg" label={m.sched_form_amount()} bind:value={amount} />
    {/if}

    {#if kind !== "transfer"}
      <TagPicker label={m.entry_tags()} bind:selected={tagIds} multiple placeholder={m.entry_tags_placeholder()} emptyText={m.entry_tags_empty()} />
    {/if}
    <PayeeField label={m.payee_field_label()} bind:value={payee} allowCreate placeholder={m.payee_field_placeholder()} />

    <fieldset class="repeat">
      <legend class="text-title-3">{m.sched_form_repeat()}</legend>
      <div class="fp-segment wrap" role="group" aria-label={m.sched_form_repeat()}>
        {#each patterns as p (p.id)}
          <button type="button" aria-pressed={form.pattern === p.id} onclick={() => (form.pattern = p.id)}>{p.label()}</button>
        {/each}
      </div>

      {#if form.pattern === "monthday"}
        <TextField label={m.sched_form_days()} hint={m.sched_form_days_hint()} bind:value={form.days} autocomplete="off" />
      {:else if form.pattern === "interval"}
        <div class="row">
          <label class="fp-field">
            <span class="fp-label">{m.sched_form_every()}</span>
            <span class="fp-control"><input class="fp-input" type="number" min="1" max="999" bind:value={form.every} aria-label={m.sched_form_every()} /></span>
          </label>
          <Select label={" "} options={unitOptions} bind:value={form.unit} id="sched-unit" />
        </div>
      {:else if form.pattern === "weekdays" || form.pattern === "nth"}
        {#if form.pattern === "nth"}
          <Select label={m.sched_form_nth()} options={nthOptions} bind:value={form.nth} id="sched-nth" />
        {/if}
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

      {#if form.pattern !== "interval"}
        <div class="months" role="group" aria-labelledby="sched-months-label">
          <span class="fp-label" id="sched-months-label">{m.sched_form_months()}</span>
          <div class="dots">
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
        </div>
      {/if}

      <div class="row">
        <div class="fp-field">
          <label class="fp-label" for="sched-start">{m.sched_form_start()}</label>
          <div class="fp-control"><input id="sched-start" class="fp-input" type="date" bind:value={form.start} /></div>
        </div>
        <div class="fp-field">
          <span class="fp-label" id="end-label">{m.sched_form_end()}</span>
          <div class="fp-segment wrap" role="group" aria-labelledby="end-label">
            <button type="button" aria-pressed={form.end === "never"} onclick={() => (form.end = "never")}>{m.sched_form_end_never()}</button>
            <button type="button" aria-pressed={form.end === "date"} onclick={() => (form.end = "date")}>{m.sched_form_end_date()}</button>
            <button type="button" aria-pressed={form.end === "count"} onclick={() => (form.end = "count")}>{m.sched_form_end_count()}</button>
          </div>
        </div>
      </div>
      {#if form.end === "date"}
        <div class="fp-field">
          <label class="fp-label" for="sched-until">{m.sched_form_until()}</label>
          <div class="fp-control"><input id="sched-until" class="fp-input" type="date" bind:value={form.until} /></div>
        </div>
      {:else if form.end === "count"}
        <label class="fp-field">
          <span class="fp-label">{m.sched_form_count()}</span>
          <span class="fp-control"><input class="fp-input" type="number" min="1" max="999" bind:value={form.count} aria-label={m.sched_form_count()} /></span>
        </label>
      {/if}
    </fieldset>

    <Select label={m.sched_form_adjust()} options={adjustOptions} bind:value={adjust} id="sched-adjust" />

    {#if missing.length > 0}
      <p class="fp-hint" data-testid="sched-missing">{m.sched_form_missing({ fields: missing.join(", ") })}</p>
    {/if}

    <section aria-label={m.sched_form_preview()} data-testid="sched-preview">
      <h3 class="text-title-3">{m.sched_form_preview()}</h3>
      {#if previewError}
        <p class="fp-hint fp-hint--error" role="alert">{previewError}</p>
      {:else if preview.length === 0}
        <p class="fp-hint">{m.sched_form_incomplete()}</p>
      {:else}
        <ul class="dates">
          {#each preview as p (p.nominal)}
            <li>
              <span class="fp-tnum">{formatDate(p.date)}</span>
              {#if p.adjusted}<span class="fp-muted">{m.sched_form_preview_adjusted({ date: formatDate(p.nominal) })}</span>{/if}
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<style>
  .flow {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-4);
  }
  .repeat {
    border: 1px solid var(--line);
    border-radius: var(--radius-md);
    padding: var(--space-3) var(--space-4);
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
  /* Options that do not fit one row go to the next, whole: their text is never cut or squeezed. */
  .wrap {
    flex-wrap: wrap;
  }
  .wrap :global(button) {
    flex: 1 1 auto;
    white-space: nowrap;
  }
  .dates {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  h3 {
    margin: 0 0 var(--space-2);
  }
</style>
