<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import DateInput from "$lib/components/DateInput.svelte";
  import { tick, untrack } from "svelte";
  import ArrowRight from "@lucide/svelte/icons/arrow-right";
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import Minus from "@lucide/svelte/icons/minus";
  import Plus from "@lucide/svelte/icons/plus";
  import { EntryService, InstallmentService, RateService, RegisterService, TransactionService } from "$bindings";
  import { rootLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { convertByRate, resolveEntryImpliedRate, resolveEntrySubmitAmounts } from "$lib/currency";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { totalFor, type AmountMode } from "$lib/installments";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { loadLastAccounts, quickEntry, saveLastAccounts, type EntryKind } from "$lib/quickEntry.svelte";
  import { payeeFields, type PayeeSelection } from "$lib/payees";
  import { fetchTransferSplitAmounts, type EntryForm } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import InstallmentFields from "$lib/components/InstallmentFields.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import Select from "$lib/components/Select.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";

  type DateChoice = "today" | "yesterday" | "before" | "other";
  type AmountState = "fixed" | "estimated" | "unknown";

  let kind = $state<EntryKind>("expense");
  let amount = $state<number | null>(null);
  let mainAmount = $state<number | null>(null);
  let mainTouched = $state(false);
  let rateDate = $state("");
  let description = $state("");
  let fromId = $state(0);
  let toId = $state(0);
  let dateChoice = $state<DateChoice>("today");
  let otherDate = $state(isoDate(0));
  let time = $state("");
  let notes = $state("");
  let tagIds = $state<number[]>([]);
  let payee = $state.raw<PayeeSelection>(null);
  let moreOpen = $state(false);
  let installOn = $state(false);
  let installCount = $state(3);
  let installMode = $state<AmountMode>("total");
  /** A one-off forecast: something planned that has not happened yet. */
  let forecast = $state(false);
  let amountState = $state<AmountState>("fixed");
  let forecastDate = $state(isoDate(-7));
  /** Editing a one-off forecast: the switch shows, and turning it off posts the entry. */
  let editingForecast = $state(false);

  let amountError = $state("");
  let mainAmountError = $state("");
  let fromError = $state("");
  let toError = $state("");
  let formError = $state("");
  let askDiscard = $state(false);
  /** An edit touched a reconciled line: ask before saving it again with the confirmation. */
  let askReconciled = $state(false);
  let saving = $state(false);
  let editing = $state<{ transactionId: number } | null>(null);

  function isoDate(daysAgo: number): string {
    const d = new Date();
    d.setDate(d.getDate() - daysAgo);
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  /** Same day next month, or that month's last day when it is shorter. */
  function inAMonth(): string {
    const d = new Date();
    const day = d.getDate();
    d.setDate(1);
    d.setMonth(d.getMonth() + 1);
    d.setDate(Math.min(day, new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate()));
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  const date = $derived(
    forecast
      ? forecastDate
      : dateChoice === "today"
        ? isoDate(0)
        : dateChoice === "yesterday"
          ? isoDate(1)
          : dateChoice === "before"
            ? isoDate(2)
            : otherDate,
  );

  // Expense/income counterpart selectors only show when subaccounts exist beyond the root.
  const usable = $derived(accountState.list.filter((a) => !a.root && !a.placeholder && !a.closed && !a.hidden));
  const realOptions = $derived(
    usable
      .filter((a) => a.type === "asset" || a.type === "liability")
      .map((a) => ({ value: a.id, label: a.name, group: a.type === "asset" ? m.accounts_have() : m.accounts_owe() })),
  );
  const expenseOptions = $derived([
    { value: 0, label: rootLabel("expense") },
    ...usable.filter((a) => a.type === "expense").map((a) => ({ value: a.id, label: a.name })),
  ]);
  const incomeOptions = $derived([
    { value: 0, label: rootLabel("income") },
    ...usable.filter((a) => a.type === "income").map((a) => ({ value: a.id, label: a.name })),
  ]);

  const showFrom = $derived(kind === "income" ? incomeOptions.length > 1 : true);
  const showTo = $derived(kind === "expense" ? expenseOptions.length > 1 : true);
  const fromOptions = $derived(kind === "income" ? incomeOptions : realOptions);
  const toOptions = $derived(kind === "expense" ? expenseOptions : realOptions);
  const fromLabel = $derived(
    kind === "income" ? m.entry_from_income() : kind === "transfer" ? m.entry_from_transfer() : m.entry_from_expense(),
  );

  const taggable = $derived(kind !== "transfer");
  const fromAccount = $derived(accountState.list.find((a) => a.id === fromId));
  const toAccount = $derived(accountState.list.find((a) => a.id === toId));
  const fromCur = $derived(fromAccount?.currency ?? ledgerState.currency);
  const toCur = $derived(toAccount?.currency ?? ledgerState.currency);
  const isCrossTransfer = $derived(kind === "transfer" && !!fromAccount && !!toAccount && fromCur !== toCur);
  const isTwoForeignTransfer = $derived(
    isCrossTransfer && fromCur !== ledgerState.currency && toCur !== ledgerState.currency,
  );
  const isSameForeignTransfer = $derived(
    kind === "transfer" && !!fromAccount && !!toAccount && fromCur === toCur && fromCur !== ledgerState.currency,
  );
  const foreignAccount = $derived(
    kind === "expense" && fromAccount && fromAccount.currency !== ledgerState.currency
      ? fromAccount
      : kind === "income" && toAccount && toAccount.currency !== ledgerState.currency
        ? toAccount
        : isSameForeignTransfer
          ? fromAccount!
          : null,
  );
  const entryCurrency = $derived(isCrossTransfer ? fromCur : (foreignAccount?.currency ?? ledgerState.currency));
  const isForeign = $derived(!!foreignAccount);
  const hasDualAmount = $derived(isForeign || (isCrossTransfer && !isTwoForeignTransfer));
  const canInstall = $derived(!editing && !forecast && kind === "expense" && fromAccount?.subtype === "credit_card");
  const installing = $derived(canInstall && installOn);
  const amountKnown = $derived(!forecast || amountState !== "unknown");
  const impliedRate = $derived(
    resolveEntryImpliedRate(
      amount,
      mainAmount,
      fromCur,
      toCur,
      ledgerState.currency,
      entryCurrency,
      isForeign,
      isCrossTransfer,
      isTwoForeignTransfer,
    ),
  );
  const amountOptions = $derived([
    { value: "fixed", label: m.sched_form_state_fixed() },
    { value: "estimated", label: m.sched_form_state_estimated() },
    { value: "unknown", label: m.sched_form_state_unknown() },
  ]);
  const forecastDates = $derived([
    { label: m.entry_in_week(), value: isoDate(-7) },
    { label: m.entry_in_month(), value: inAMonth() },
  ]);
  const dirty = $derived(
    (!editing && amount !== null) ||
      description.trim() !== "" ||
      notes.trim() !== "" ||
      tagIds.length > 0 ||
      payee !== null,
  );

  function setKind(next: EntryKind) {
    kind = next;
    if (!editing) quickEntry.remember(next);
    const last = loadLastAccounts(next);
    const real = realOptions.map((o) => o.value as number);
    const context = editing ? 0 : (quickEntry.request.accountId ?? 0);
    const pick = (wanted: number | undefined, avoid = 0) =>
      wanted && real.includes(wanted) && wanted !== avoid ? wanted : (real.find((id) => id !== avoid) ?? 0);

    // The account of the register the user came from wins over the last-used ones.
    const ctx = context && real.includes(context) ? context : 0;
    if (next === "expense") {
      fromId = ctx || pick(last.from);
      toId = 0;
    } else if (next === "income") {
      fromId = 0;
      toId = ctx || pick(last.to);
    } else {
      fromId = ctx || pick(last.from);
      toId = pick(last.to, fromId);
    }
    fromError = toError = formError = "";
  }

  let wasOpen = false;

  function loadEdit(form: EntryForm) {
    amount = form.amountState === "unknown" ? null : form.amount;
    mainAmount = form.mainAmount ?? (form.amountState === "unknown" ? null : form.amount);
    mainTouched = form.mainAmount !== undefined;
    rateDate = "";
    if (form.kind === "transfer" && editing) {
      const fCur = accountState.list.find((a) => a.id === form.fromId)?.currency ?? ledgerState.currency;
      const tCur = accountState.list.find((a) => a.id === form.toId)?.currency ?? ledgerState.currency;
      if (fCur !== tCur) {
        const txId = editing.transactionId;
        fetchTransferSplitAmounts(TransactionService.Get, txId, form.fromId, form.toId)
          .then((res) => {
            if (!res || editing?.transactionId !== txId) return;
            amount = res.outAmount;
            mainAmount = res.inAmount;
            mainTouched = true;
          })
          .catch(logFailure);
      }
    }
    if (form.amountState) {
      forecast = true;
      amountState = form.amountState;
      forecastDate = form.date;
    }
    description = form.description;
    notes = form.notes;
    time = form.time;
    fromId = form.fromId;
    toId = form.toId;
    const choice = ([0, 1, 2] as const).find((d) => isoDate(d) === form.date);
    dateChoice = choice === 0 ? "today" : choice === 1 ? "yesterday" : choice === 2 ? "before" : "other";
    otherDate = form.date;
    tagIds = [...form.tagIds];
    payee = form.payee;
    moreOpen = !!form.notes || !!form.time || !!form.payee;
  }

  // Reset on open; while open, shortcuts switch kind without resetting fields.
  $effect(() => {
    const isOpen = quickEntry.open;
    const request = quickEntry.request;
    untrack(() => {
      if (isOpen && !wasOpen) {
        editing = request.edit ? { transactionId: request.edit.transactionId } : null;
        editingForecast = !!request.edit?.form.amountState;
        const start = () => {
          setKind(request.kind ?? "expense");
          if (request.fromId) fromId = request.fromId;
          if (request.toId) toId = request.toId;
          if (request.edit) loadEdit(request.edit.form);
          else if (request.forecast) forecast = true;
        };
        accountState.refresh().then(start, start);
        amount = null;
        mainAmount = null;
        mainTouched = false;
        rateDate = "";
        description = "";
        notes = "";
        time = "";
        tagIds = [];
        payee = null;
        moreOpen = false;
        installOn = false;
        installCount = 3;
        installMode = "total";
        forecast = false;
        amountState = "fixed";
        forecastDate = isoDate(-7);
        tagState.refresh().catch(logFailure);
        dateChoice = "today";
        otherDate = isoDate(0);
        amountError = mainAmountError = formError = "";
        askDiscard = false;
        askReconciled = false;
        start();
      } else if (isOpen && !editing && request.kind && request.kind !== kind) {
        setKind(request.kind);
      }
      wasOpen = isOpen;
    });
  });

  $effect(() => {
    if (!quickEntry.open || !hasDualAmount || !amountKnown || !amount || mainTouched) return;
    const cur = isCrossTransfer ? (fromCur === ledgerState.currency ? toCur : fromCur) : entryCurrency;
    const qty = amount;
    const d = date;
    const invert = isCrossTransfer && fromCur === ledgerState.currency;
    let live = true;
    RateService.Latest(cur, d)
      .then((r) => {
        if (!live || mainTouched) return;
        if (r.found) {
          mainAmount = invert ? convertByRate(qty, r.den, r.num) : convertByRate(qty, r.num, r.den);
          rateDate = r.date;
        } else {
          rateDate = "";
        }
      })
      .catch(logFailure);
    return () => {
      live = false;
    };
  });

  $effect(() => {
    if (!hasDualAmount) {
      mainTouched = false;
      mainAmountError = "";
      rateDate = "";
    }
  });

  function beforeCancel(): boolean {
    if (askDiscard) {
      askDiscard = false; // Esc again means "keep editing"
      return false;
    }
    if (dirty) {
      askDiscard = true;
      return false;
    }
    return true;
  }

  function cancel() {
    if (beforeCancel()) quickEntry.open = false;
  }

  /** "Continuar editando": the prompt disappears, so put the focus back on the amount. */
  async function keepEditing() {
    askDiscard = false;
    await tick();
    document.querySelector<HTMLInputElement>("[data-quick-entry] [data-autofocus]")?.focus();
  }

  function discard() {
    askDiscard = false;
    quickEntry.open = false;
  }

  async function save(andNew: boolean, confirmReconciled = false) {
    if (saving) return;
    askReconciled = false;
    amountError = mainAmountError = fromError = toError = formError = "";
    const value = amountKnown ? (amount ?? 0) : 0;
    if (amountKnown && value <= 0) {
      amountError = m.error_amount_not_positive();
      return;
    }
    if (isTwoForeignTransfer) {
      formError = m.entry_transfer_two_foreign_unsupported();
      return;
    }
    if (hasDualAmount && amountKnown && !(mainAmount && mainAmount > 0)) {
      mainAmountError = m.error_amount_not_positive();
      return;
    }
    if (kind !== "income" && !fromId) {
      fromError = m.entry_pick_account();
      return;
    }
    if (kind !== "expense" && !toId) {
      toError = m.entry_pick_account();
      return;
    }
    if (installing && !description.trim()) {
      formError = m.inst_needs_description();
      return;
    }
    saving = true;
    try {
      const {
        amount: submitAmount,
        fromQuantity,
        toQuantity,
      } = resolveEntrySubmitAmounts({
        kind,
        amountKnown,
        value,
        mainAmount,
        fromCur,
        toCur,
        mainCur: ledgerState.currency,
        isForeign,
        isCrossTransfer,
        isSameForeignTransfer,
      });
      // An edit always sends the tags (omitting them would keep the old ones; an empty list clears them). Transfers take none.
      const input = {
        kind,
        amount: submitAmount,
        fromQuantity,
        toQuantity,
        fromId,
        toId,
        date,
        time,
        description,
        notes,
        tagIds: taggable ? tagIds : null,
        ...payeeFields(payee, !!editing),
        confirmReconciled,
        ...(forecast ? { forecast: true, amountState } : {}),
      };
      if (editing) await RegisterService.Update(editing.transactionId, input);
      else if (installing) {
        await InstallmentService.Create({
          cardId: fromId,
          purchaseDate: date,
          count: installCount,
          total: totalFor(installMode, value, installCount),
          description: description.trim(),
          tagIds,
          expenseId: toId,
          ...payeeFields(payee, false),
        });
      } else await EntryService.Create(input);
      if (!editing)
        saveLastAccounts(kind, {
          from: kind === "income" ? undefined : fromId,
          to: kind === "expense" ? undefined : toId,
        });
      const from = accountState.list.find((a) => a.id === fromId)?.name ?? rootLabel("income");
      const to = accountState.list.find((a) => a.id === toId)?.name ?? rootLabel("expense");
      toasts.push({
        title: installing
          ? m.toast_inst_created({
              count: String(installCount),
              total: formatBRL(totalFor(installMode, value, installCount)),
            })
          : editing
            ? m.toast_entry_updated()
            : forecast
              ? amountKnown
                ? m.toast_entry_forecast({ amount: formatBRL(value, { currency: entryCurrency }) })
                : m.toast_entry_forecast_unknown()
              : kind === "expense"
                ? m.toast_entry_expense({ amount: formatBRL(value, { currency: entryCurrency }) })
                : kind === "income"
                  ? m.toast_entry_income({ amount: formatBRL(value, { currency: entryCurrency }) })
                  : isCrossTransfer
                    ? m.toast_entry_transfer_cross({
                        out: formatBRL(value, { currency: fromCur }),
                        in: formatBRL(mainAmount ?? 0, { currency: toCur }),
                      })
                    : m.toast_entry_transfer({ amount: formatBRL(value, { currency: entryCurrency }) }),
        detail: m.toast_entry_detail({ from, to }),
        tone: "success",
      });
      accountState.refresh().catch(logFailure);
      if (andNew && !editing) {
        amount = null;
        mainAmount = null;
        mainTouched = false;
        rateDate = "";
        description = "";
        notes = "";
        time = "";
        tagIds = [];
        payee = null;
        await tick();
        document.querySelector<HTMLInputElement>("[data-quick-entry] [data-autofocus]")?.focus();
      } else {
        quickEntry.open = false;
      }
    } catch (error) {
      const code = payloadOf(error)?.code ?? "";
      const message = errorMessage(error);
      if (code === "reconciled_split") askReconciled = true;
      else if (code === "amount_not_positive" || code === "amount_out_of_range") amountError = message;
      else formError = message;
    } finally {
      saving = false;
    }
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      event.stopPropagation();
      save(true);
    }
  }

  function goToAccounts() {
    quickEntry.open = false;
    router.go("/contas");
  }

  const kindButtons: { id: EntryKind; key: string; label: () => string }[] = [
    { id: "expense", key: "G", label: () => m.entry_expense() },
    { id: "income", key: "R", label: () => m.entry_income() },
    { id: "transfer", key: "T", label: () => m.entry_transfer() },
  ];

  const quickDates: { id: DateChoice; label: () => string; days: number }[] = [
    { id: "today", label: () => m.entry_today(), days: 0 },
    { id: "yesterday", label: () => m.entry_yesterday(), days: 1 },
    { id: "before", label: () => m.entry_before_yesterday(), days: 2 },
  ];
</script>

<Dialog
  bind:open={quickEntry.open}
  wide
  title={editing ? m.entry_edit_title() : m.entry_title()}
  hideActions
  {beforeCancel}
>
  <!-- Ctrl+Enter bubbles up from any field of the form: saves and starts a new entry. -->
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <form
    class="fp-stack"
    data-quick-entry
    onsubmit={(event) => {
      event.preventDefault();
      save(false);
    }}
    {onkeydown}
  >
    {#if realOptions.length === 0}
      <p class="fp-muted">{m.entry_no_accounts()}</p>
      <div class="fp-dialog-actions">
        <Button variant="quiet" onclick={cancel}>{m.action_cancel()}</Button>
        <Button variant="primary" onclick={goToAccounts}>{m.entry_go_accounts()}</Button>
      </div>
    {:else}
      {#if !editing}
        <div class="fp-segment" role="group" aria-label={m.entry_type_label()}>
          {#each kindButtons as k (k.id)}
            <button type="button" aria-pressed={kind === k.id} onclick={() => setKind(k.id)}>
              {#if k.id === "expense"}<Minus class="fp-ico" aria-hidden="true" />
              {:else if k.id === "income"}<Plus class="fp-ico" aria-hidden="true" />
              {:else}<ArrowLeftRight class="fp-ico" aria-hidden="true" />{/if}
              {k.label()}<kbd class="fp-kbd">{k.key}</kbd>
            </button>
          {/each}
        </div>
      {/if}

      {#if !editing || editingForecast}
        <Switch label={m.entry_forecast()} description={m.entry_forecast_desc()} bind:checked={forecast} />
      {/if}

      {#if forecast}
        <div class="fp-field">
          <span class="fp-label" id="entry-amount-state">{m.sched_form_amount_state()}</span>
          <Segment size="sm" labelledby="entry-amount-state" options={amountOptions} bind:value={amountState} />
          {#if !amountKnown}<span class="fp-hint">{m.entry_amount_unknown_hint()}</span>{/if}
        </div>
      {/if}

      {#if amountKnown}
        <MoneyInput
          size="lg"
          label={isCrossTransfer
            ? m.entry_transfer_out({ currency: fromCur })
            : forecast && amountState === "estimated"
              ? m.entry_amount_estimated()
              : m.entry_amount()}
          currency={entryCurrency}
          bind:value={amount}
          error={amountError}
          autofocus
        />
        {#if hasDualAmount}
          <div
            oninput={() => {
              mainTouched = true;
              mainAmountError = "";
              rateDate = "";
            }}
          >
            <MoneyInput
              label={isCrossTransfer
                ? m.entry_transfer_in({ currency: toCur })
                : m.entry_main_amount_label({ currency: ledgerState.currency })}
              currency={isCrossTransfer ? toCur : ledgerState.currency}
              bind:value={mainAmount}
              error={mainAmountError}
            />
          </div>
          {#if impliedRate}
            <p class="fp-hint">
              {#if isCrossTransfer && amount && mainAmount}
                {m.entry_transfer_summary({
                  out: formatBRL(amount, { currency: fromCur }),
                  in: formatBRL(mainAmount, { currency: toCur }),
                })} ·
              {/if}
              {rateDate ? m.entry_implied_rate_dated({ rate: impliedRate, date: formatDate(rateDate) }) : impliedRate}
            </p>
          {/if}
        {/if}
        {#if isTwoForeignTransfer}
          <p class="fp-hint fp-hint--error">{m.entry_transfer_two_foreign_unsupported()}</p>
        {/if}
      {/if}

      <TextField label={m.entry_description()} bind:value={description} autocomplete="off" />

      <div class={["flow", showFrom && showTo && "both"]}>
        {#if showFrom}
          <Select label={fromLabel} options={fromOptions} bind:value={fromId} error={fromError} />
        {/if}
        {#if showFrom && showTo}<ArrowRight class="fp-ico arrow" aria-hidden="true" />{/if}
        {#if showTo}
          <Select label={m.entry_to()} options={toOptions} bind:value={toId} error={toError} />
        {/if}
      </div>

      {#if canInstall}
        <InstallmentFields
          cardId={fromId}
          {date}
          {amount}
          bind:on={installOn}
          bind:count={installCount}
          bind:mode={installMode}
        />
      {/if}

      {#if taggable}
        <TagPicker
          label={m.entry_tags()}
          bind:selected={tagIds}
          multiple
          placeholder={m.entry_tags_placeholder()}
          emptyText={m.entry_tags_empty()}
          allowCreate
        />
      {/if}

      {#if forecast}
        <div class="fp-field">
          <span class="fp-label" id="entry-forecast-date">{m.entry_forecast_date()}</span>
          <div class="fp-row" role="group" aria-labelledby="entry-forecast-date">
            {#each forecastDates as q (q.label)}
              <button
                type="button"
                class="fp-quick"
                aria-pressed={forecastDate === q.value}
                onclick={() => (forecastDate = q.value)}
              >
                {q.label} · {formatDate(q.value).slice(0, 5)}
              </button>
            {/each}
            <span class="other"
              ><DateInput ariaLabel={m.entry_forecast_date()} bind:value={forecastDate} size="sm" /></span
            >
          </div>
        </div>
      {:else}
        <div class="fp-field">
          <span class="fp-label" id="entry-when">{m.entry_when()}</span>
          <div class="fp-row" role="group" aria-labelledby="entry-when">
            {#each quickDates as q (q.id)}
              <button
                type="button"
                class="fp-quick"
                aria-pressed={dateChoice === q.id}
                onclick={() => (dateChoice = q.id)}
              >
                {q.label()} · {formatDate(isoDate(q.days)).slice(0, 5)}
              </button>
            {/each}
            <button
              type="button"
              class="fp-quick"
              aria-pressed={dateChoice === "other"}
              onclick={() => (dateChoice = "other")}
            >
              {m.entry_other_date()}
            </button>
            {#if dateChoice === "other"}
              <span class="other"
                ><DateInput ariaLabel={m.entry_other_date_label()} bind:value={otherDate} size="sm" /></span
              >
            {/if}
          </div>
        </div>
      {/if}

      <details class="more" bind:open={moreOpen}>
        <summary class="text-label">{m.entry_more()}</summary>
        <div class="payee">
          <PayeeField
            label={m.payee_field_label()}
            bind:value={payee}
            allowCreate
            placeholder={m.payee_field_placeholder()}
          />
        </div>
        <div class="more-body">
          <div class="fp-field time">
            <label class="fp-label" for="entry-time">{m.entry_time()}</label>
            <div class="fp-control"><input id="entry-time" class="fp-input" type="time" bind:value={time} /></div>
          </div>
          <TextField label={m.entry_notes()} bind:value={notes} autocomplete="off" />
        </div>
      </details>

      {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}

      {#if askReconciled}
        <div class="fp-dialog-actions discard" role="alert" data-testid="reconciled-prompt">
          <span class="ask">
            <strong class="text-label">{m.entry_reconciled_title()}</strong>
            <span class="fp-hint">{m.entry_reconciled_text()}</span>
          </span>
          <span class="buttons">
            <Button variant="quiet" onclick={() => (askReconciled = false)}>{m.entry_reconciled_cancel()}</Button>
            <Button variant="danger" onclick={() => save(false, true)}>{m.entry_reconciled_confirm()}</Button>
          </span>
        </div>
      {:else if askDiscard}
        <div class="fp-dialog-actions discard" role="alert">
          <strong class="text-label">{m.entry_discard_title()}</strong>
          <span class="buttons">
            <Button variant="quiet" onclick={keepEditing}>{m.entry_keep()}</Button>
            <Button variant="danger" onclick={discard}>{m.entry_discard()}</Button>
          </span>
        </div>
      {:else}
        <div class="fp-dialog-actions footer">
          <span class="fp-hint note">{editing ? "" : forecast ? m.entry_forecast_hint() : m.entry_hint()}</span>
          <Button variant="quiet" onclick={cancel}>{m.action_cancel()}</Button>
          <Button type="submit" variant="primary" size="lg" shortcut="Enter" disabled={saving}
            >{forecast ? m.entry_save_forecast() : m.entry_save()}</Button
          >
        </div>
      {/if}
    {/if}
  </form>
</Dialog>

<style>
  .flow {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2);
    align-items: end;
  }
  .flow.both {
    grid-template-columns: minmax(0, 1fr) 20px minmax(0, 1fr);
  }
  .flow :global(.arrow) {
    margin-bottom: 10px;
    color: var(--ink-muted);
  }
  .other {
    width: 160px;
  }
  .more summary {
    cursor: pointer;
    color: var(--ink-muted);
  }
  .payee {
    margin-top: var(--space-3);
  }
  .more-body {
    display: grid;
    grid-template-columns: 150px minmax(0, 1fr);
    gap: var(--space-3);
    margin-top: var(--space-3);
  }
  .footer {
    flex-wrap: nowrap;
  }
  .note {
    margin-right: auto;
  }
  .discard {
    justify-content: space-between;
    align-items: center;
  }
  .buttons {
    display: flex;
    gap: var(--space-2);
  }
  .ask {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
</style>
