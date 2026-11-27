<script lang="ts">
  import DateInput from "./DateInput.svelte";
  import { RateService, ScheduleService, TransactionService } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { convertByRate, formatImpliedRate } from "$lib/currency";
  import { formatDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { forecastEntryForm } from "$lib/register";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import CalendarCheck from "@lucide/svelte/icons/calendar-check";
  import Pencil from "@lucide/svelte/icons/pencil";
  import SkipForward from "@lucide/svelte/icons/skip-forward";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import Button from "$lib/components/Button.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import type { MenuItem } from "$lib/components/Menu.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";

  interface Props {
    transactionId: number;
    /** What the row is called, for the dialogs and the accessible names. */
    name: string;
    /** The forecast date and amount (centavos, null while not defined), to prefill the dialogs. */
    date: string;
    amount: number | null;
    /** What a missing amount counts as (the average of the last occurrences), 0 when none. */
    estimate?: number;
    onchanged?: () => void;
    /** In a table row: a pencil and "⋯" shown on hover and focus. The row itself offers "Realizar" and
     * "Definir valor" by calling `openRealize` and `openChange` on this component. */
    compact?: boolean;
    /** A one-off forecast: the pencil edits it whole in the entry form, nothing to skip, and removing
     * it is "Descartar" (a plain delete). */
    oneOff?: boolean;
    currency?: string;
  }

  let {
    transactionId,
    name,
    date,
    amount,
    estimate = 0,
    onchanged,
    compact = false,
    oneOff = false,
    currency = ledgerState.currency,
  }: Props = $props();

  let realizeOpen = $state(false);
  let changeOpen = $state(false);
  let skipOpen = $state(false);
  let deleteOpen = $state(false);
  let realDate = $state("");
  let realAmount = $state<number | null>(null);
  let realMainAmount = $state<number | null>(null);
  let realMainTouched = $state(false);
  let realRateDate = $state("");
  let newDate = $state("");
  let newAmount = $state<number | null>(null);
  let error = $state("");

  const isForeign = $derived(currency !== ledgerState.currency);

  function isoToday(): string {
    const override = (globalThis as { __mockToday?: string }).__mockToday;
    if (override) return override;
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  export function openRealize() {
    error = "";
    realDate = date < isoToday() ? isoToday() : date;
    realAmount = amount ?? (estimate || null);
    realMainAmount = null;
    realMainTouched = false;
    realRateDate = "";
    realizeOpen = true;
  }

  $effect(() => {
    if (!realizeOpen || !isForeign || !realAmount || realMainTouched) return;
    const cur = currency;
    const qty = realAmount;
    const d = realDate;
    let live = true;
    RateService.Latest(cur, d)
      .then((r) => {
        if (!live || realMainTouched) return;
        if (r.found) {
          realMainAmount = convertByRate(qty, r.num, r.den);
          realRateDate = r.date;
        } else {
          realRateDate = "";
        }
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  });

  export function openChange() {
    error = "";
    newDate = date;
    newAmount = null;
    changeOpen = true;
  }

  /** Opens the entry form on the one-off, kept a forecast. */
  export async function editOneOff() {
    try {
      await accountState.refresh();
      const form = forecastEntryForm(
        await TransactionService.Get(transactionId),
        (id) => !!accountState.list.find((a) => a.id === id)?.root,
      );
      if (form) quickEntry.show({ edit: { transactionId, form } });
      else openChange();
    } catch (e) {
      toasts.push({ title: errorMessage(e), tone: "error" });
    }
  }

  async function run(action: () => Promise<unknown>, toast: string): Promise<boolean | void> {
    error = "";
    try {
      await action();
      toasts.push({ title: toast, tone: "success" });
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }

  const realize = () =>
    realAmount && (!isForeign || realMainAmount)
      ? run(
          () =>
            ScheduleService.Realize({
              transactionId,
              date: realDate,
              amount: isForeign ? realMainAmount! : realAmount!,
              quantity: isForeign ? realAmount! : 0,
            }),
          m.sched_toast_realized(),
        )
      : false;
  const change = () =>
    run(async () => {
      let mainAmt = newAmount;
      let qty: number | null = null;
      if (isForeign && newAmount) {
        qty = newAmount;
        const r = await RateService.Latest(currency, newDate || date).catch(() => null);
        mainAmt = r?.found ? convertByRate(newAmount, r.num, r.den) || newAmount : newAmount;
      }
      return ScheduleService.UpdateOccurrence({
        transactionId,
        date: newDate === date ? "" : newDate,
        amount: mainAmt,
        quantity: qty,
        tagIds: null,
      });
    }, m.sched_toast_changed());
  // The one action the row shows depends on whether the amount is known; the rest live in the menu.
  // "Definir valor" and "Mudar só esta" open the same dialog, so only one of them is listed.
  const unknown = $derived(amount === null);
  const items = $derived<MenuItem[]>([
    ...(compact
      ? []
      : unknown
        ? [{ label: m.sched_realize(), icon: CalendarCheck, onselect: openRealize }]
        : [{ label: m.sched_change_one(), icon: Pencil, onselect: openChange }]),
    ...(oneOff ? [] : [{ label: m.sched_skip(), icon: SkipForward, onselect: () => (skipOpen = true) }]),
    {
      label: oneOff ? m.oneoff_discard() : m.sched_delete_one(),
      icon: Trash2,
      tone: "negative",
      onselect: () => (deleteOpen = true),
    },
  ]);
  const skip = () => run(() => ScheduleService.Skip(transactionId), m.sched_toast_skipped());
  const remove = () =>
    run(
      () => ScheduleService.DeleteOccurrence(transactionId),
      oneOff ? m.oneoff_toast_discarded() : m.sched_toast_deleted_one(),
    );
</script>

<RowActions label={m.row_menu_aria({ name })} {items} reveal={compact}>
  {#snippet primary()}
    {#if compact}
      {#if oneOff}
        <IconButton icon={Pencil} size="sm" label="{m.oneoff_edit()}: {name}" onclick={editOneOff} />
      {:else}
        <IconButton icon={Pencil} size="sm" label="{m.sched_change_one()}: {name}" onclick={openChange} />
      {/if}
    {:else if unknown}
      <Button variant="secondary" size="sm" onclick={openChange} aria-label="{m.sched_set_value()}: {name}"
        >{m.sched_set_value()}</Button
      >
    {:else}
      <Button variant="secondary" size="sm" onclick={openRealize} aria-label="{m.sched_realize()}: {name}"
        >{m.sched_realize()}</Button
      >
    {/if}
  {/snippet}
</RowActions>

<Dialog
  bind:open={realizeOpen}
  title={m.sched_realize_title({ name })}
  confirmLabel={m.sched_realize_confirm()}
  confirmDisabled={!realAmount || !realDate || (isForeign && !realMainAmount)}
  onconfirm={realize}
>
  <div class="fp-field">
    <label class="fp-label" for="realize-date">{m.sched_realize_date()}</label>
    <DateInput id="realize-date" bind:value={realDate} />
  </div>
  <MoneyInput label={m.sched_realize_amount()} {currency} bind:value={realAmount} autofocus />
  {#if isForeign}
    <div
      oninput={() => {
        realMainTouched = true;
        realRateDate = "";
      }}
    >
      <MoneyInput
        label={m.entry_main_amount_label({ currency: ledgerState.currency })}
        currency={ledgerState.currency}
        bind:value={realMainAmount}
      />
    </div>
    {#if realAmount && realMainAmount}
      <p class="fp-hint">
        {realRateDate
          ? m.entry_implied_rate_dated({
              rate: formatImpliedRate(realMainAmount, realAmount, ledgerState.currency, currency),
              date: formatDate(realRateDate),
            })
          : formatImpliedRate(realMainAmount, realAmount, ledgerState.currency, currency)}
      </p>
    {/if}
  {/if}
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<Dialog
  bind:open={changeOpen}
  title={m.sched_change_title({ name })}
  confirmLabel={m.sched_change_confirm()}
  onconfirm={change}
>
  <div class="fp-field">
    <label class="fp-label" for="change-date">{m.sched_change_date()}</label>
    <DateInput id="change-date" bind:value={newDate} />
  </div>
  <MoneyInput label={m.sched_change_amount()} {currency} bind:value={newAmount} />
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<Dialog
  bind:open={skipOpen}
  tone="danger"
  title={m.sched_skip_title()}
  description={m.sched_skip_text()}
  confirmLabel={m.sched_skip_confirm()}
  onconfirm={skip}
>
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={oneOff ? m.oneoff_discard_title({ name }) : m.sched_delete_one_title()}
  description={oneOff ? m.oneoff_discard_text() : m.sched_delete_one_text()}
  confirmLabel={oneOff ? m.oneoff_discard() : m.sched_delete_one_confirm()}
  onconfirm={remove}
>
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
</Dialog>
