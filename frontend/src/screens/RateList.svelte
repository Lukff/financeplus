<script lang="ts">
  import Coins from "@lucide/svelte/icons/coins";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { RateService } from "$bindings";
  import type { RateView } from "$bindings";
  import { UI_CURRENCIES, currencySymbol, formatImpliedRate } from "$lib/currency";
  import { todayISO } from "$lib/dateInput";
  import { errorMessage } from "$lib/errors";
  import { formatDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import DateInput from "$lib/components/DateInput.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import TextField from "$lib/components/TextField.svelte";

  let rates = $state<RateView[] | null>(null);
  let addOpen = $state(false);
  let addDate = $state(todayISO());
  let addCur = $state("USD");
  let addRate = $state("");
  let addError = $state("");
  let delTarget = $state<RateView | null>(null);
  let delOpen = $state(false);
  let delError = $state("");

  const foreignCurrencies = $derived(UI_CURRENCIES.filter((c) => c !== ledgerState.currency));

  async function load() {
    try {
      rates = (await RateService.List()) ?? [];
    } catch (cause) {
      rates = [];
      toasts.push({ title: errorMessage(cause), tone: "error" });
    }
  }

  $effect(() => {
    void ledgerActivity.changes;
    void load();
  });

  function openAdd() {
    addDate = todayISO();
    addCur = foreignCurrencies[0] ?? "USD";
    addRate = "";
    addError = "";
    addOpen = true;
  }

  async function saveRate(): Promise<boolean> {
    addError = "";
    try {
      await RateService.Create(addDate, addCur, addRate);
      toasts.push({ title: m.rates_added_toast(), tone: "success" });
      await load();
      return true;
    } catch (cause) {
      addError = errorMessage(cause);
      return false;
    }
  }

  function askDelete(r: RateView) {
    delTarget = r;
    delError = "";
    delOpen = true;
  }

  async function confirmDelete(): Promise<boolean> {
    if (!delTarget) return false;
    delError = "";
    try {
      await RateService.Delete(delTarget.id);
      toasts.push({ title: m.rates_deleted_toast(), tone: "success" });
      await load();
      return true;
    } catch (cause) {
      delError = errorMessage(cause);
      return false;
    }
  }
</script>

<div class="fp-card fp-stack" id="moedas" data-testid="rates">
  <div class="rate-top">
    <div class="fp-stack">
      <h2 class="text-title-3">{m.rates_title()}</h2>
      <p class="fp-muted">{m.rates_hint({ currency: ledgerState.currency })}</p>
    </div>
    <Button variant="secondary" size="sm" icon={Plus} onclick={openAdd}>{m.rates_add()}</Button>
  </div>

  {#if rates === null}
    <!-- Intentionally blank while loading. -->
  {:else if rates.length === 0}
    <div data-testid="rates-empty"><EmptyState compact tone="neutral" icon={Coins} title={m.rates_empty()} /></div>
  {:else}
    <ul class="fp-stack rate-list">
      {#each rates as r (`${r.source}-${r.id}`)}
        <li class="rate-item" data-testid="rate-item">
          <div class="rate-info">
            <strong class="fp-num">{formatImpliedRate(r.num, r.den, ledgerState.currency, r.currency)}</strong>
            <span class="fp-muted">{formatDate(r.date)} · {r.currency}</span>
          </div>
          <div class="rate-actions">
            <Badge tone={r.source === "manual" ? "info" : undefined}>
              {r.source === "manual" ? m.rates_source_manual() : m.rates_source_entry()}
            </Badge>
            {#if r.source === "manual"}
              <IconButton
                icon={Trash2}
                size="sm"
                label={m.rates_delete_aria({ date: formatDate(r.date), currency: r.currency })}
                onclick={() => askDelete(r)}
              />
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<Dialog
  bind:open={addOpen}
  title={m.rates_add_title()}
  confirmLabel={m.rates_add_confirm()}
  confirmDisabled={!addDate || !addRate.trim()}
  onconfirm={saveRate}
>
  <div class="fp-field">
    <label class="fp-label" for="rate-date">{m.rates_date_label()}</label>
    <DateInput id="rate-date" bind:value={addDate} />
  </div>
  {#if foreignCurrencies.length > 1}
    <div class="fp-field">
      <span class="fp-label" id="rate-cur">{m.rates_currency_label()}</span>
      <Segment
        labelledby="rate-cur"
        options={foreignCurrencies.map((c) => ({ value: c, label: `${c} (${currencySymbol(c)})` }))}
        bind:value={addCur}
      />
    </div>
  {/if}
  <TextField
    label={m.rates_rate_label({ currency: addCur, main: ledgerState.currency })}
    hint={m.rates_rate_hint({ currency: addCur, main: currencySymbol(ledgerState.currency) })}
    error={addError}
    bind:value={addRate}
    oninput={() => (addError = "")}
    data-autofocus
    autocomplete="off"
  />
</Dialog>

<Dialog
  bind:open={delOpen}
  tone="danger"
  title={m.rates_delete_title()}
  description={delTarget
    ? m.rates_delete_text({
        rate: formatImpliedRate(delTarget.num, delTarget.den, ledgerState.currency, delTarget.currency),
        date: formatDate(delTarget.date),
      })
    : ""}
  confirmLabel={m.rates_delete_confirm()}
  onconfirm={confirmDelete}
>
  {#if delError}<p class="fp-hint fp-hint--error" role="alert">{delError}</p>{/if}
</Dialog>

<style>
  h2,
  p {
    margin: 0;
  }
  .rate-top,
  .rate-item,
  .rate-actions {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .rate-top {
    align-items: flex-start;
  }
  .rate-info {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    min-width: 0;
  }
  .rate-list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .rate-actions {
    gap: var(--space-2);
  }
</style>
