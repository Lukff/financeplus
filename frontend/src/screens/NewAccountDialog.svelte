<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import DateInput from "$lib/components/DateInput.svelte";
  import type { SuggestionView } from "$bindings";
  import { AccountService } from "$bindings";
  import { groupName, kinds, pathLabel, rootLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { ALLOWED_FOREIGN_KINDS, UI_CURRENCIES, currencySymbol } from "$lib/currency";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { toNatural, type OpeningDirection } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import CardDaysFields from "$lib/components/CardDaysFields.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import OptionGrid from "$lib/components/OptionGrid.svelte";
  import OpeningDirectionField from "$lib/components/OpeningDirection.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import Select from "$lib/components/Select.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    /** Kind chosen when it opens; the first of the list without it. */
    initialKind?: string;
    /** Currency chosen when it opens, when the app offers it; the ledger's without it. */
    initialCurrency?: string;
    oncreated?: (id: number) => void;
  }

  let { open = $bindable(), initialKind = kinds[0].id, initialCurrency = "", oncreated }: Props = $props();

  const SUGGESTED = 0;

  let kind = $state(kinds[0].id);
  let name = $state("");
  let currency = $state(ledgerState.currency);
  let parentId = $state(SUGGESTED);
  let closingDay = $state(0);
  let dueDay = $state(0);
  let opening = $state<number | null>(null);
  let openingMain = $state<number | null>(null);
  let openingDirection = $state<OpeningDirection>("usual");
  let openingDate = $state(today());
  let nameError = $state("");
  let formError = $state("");
  let suggestion = $state<SuggestionView | null>(null);
  let changingPlace = $state(false);

  const kindInfo = $derived(kinds.find((k) => k.id === kind) ?? kinds[0]);
  const canOpen = $derived(kindInfo.type === "asset" || kindInfo.type === "liability");
  const canForeign = $derived(ALLOWED_FOREIGN_KINDS.has(kind));
  const accountCurrency = $derived(canForeign ? currency : ledgerState.currency);
  const isForeign = $derived(accountCurrency !== ledgerState.currency);

  $effect(() => {
    if (!open) return;
    kind = initialKind;
    name = "";
    currency = UI_CURRENCIES.find((c) => c === initialCurrency) ?? ledgerState.currency;
    parentId = SUGGESTED;
    changingPlace = false;
    closingDay = 0;
    dueDay = 0;
    opening = null;
    openingMain = null;
    openingDirection = "usual";
    openingDate = today();
    nameError = "";
    formError = "";
    accountState.refresh().catch(logFailure);
  });

  // Zero has no direction: emptying the amount puts the choice back to the usual one.
  $effect(() => {
    if (!opening) {
      openingDirection = "usual";
      openingMain = null;
    }
  });

  $effect(() => {
    const wanted = kind;
    if (!ALLOWED_FOREIGN_KINDS.has(wanted)) {
      currency = ledgerState.currency;
      openingMain = null;
    }
    parentId = SUGGESTED;
    AccountService.Suggest(wanted).then(
      (s) => {
        if (wanted === kind) suggestion = s;
      },
      (error) => (formError = errorMessage(error)),
    );
  });

  function today(): string {
    const d = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  const suggestedPath = $derived.by(() => {
    if (!suggestion) return "";
    const list = accountState.list;
    if (suggestion.groupId) return pathLabel(list, suggestion.groupId);
    const root = rootLabel(suggestion.type);
    if (!suggestion.groupKey) return root;
    return `${root} › ${groupName(suggestion.groupKey)} (${m.account_new_group_new()})`;
  });

  const whereOptions = $derived([
    { value: SUGGESTED, label: m.account_new_where_suggested({ path: suggestedPath }) },
    ...accountState.list
      .filter((a) => a.type === kindInfo.type && !a.closed && !a.hidden)
      .map((a) => ({ value: a.id, label: pathLabel(accountState.list, a.id), group: undefined as string | undefined })),
  ]);

  const enterPath = $derived(parentId === SUGGESTED ? suggestedPath : pathLabel(accountState.list, parentId));

  async function create() {
    nameError = "";
    formError = "";
    try {
      const id = await AccountService.Create({
        name,
        kind,
        parentId,
        groupName: suggestion?.groupKey ? groupName(suggestion.groupKey) : "",
        currency: accountCurrency,
        closingDay: kind === "credit_card" ? closingDay : 0,
        dueDay: kind === "credit_card" ? dueDay : 0,
        openingBalance: canOpen ? toNatural(opening, openingDirection) : 0,
        openingMainAmount:
          canOpen && opening && isForeign && openingMain ? toNatural(openingMain, openingDirection) : null,
        openingDate,
        openingDescription: m.account_opening_description(),
        openingAccountName: m.account_opening_account_name(),
      });
      await accountState.refresh();
      toasts.push({ title: m.toast_account_created({ name: name.trim() }), tone: "success" });
      oncreated?.(id);
    } catch (error) {
      const message = errorMessage(error);
      if (payloadOf(error)?.code.startsWith("account_name_")) nameError = message;
      else formError = message;
      return false;
    }
  }
</script>

<Dialog
  bind:open
  wide
  title={m.account_new_title()}
  confirmLabel={m.account_new_confirm()}
  confirmDisabled={!name.trim() || (canOpen && !!opening && isForeign && !openingMain)}
  onconfirm={create}
>
  <OptionGrid
    label={m.account_new_kinds_label()}
    options={kinds.map((k) => ({ value: k.id, label: k.label(), short: k.short() }))}
    bind:value={kind}
  />

  {#if canForeign}
    <div class="fp-field">
      <span class="fp-label" id="new-account-currency">{m.account_new_currency_label()}</span>
      <Segment
        labelledby="new-account-currency"
        options={UI_CURRENCIES.map((c) => ({
          value: c,
          label:
            c === "USD"
              ? m.currency_short_usd({ symbol: currencySymbol(c) })
              : m.currency_short_brl({ symbol: currencySymbol(c) }),
        }))}
        bind:value={currency}
      />
    </div>
  {/if}

  <TextField
    label={m.account_new_name_label()}
    placeholder={m.account_new_name_placeholder()}
    error={nameError}
    bind:value={name}
    oninput={() => (nameError = "")}
    data-autofocus
    autocomplete="off"
  />

  {#if kind === "credit_card"}
    <CardDaysFields bind:closingDay bind:dueDay />
  {/if}

  {#if canOpen}
    <div class="opening-block">
      <div class={["opening", opening && "with-date"]}>
        <MoneyInput
          label={kindInfo.type === "liability" ? m.account_new_opening_liability() : m.account_new_opening_asset()}
          hint={m.account_new_opening_hint()}
          currency={accountCurrency}
          bind:value={opening}
          tone={opening && openingDirection === "unusual" ? "negative" : undefined}
          toneNote={kindInfo.type === "liability" ? m.opening_negative_note_liability() : m.opening_negative_note()}
        />
        {#if opening}
          <div class="fp-field date">
            <label class="fp-label" for="opening-date">{m.account_new_opening_date()}</label>
            <DateInput id="opening-date" bind:value={openingDate} />
          </div>
        {/if}
      </div>
      {#if opening}
        <OpeningDirectionField
          liability={kindInfo.type === "liability"}
          bind:value={openingDirection}
          id="opening-direction"
        />
        {#if isForeign}
          <MoneyInput
            label={m.account_new_opening_main_label({ currency: ledgerState.currency })}
            hint={m.account_new_opening_main_hint()}
            currency={ledgerState.currency}
            bind:value={openingMain}
          />
        {/if}
      {/if}
    </div>
  {/if}

  {#if kindInfo.type === "income"}
    <p class="fp-hint note">{m.accounts_categories_hint()}</p>
  {/if}

  {#if changingPlace}
    <Select label={m.account_new_where_label()} options={whereOptions} bind:value={parentId} />
  {:else}
    <p class="fp-hint enters">
      {m.account_new_enters({ path: enterPath })}
      ·
      <button type="button" class="fp-btn fp-btn--ghost fp-btn--sm change" onclick={() => (changingPlace = true)}
        >{m.account_new_change()}</button
      >
    </p>
  {/if}

  {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
</Dialog>

<style>
  .opening-block {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .opening {
    display: grid;
    grid-template-columns: 1fr;
    gap: var(--space-4);
    align-items: start;
  }
  .opening.with-date {
    grid-template-columns: 1fr auto;
  }
  .date {
    min-width: 170px;
  }
  .note {
    margin: 0;
  }
  .change {
    vertical-align: baseline;
  }
</style>
