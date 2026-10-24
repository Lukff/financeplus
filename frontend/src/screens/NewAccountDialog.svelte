<script lang="ts">
  import type { SuggestionView } from "$bindings";
  import { AccountService } from "$bindings";
  import { groupName, kinds, pathLabel, rootLabel } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { toNatural, type OpeningDirection } from "$lib/opening";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import CardDaysFields from "$lib/components/CardDaysFields.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import OpeningDirectionField from "$lib/components/OpeningDirection.svelte";
  import Select from "$lib/components/Select.svelte";
  import TextField from "$lib/components/TextField.svelte";

  let { open = $bindable() }: { open: boolean } = $props();

  const SUGGESTED = 0; // value of the "follow the suggestion" option

  let kind = $state(kinds[0].id);
  let name = $state("");
  let parentId = $state(SUGGESTED);
  let closingDay = $state(0);
  let dueDay = $state(0);
  let opening = $state<number | null>(null);
  let openingDirection = $state<OpeningDirection>("usual");
  let openingDate = $state(today());
  let nameError = $state("");
  let formError = $state("");
  let suggestion = $state<SuggestionView | null>(null);

  const kindInfo = $derived(kinds.find((k) => k.id === kind) ?? kinds[0]);
  const canOpen = $derived(kindInfo.type === "asset" || kindInfo.type === "liability");

  // A fresh form every time the dialog opens.
  $effect(() => {
    if (!open) return;
    kind = kinds[0].id;
    name = "";
    parentId = SUGGESTED;
    closingDay = 0;
    dueDay = 0;
    opening = null;
    openingDirection = "usual";
    openingDate = today();
    nameError = "";
    formError = "";
    accountState.refresh().catch(() => {});
  });

  // Zero has no direction: emptying the amount puts the choice back to the usual one.
  $effect(() => {
    if (!opening) openingDirection = "usual";
  });

  // The Go core proposes where the account goes; the user can accept or pick another parent.
  $effect(() => {
    const wanted = kind;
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

  async function create() {
    nameError = "";
    formError = "";
    try {
      await AccountService.Create({
        name,
        kind,
        parentId,
        groupName: suggestion?.groupKey ? groupName(suggestion.groupKey) : "",
        closingDay: kind === "credit_card" ? closingDay : 0,
        dueDay: kind === "credit_card" ? dueDay : 0,
        openingBalance: canOpen ? toNatural(opening, openingDirection) : 0,
        openingDate,
        openingDescription: m.account_opening_description(),
        openingAccountName: m.account_opening_account_name(),
      });
      await accountState.refresh();
      toasts.push({ title: m.toast_account_created({ name: name.trim() }), tone: "success" });
    } catch (error) {
      const message = errorMessage(error);
      if (payloadOf(error)?.code.startsWith("account_name_")) nameError = message;
      else formError = message;
      return false; // keep the dialog open
    }
  }
</script>

<Dialog
  bind:open
  wide
  title={m.account_new_title()}
  confirmLabel={m.account_new_confirm()}
  confirmDisabled={!name.trim()}
  onconfirm={create}
>
  <div class="field">
    <span class="fp-label" id="kind-label">{m.account_new_kind_label()}</span>
    <div class="kinds" role="group" aria-labelledby="kind-label">
      {#each kinds as k (k.id)}
        <button type="button" class="kind" aria-pressed={k.id === kind} onclick={() => (kind = k.id)}>
          <k.icon class="fp-ico" aria-hidden="true" />
          {k.label()}
        </button>
      {/each}
    </div>
  </div>

  <TextField
    label={m.account_new_name_label()}
    hint={m.account_new_name_hint()}
    error={nameError}
    bind:value={name}
    oninput={() => (nameError = "")}
    data-autofocus
    autocomplete="off"
  />

  <Select label={m.account_new_where_label()} options={whereOptions} bind:value={parentId} />

  {#if kind === "credit_card"}
    <CardDaysFields bind:closingDay bind:dueDay />
  {/if}

  {#if kindInfo.type === "income"}
    <p class="fp-hint note">{m.accounts_categories_hint()}</p>
  {/if}

  {#if canOpen}
    <div class="opening-block">
      <div class="opening">
        <MoneyInput
          label={kindInfo.type === "liability" ? m.account_new_opening_liability() : m.account_new_opening_asset()}
          hint={m.account_new_opening_hint()}
          bind:value={opening}
          tone={opening && openingDirection === "unusual" ? "negative" : undefined}
          toneNote={kindInfo.type === "liability" ? m.opening_negative_note_liability() : m.opening_negative_note()}
        />
        {#if opening}
          <div class="fp-field date">
            <label class="fp-label" for="opening-date">{m.account_new_opening_date()}</label>
            <div class="fp-control"><input id="opening-date" class="fp-input" type="date" bind:value={openingDate} /></div>
          </div>
        {/if}
      </div>
      {#if opening}
        <OpeningDirectionField liability={kindInfo.type === "liability"} bind:value={openingDirection} id="opening-direction" />
      {/if}
    </div>
  {/if}

  {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}
</Dialog>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .kinds {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: var(--space-2);
  }
  .kind {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: 0 var(--space-3);
    height: var(--size-control);
    border: 1.5px solid var(--line-strong);
    border-radius: var(--radius-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: 13px;
    font-weight: 600;
    text-align: left;
    cursor: pointer;
  }
  .kind[aria-pressed="true"] {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent-ink);
    font-weight: 700;
  }
  .opening-block {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .opening {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: var(--space-4);
    align-items: start;
  }
  .date {
    min-width: 170px;
  }
  .note {
    margin: 0;
  }
</style>
