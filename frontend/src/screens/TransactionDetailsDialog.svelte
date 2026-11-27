<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import DateInput from "$lib/components/DateInput.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import { tick, untrack } from "svelte";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { InstallmentService, TransactionService } from "$bindings";
  import type { PlanView } from "$bindings";
  import { installmentLabel } from "$lib/installments";
  import ScheduleBadge from "$lib/components/ScheduleBadge.svelte";
  import { planDialog } from "$lib/planDialog.svelte";
  import type { TransactionDetail } from "$bindings";
  import { pathLabel, rootLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { payeeFields, selectionFromDetail, type PayeeSelection } from "$lib/payees";
  import {
    amountToClose,
    blankDraft,
    buildInput,
    draftsForDivide,
    draftsFromDetail,
    isSplittableExpense,
    isTaggableType,
    remaining,
    sameDrafts,
    saveBlock,
    type HeaderDraft,
    type SplitDraft,
  } from "$lib/splits";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import { txDetails } from "$lib/txDetails.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { forecastEntryForm } from "$lib/register";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";

  let detail = $state.raw<TransactionDetail | null>(null);
  let plan = $state.raw<PlanView | null>(null);
  let loadError = $state("");
  let mode = $state<"view" | "edit">("view");
  let divide = $state(false);

  let header = $state<HeaderDraft>({ date: "", time: "", description: "", notes: "" });
  let payee = $state.raw<PayeeSelection>(null);
  let drafts = $state<SplitDraft[]>([]);
  let baseline = { header: "", payee: "", drafts: [] as SplitDraft[] };

  let formError = $state("");
  let saving = $state(false);
  let askDiscard = $state(false);
  let discardTo = $state<"view" | "close">("close");
  let askReconciled = $state(false);
  let root = $state<HTMLElement>();

  const accountOf = (id: number) => accountState.list.find((a) => a.id === id);
  const accountCur = (id: number) => accountOf(id)?.currency ?? ledgerState.currency;
  const isForeign = (id: number) => accountCur(id) !== ledgerState.currency;
  const taggable = (id: number) => isTaggableType(accountOf(id)?.type);
  const nameOf = (id: number, fallback: string) => (accountOf(id) ? pathLabel(accountState.list, id) : fallback);

  // Accounts a part can use: the ones that receive splits, plus those the transaction already uses.
  const accountOptions = $derived.by(() => {
    const used = new Set(drafts.map((d) => d.accountId));
    const usable = accountState.list.filter((a) => used.has(a.id) || (!a.placeholder && !a.closed && !a.hidden));
    return [
      { value: 0, label: m.entry_pick_account() },
      ...usable.map((a) => ({ value: a.id, label: pathLabel(accountState.list, a.id), group: rootLabel(a.type) })),
    ];
  });

  const left = $derived(remaining(drafts));
  const block = $derived(saveBlock(drafts, isForeign));
  const blockText = $derived(
    block === "too_few"
      ? m.txd_too_few()
      : block === "no_account"
        ? m.txd_need_account()
        : block === "no_amount"
          ? m.txd_need_amount()
          : "",
  );
  const total = $derived(drafts.reduce((sum, d) => sum + (d.side === "debit" ? (d.amount ?? 0) : 0), 0));
  const viewDebits = $derived((detail?.splits ?? []).reduce((sum, s) => sum + Math.max(s.amount ?? 0, 0), 0));
  const viewCredits = $derived((detail?.splits ?? []).reduce((sum, s) => sum + Math.max(-(s.amount ?? 0), 0), 0));

  const dirty = $derived(
    mode === "edit" &&
      (JSON.stringify(header) !== baseline.header ||
        JSON.stringify(payeeFields(payee, true)) !== baseline.payee ||
        !sameDrafts(drafts, baseline.drafts)),
  );

  const canEdit = $derived(detail?.status === "posted");
  /** A one-off forecast (no schedule, no installment plan) is edited in the entry form, as a forecast. */
  const oneOffForm = $derived(
    detail && detail.status === "forecast" && !detail.scheduleId && !plan
      ? forecastEntryForm(detail, (id) => !!accountState.list.find((a) => a.id === id)?.root)
      : null,
  );

  function editOneOff() {
    if (!detail || !oneOffForm) return;
    const request = { edit: { transactionId: detail.id, form: oneOffForm } };
    txDetails.open = false;
    quickEntry.show(request);
  }
  const canDivide = $derived(!!detail && isSplittableExpense(detail));

  function beginEdit(withDivide: boolean) {
    if (!detail) return;
    header = { date: detail.date, time: detail.time, description: detail.description, notes: detail.notes };
    drafts = withDivide && isSplittableExpense(detail) ? draftsForDivide(detail) : draftsFromDetail(detail);
    payee = selectionFromDetail(detail);
    baseline = {
      header: JSON.stringify(header),
      payee: JSON.stringify(payeeFields(payee, true)),
      drafts: draftsFromDetail(detail),
    };
    divide = withDivide && isSplittableExpense(detail);
    formError = "";
    mode = "edit";
    tick().then(() => root?.querySelector<HTMLElement>("[data-first-amount] input")?.focus());
  }

  async function load(id: number, edit: boolean, wantDivide: boolean) {
    detail = null;
    loadError = "";
    mode = "view";
    divide = false;
    askDiscard = askReconciled = false;
    try {
      await Promise.all([accountState.refresh(), tagState.refresh().catch(logFailure)]);
      const loaded = await TransactionService.Get(id);
      plan = null;
      try {
        const ref = await InstallmentService.PlanOf(id);
        if (ref.planId) plan = await InstallmentService.Plan(ref.planId);
      } catch {
        plan = null; // the plan section is an extra: the details open without it
      }
      detail = loaded; // after the plan, so a forecast is never taken for a one-off while it loads
      if ((edit || wantDivide) && loaded.status === "posted") beginEdit(wantDivide);
    } catch (error) {
      loadError = errorMessage(error);
    }
  }

  let wasOpen = false;

  $effect(() => {
    const isOpen = txDetails.open;
    const request = txDetails.request;
    untrack(() => {
      if (isOpen && !wasOpen) load(request.transactionId, !!request.edit, !!request.divide);
      wasOpen = isOpen;
    });
  });

  function beforeCancel(): boolean {
    if (dirty) {
      discardTo = "close";
      askDiscard = true;
      return false;
    }
    return true;
  }

  function cancelEdit() {
    if (dirty) {
      discardTo = "view";
      askDiscard = true;
    } else mode = "view";
  }

  function addPart() {
    drafts.push(blankDraft(0, left.balanced ? "debit" : left.side));
  }

  function removePart(key: number) {
    drafts = drafts.filter((d) => d.key !== key);
  }

  function fillRest(d: SplitDraft) {
    const fill = amountToClose(drafts, d.key);
    if (!fill) return;
    d.amount = fill.amount;
    d.side = fill.side;
  }

  async function save(confirmReconciled = false) {
    if (!detail || saving || block) return;
    saving = true;
    formError = "";
    try {
      await TransactionService.Update(
        detail.id,
        buildInput(header, drafts, taggable, confirmReconciled, payee, isForeign),
      );
    } catch (error) {
      if (payloadOf(error)?.code === "reconciled_split" && !confirmReconciled) askReconciled = true;
      else formError = errorMessage(error);
      saving = false;
      return;
    }
    saving = false;
    toasts.push({ title: m.txd_saved(), tone: "success" });
    accountState.refresh().catch(logFailure);
    txDetails.open = false;
  }

  const title = $derived(
    mode === "edit"
      ? divide
        ? m.txd_divide_title()
        : m.txd_edit_title()
      : detail
        ? detail.description || m.txd_title_untitled()
        : m.txd_loading(),
  );
  const subtitle = $derived(
    detail && mode === "view"
      ? detail.time
        ? m.txd_when({ date: formatDate(detail.date), time: detail.time })
        : formatDate(detail.date)
      : undefined,
  );

  const sideLabel = (side: string) => (side === "credit" ? m.entry_from_expense() : m.entry_to());
</script>

<Dialog bind:open={txDetails.open} xwide {title} description={subtitle} hideActions {beforeCancel}>
  <div class="content" bind:this={root}>
    {#if loadError}
      <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
      <div class="fp-dialog-actions">
        <Button variant="quiet" onclick={() => (txDetails.open = false)}>{m.action_close()}</Button>
      </div>
    {:else if !detail}
      <p class="fp-muted">{m.txd_loading()}</p>
    {:else if mode === "view"}
      {#if detail.payeeId > 0}
        <p class="notes">
          <span class="fp-label">{m.txd_payee()}</span><br /><span data-testid="txd-payee">{detail.payeeName}</span>
        </p>
      {/if}
      {#if detail.scheduleId > 0}
        <p class="notes" data-testid="txd-schedule">
          <span class="fp-label">{m.sched_details_label()}</span><br /><ScheduleBadge
            scheduleId={detail.scheduleId}
            name={detail.scheduleName}
            onnavigate={() => (txDetails.open = false)}
          />
        </p>
      {/if}
      {#if detail.notes}
        <p class="notes"><span class="fp-label">{m.txd_notes()}</span><br />{detail.notes}</p>
      {/if}
      {#if !canEdit && !oneOffForm}
        <p class="fp-hint">{m.txd_forecast()}</p>
      {/if}
      {#if plan}
        <section aria-labelledby="txd-plan" data-testid="txd-plan">
          <h3 class="text-title-3 heading" id="txd-plan">{m.inst_details_title()}</h3>
          <ul class="plan-list">
            {#each plan.installments as it (it.transactionId)}
              <li>
                <button
                  type="button"
                  class={["plan-item", it.transactionId === detail.id && "current"]}
                  onclick={() => load(it.transactionId, false, false)}
                >
                  <span>{installmentLabel(it.no, plan.count)}</span>
                  <span class="fp-tnum">{formatDate(it.date)}</span>
                  <Amount class="fp-num" value={it.amount} />
                  <Badge tone={it.forecast ? "forecast" : undefined}
                    >{it.forecast ? m.inst_state_forecast() : m.inst_state_posted()}</Badge
                  >
                </button>
              </li>
            {/each}
          </ul>
          <Button
            variant="secondary"
            onclick={() => {
              txDetails.open = false;
              planDialog.show(plan!.id);
            }}>{m.inst_details_open()}</Button
          >
        </section>
      {/if}

      <section aria-labelledby="txd-parts">
        <h3 class="text-title-3 heading" id="txd-parts">{m.txd_parts()}</h3>
        <ul class="parts">
          {#each detail.splits ?? [] as s (s.id)}
            <li class="part" data-testid="split-view">
              <div class="line">
                <span class="account">{nameOf(s.accountId, s.accountPath)}</span>
                {#if s.amount !== null}
                  <Badge tone="plain">{sideLabel(s.side)}</Badge>
                  {#if s.accountCurrency && s.accountCurrency !== ledgerState.currency && s.quantity !== null}
                    <Amount class="fp-num" value={Math.abs(s.quantity)} currency={s.accountCurrency} />
                    <span class="fp-muted fp-num text-caption">≈ {formatBRL(Math.abs(s.amount))}</span>
                  {:else}
                    <span class="fp-num fp-amount">{formatBRL(Math.abs(s.amount), { symbol: false })}</span>
                  {/if}
                {:else}
                  <span class="fp-muted">—</span>
                {/if}
              </div>
              {#if s.memo || (s.tags?.length ?? 0) > 0 || s.reconcileState !== "none" || s.estimated}
                <div class="meta">
                  {#if s.memo}<span class="fp-muted text-caption">{s.memo}</span>{/if}
                  {#each s.tags ?? [] as tag (tag.id)}
                    <TagChip {tag} />
                  {/each}
                  {#if s.reconcileState === "reconciled"}
                    <Badge tone="positive">{m.txd_reconciled()}</Badge>
                  {:else if s.reconcileState === "cleared"}
                    <Badge tone="info">{m.txd_cleared()}</Badge>
                  {/if}
                  {#if s.estimated}<Badge tone="warning">{m.txd_estimated()}</Badge>{/if}
                </div>
              {/if}
            </li>
          {/each}
        </ul>
        <p class="fp-muted totals">
          {m.entry_from_expense()}: <strong class="fp-num">{formatBRL(viewCredits)}</strong> · {m.entry_to()}:
          <strong class="fp-num">{formatBRL(viewDebits)}</strong>
        </p>
      </section>

      <div class="fp-dialog-actions">
        <Button variant="quiet" onclick={() => (txDetails.open = false)}>{m.action_close()}</Button>
        {#if canDivide}
          <Button variant="secondary" onclick={() => beginEdit(true)}>{m.txd_divide()}</Button>
        {/if}
        {#if canEdit}
          <Button variant="primary" onclick={() => beginEdit(false)}>{m.txd_edit()}</Button>
        {:else if oneOffForm}
          <Button variant="primary" onclick={editOneOff}>{m.oneoff_edit()}</Button>
        {/if}
      </div>
    {:else}
      <form
        class="fp-stack"
        onsubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        {#if divide}<p class="fp-hint">{m.txd_divide_hint()}</p>{/if}

        <div class="head">
          <TextField label={m.txd_field_description()} bind:value={header.description} autocomplete="off" />
          <div class="fp-field">
            <label class="fp-label" for="txd-date">{m.txd_field_date()}</label>
            <DateInput id="txd-date" bind:value={header.date} />
          </div>
          <div class="fp-field">
            <label class="fp-label" for="txd-time">{m.txd_field_time()}</label>
            <div class="fp-control"><input id="txd-time" class="fp-input" type="time" bind:value={header.time} /></div>
          </div>
        </div>
        <div class="head2">
          <PayeeField
            label={m.payee_field_label()}
            bind:value={payee}
            allowCreate
            placeholder={m.payee_field_placeholder()}
          />
          <TextField label={m.txd_field_notes()} bind:value={header.notes} autocomplete="off" />
        </div>

        <div class="edit-parts">
          <h3 class="text-title-3 heading">{m.txd_parts()}</h3>
          <p class="fp-hint">{m.txd_parts_hint()}</p>

          {#each drafts as d, i (d.key)}
            <fieldset class="edit-part">
              <legend class="text-label">{m.txd_part_n({ n: i + 1 })}</legend>
              <div class="row1">
                <Select label={m.txd_account()} options={accountOptions} bind:value={d.accountId} />
                <div class="fp-field">
                  <span class="fp-label" id="side-{d.key}">{m.txd_side()}</span>
                  <div
                    class="fp-sign"
                    role="group"
                    aria-labelledby="side-{d.key}"
                    aria-label={m.txd_side_aria({ n: i + 1 })}
                  >
                    <button type="button" aria-pressed={d.side === "debit"} onclick={() => (d.side = "debit")}
                      >{m.txd_debit()}</button
                    >
                    <button type="button" aria-pressed={d.side === "credit"} onclick={() => (d.side = "credit")}
                      >{m.txd_credit()}</button
                    >
                  </div>
                </div>
                <div data-first-amount={i === 0 ? "" : undefined}>
                  <MoneyInput label={m.txd_amount()} currency={ledgerState.currency} bind:value={d.amount} />
                </div>
                {#if isForeign(d.accountId)}
                  <MoneyInput
                    label={m.txd_quantity_label({ currency: accountCur(d.accountId) })}
                    currency={accountCur(d.accountId)}
                    bind:value={d.quantity}
                  />
                {/if}
                <div class="remove">
                  <IconButton
                    icon={Trash2}
                    size="sm"
                    label={m.txd_remove_part({ n: i + 1 })}
                    onclick={() => removePart(d.key)}
                  />
                </div>
              </div>
              <TextField label={m.txd_memo()} bind:value={d.memo} size="sm" autocomplete="off" />
              {#if taggable(d.accountId)}
                <div class="tags">
                  <TagPicker
                    label={m.entry_tags()}
                    bind:selected={d.tagIds}
                    multiple
                    placeholder={m.entry_tags_placeholder()}
                    emptyText={m.entry_tags_empty()}
                    allowCreate
                  />
                </div>
              {/if}
              <!-- Always rendered (disabled when there is nothing to fill) so the layout does not jump while typing. -->
              <div class="partfoot">
                <Button
                  variant="quiet"
                  size="sm"
                  disabled={left.balanced || !amountToClose(drafts, d.key)}
                  onclick={() => fillRest(d)}
                >
                  {m.txd_fill_rest()}
                </Button>
                {#if d.reconcileState === "reconciled"}
                  <Badge tone="positive">{m.txd_reconciled()}</Badge>
                {/if}
              </div>
            </fieldset>
          {/each}

          <Button variant="soft" icon={Plus} onclick={addPart}>{m.txd_add_part()}</Button>
        </div>

        <p
          class={["remaining", left.balanced && "remaining--ok"]}
          role="status"
          aria-live="polite"
          data-testid="remaining"
        >
          {#if left.balanced}
            {m.txd_balanced({ amount: formatBRL(total) })}
          {:else if left.side === "debit"}
            {m.txd_remaining_debit({ amount: formatBRL(left.amount) })}
          {:else}
            {m.txd_remaining_credit({ amount: formatBRL(left.amount) })}
          {/if}
        </p>
        {#if blockText}<p class="fp-hint">{blockText}</p>{/if}
        {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}

        <div class="fp-dialog-actions">
          <Button variant="quiet" onclick={cancelEdit}>{m.txd_back()}</Button>
          <Button variant="primary" type="submit" disabled={!!block || !left.balanced || saving}>{m.txd_save()}</Button>
        </div>
      </form>
    {/if}
  </div>
</Dialog>

<Dialog
  bind:open={askDiscard}
  title={m.txd_discard_title()}
  description={m.txd_discard_text()}
  confirmLabel={m.txd_discard()}
  cancelLabel={m.txd_keep()}
  tone="danger"
  onconfirm={() => {
    if (discardTo === "view") mode = "view";
    else txDetails.open = false;
  }}
/>

<Dialog
  bind:open={askReconciled}
  title={m.txd_reconciled_title()}
  description={m.txd_reconciled_text()}
  confirmLabel={m.txd_reconciled_confirm()}
  onconfirm={async () => {
    await save(true);
  }}
/>

<style>
  .plan-list {
    list-style: none;
    margin: 0 0 var(--space-3);
    padding: 0;
  }
  .plan-item {
    display: grid;
    grid-template-columns: 70px 100px 1fr auto;
    gap: var(--space-3);
    width: 100%;
    padding: 5px var(--space-2);
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .plan-item.current {
    background: var(--accent-soft);
    font-weight: 700;
  }
  .content {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-width: 0;
  }
  .heading {
    margin: 0 0 var(--space-2);
  }
  .notes {
    margin: 0;
  }
  .parts {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .part {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-md);
    background: var(--surface-sunken);
  }
  .line {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 120px;
    align-items: center;
    gap: var(--space-3);
  }
  .account {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .line .fp-num {
    text-align: right;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .totals {
    margin: var(--space-2) 0 0;
    text-align: right;
  }
  .head {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 150px 130px;
    gap: var(--space-3);
    align-items: start;
  }
  .head2 {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--space-3);
    align-items: start;
  }
  .edit-parts {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    align-items: flex-start;
  }
  .edit-parts > .fp-hint {
    margin: 0;
  }
  .edit-part {
    align-self: stretch;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: 0;
    padding: var(--space-3);
    border: 1.5px dashed var(--line-strong);
    border-radius: var(--radius-lg);
    min-width: 0;
  }
  .edit-part legend {
    padding: 0 6px;
    color: var(--ink-muted);
  }
  .row1 {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 150px auto;
    gap: var(--space-3);
    align-items: end;
  }
  .remove {
    display: flex;
    align-items: center;
    height: var(--size-control);
  }
  .tags {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-3);
  }
  .partfoot {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .remaining {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-md);
    background: var(--warning-soft);
    color: var(--warning);
    font-weight: 700;
  }
  .remaining--ok {
    background: var(--positive-soft);
    color: var(--positive);
  }
</style>
