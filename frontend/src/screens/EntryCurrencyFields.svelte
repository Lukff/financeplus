<script lang="ts">
  // The part of Novo lançamento that only exists with another currency: the main-currency value of
  // an entry in a foreign account (or the amount that comes in on a transfer between currencies),
  // filled from the newest rate until the user types it, and the rate it implies.
  import { RateService } from "$bindings";
  import { convertByRate } from "$lib/currency";
  import { formatBRL, formatDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { logFailure } from "$lib/logFailure";
  import { m } from "$lib/paraglide/messages";
  import MoneyInput from "$lib/components/MoneyInput.svelte";

  interface Props {
    /** The dialog is open; nothing is fetched while it is closed. */
    open: boolean;
    /** The amount typed above, in `fromCur` on a transfer and in the entry's currency otherwise. */
    amount: number | null;
    date: string;
    fromCur: string;
    toCur: string;
    entryCurrency: string;
    isCrossTransfer: boolean;
    isTwoForeignTransfer: boolean;
    /** A second amount is asked for (a foreign account, or a transfer with the main currency on one side). */
    hasDualAmount: boolean;
    /** The rate the two amounts imply, already formatted; "" when there is none. */
    impliedRate: string;
    /** Main-currency value, or the incoming amount on a cross-currency transfer. */
    mainAmount: number | null;
    /** The user typed `mainAmount`: the newest rate no longer overwrites it. */
    mainTouched: boolean;
    /** Date of the rate that filled `mainAmount`; "" once typed or when there is no rate. */
    rateDate: string;
    error: string;
  }

  let {
    open,
    amount,
    date,
    fromCur,
    toCur,
    entryCurrency,
    isCrossTransfer,
    isTwoForeignTransfer,
    hasDualAmount,
    impliedRate,
    mainAmount = $bindable(),
    mainTouched = $bindable(),
    rateDate = $bindable(),
    error = $bindable(),
  }: Props = $props();

  $effect(() => {
    if (!open || !hasDualAmount || !amount || mainTouched) return;
    const cur = isCrossTransfer ? (fromCur === ledgerState.currency ? toCur : fromCur) : entryCurrency;
    const qty = amount;
    const invert = isCrossTransfer && fromCur === ledgerState.currency;
    let live = true;
    RateService.Latest(cur, date)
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
      error = "";
      rateDate = "";
    }
  });
</script>

{#if hasDualAmount}
  <div
    oninput={() => {
      mainTouched = true;
      error = "";
      rateDate = "";
    }}
  >
    <MoneyInput
      label={isCrossTransfer
        ? m.entry_transfer_in({ currency: toCur })
        : m.entry_main_amount_label({ currency: ledgerState.currency })}
      currency={isCrossTransfer ? toCur : ledgerState.currency}
      bind:value={mainAmount}
      {error}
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
